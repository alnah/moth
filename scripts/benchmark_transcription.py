#!/usr/bin/env python3
"""Benchmark Moth podcast transcription against downloaded SRT references.

The script downloads every reference subtitle before running the Moth binary.
It inherits the process environment unchanged and never accepts, reads, or
writes provider credentials: the binary resolves its own configuration.
"""

from __future__ import annotations

import argparse
import hashlib
import html
import json
import math
import re
import statistics
import subprocess
import sys
import tempfile
import time
import unicodedata
import urllib.error
import urllib.request
from dataclasses import dataclass
from pathlib import Path
from typing import Any

EXPECTED_EPISODES = 3
DOWNLOAD_MAX_BYTES = 20 * 1024 * 1024
DOWNLOAD_TIMEOUT_SECONDS = 60
DEFAULT_TIMEOUT_SECONDS = 1800
VERSION_TIMEOUT_SECONDS = 30
PROVIDERS = ("assemblyai", "openai")
REQUIRED_FIELDS = (
    "id",
    "feed_url",
    "guid",
    "transcript_url",
    "transcript_type",
    "language",
    "speakers_expected",
)
TIMESTAMP_LINE = re.compile(r"^\d{1,2}:\d{2}:\d{2}[,.]\d{1,3}\s*-->\s*\d{1,2}:\d{2}:\d{2}[,.]\d{1,3}")
HTML_TAG = re.compile(r"<[^>]+>")


class BenchmarkError(Exception):
    """Raised when the corpus, a reference download, or a transcription fails."""


@dataclass(frozen=True)
class Episode:
    id: str
    feed_url: str
    guid: str
    rss_guid: str
    transcript_url: str
    transcript_type: str
    language: str
    speakers_expected: int
    notes: str

    @property
    def enclosure_guid(self) -> str:
        """Return the RSS item GUID used to resolve the audio enclosure."""
        return self.rss_guid or self.guid


@dataclass
class Reference:
    episode: Episode
    words: list[str]
    digest: str


@dataclass
class TranscriptionRun:
    provider: str
    episode: Episode
    transcript: str
    segments: list[dict[str, Any]]
    provider_metadata: dict[str, Any]
    latency_ms: float
    words: list[str]
    wer: float

    @property
    def speaker_check(self) -> dict[str, Any] | None:
        if self.provider != "assemblyai":
            return None

        spoken_segments = [
            segment
            for segment in self.segments
            if isinstance(segment, dict) and str(segment.get("text", "")).strip()
        ]
        labels = sorted(
            {
                speaker
                for segment in spoken_segments
                if (speaker := str(segment.get("speaker", "")).strip())
            }
        )
        empty_speaker_segments = sum(
            1
            for segment in spoken_segments
            if not str(segment.get("speaker", "")).strip()
        )
        passed = (
            bool(spoken_segments)
            and empty_speaker_segments == 0
            and len(labels) >= self.episode.speakers_expected
        )
        return {
            "empty_speaker_segments": empty_speaker_segments,
            "labels": labels,
            "label_count": len(labels),
            "passed": passed,
            "segment_count": len(spoken_segments),
            "speakers_expected": self.episode.speakers_expected,
        }


def parse_args() -> argparse.Namespace:
    parser = argparse.ArgumentParser(
        description="Benchmark Moth podcast transcription against local SRT references."
    )
    parser.add_argument("--manifest", required=True, type=Path, help="path to manifest.json")
    parser.add_argument("--binary", required=True, type=Path, help="path to the moth binary")
    parser.add_argument(
        "--timeout-seconds",
        type=positive_int,
        default=DEFAULT_TIMEOUT_SECONDS,
        help=f"per-episode transcription timeout in seconds (default: {DEFAULT_TIMEOUT_SECONDS})",
    )
    return parser.parse_args()


def positive_int(value: str) -> int:
    try:
        parsed = int(value)
    except ValueError as error:
        raise argparse.ArgumentTypeError("value must be an integer") from error
    if parsed < 1:
        raise argparse.ArgumentTypeError("value must be at least 1")
    return parsed


def log(message: str) -> None:
    print(message, file=sys.stderr, flush=True)


def load_manifest(path: Path) -> tuple[list[Episode], str]:
    try:
        raw_bytes = path.read_bytes()
    except OSError as error:
        raise BenchmarkError(f"read manifest {path}: {error}") from error
    try:
        raw = json.loads(raw_bytes)
    except json.JSONDecodeError as error:
        raise BenchmarkError(f"decode manifest {path}: {error}") from error

    if not isinstance(raw, dict):
        raise BenchmarkError("manifest root must be an object")
    raw_episodes = raw.get("episodes")
    if not isinstance(raw_episodes, list):
        raise BenchmarkError("manifest episodes must be an array")
    if len(raw_episodes) != EXPECTED_EPISODES:
        raise BenchmarkError(
            f"manifest episodes = {len(raw_episodes)}, want exactly {EXPECTED_EPISODES}"
        )

    episodes: list[Episode] = []
    ids: set[str] = set()
    for index, raw_episode in enumerate(raw_episodes):
        episode = validate_episode(index, raw_episode)
        if episode.id in ids:
            raise BenchmarkError(f"duplicate episode id {episode.id!r}")
        ids.add(episode.id)
        episodes.append(episode)

    digest = hashlib.sha256(raw_bytes).hexdigest()
    return episodes, digest


def validate_episode(index: int, raw_episode: Any) -> Episode:
    if not isinstance(raw_episode, dict):
        raise BenchmarkError(f"episode {index} must be an object")
    missing = [field for field in REQUIRED_FIELDS if field not in raw_episode]
    if missing:
        raise BenchmarkError(f"episode {index} missing fields: {', '.join(missing)}")

    values: dict[str, str] = {}
    for field in REQUIRED_FIELDS[:-1]:
        value = raw_episode[field]
        if not isinstance(value, str):
            raise BenchmarkError(f"episode {index} field {field!r} must be a string")
        values[field] = value.strip()

    speakers_expected = raw_episode["speakers_expected"]
    if isinstance(speakers_expected, bool) or not isinstance(speakers_expected, int):
        raise BenchmarkError(f"episode {index} field 'speakers_expected' must be an integer")
    notes = raw_episode.get("notes", "")
    if not isinstance(notes, str):
        raise BenchmarkError(f"episode {index} field 'notes' must be a string")
    rss_guid = raw_episode.get("rss_guid", "")
    if not isinstance(rss_guid, str):
        raise BenchmarkError(f"episode {index} field 'rss_guid' must be a string")
    rss_guid = rss_guid.strip()

    episode_id = values["id"]
    if not episode_id:
        raise BenchmarkError(f"episode {index} id is empty")
    for field in ("feed_url", "guid", "transcript_url"):
        if not values[field]:
            raise BenchmarkError(f"episode {episode_id} {field} is empty")
    if values["transcript_type"] != "application/srt":
        raise BenchmarkError(
            f"episode {episode_id} transcript_type = {values['transcript_type']!r}, "
            "want 'application/srt'"
        )
    if values["language"] != "fr":
        raise BenchmarkError(
            f"episode {episode_id} language = {values['language']!r}, want 'fr'"
        )
    if speakers_expected < 1:
        raise BenchmarkError(f"episode {episode_id} speakers_expected must be positive")

    return Episode(
        id=episode_id,
        feed_url=values["feed_url"],
        guid=values["guid"],
        rss_guid=rss_guid,
        transcript_url=values["transcript_url"],
        transcript_type=values["transcript_type"],
        language=values["language"],
        speakers_expected=speakers_expected,
        notes=notes,
    )


def download_references(episodes: list[Episode], workdir: Path) -> dict[str, Reference]:
    references: dict[str, Reference] = {}
    for episode in episodes:
        destination = workdir / f"{episode.id}.srt"
        log(f"download reference {episode.id}: {episode.transcript_url}")
        download_file(episode.transcript_url, destination)
        text = parse_srt(destination.read_bytes())
        words = tokenize(text)
        if not words:
            raise BenchmarkError(f"episode {episode.id} reference is empty after normalization")
        normalized = " ".join(words).encode("utf-8")
        references[episode.id] = Reference(
            episode=episode,
            words=words,
            digest=hashlib.sha256(normalized).hexdigest(),
        )

    return references


def download_file(url: str, destination: Path) -> None:
    request = urllib.request.Request(
        url,
        headers={"User-Agent": "moth-transcription-benchmark/1"},
    )
    try:
        with urllib.request.urlopen(request, timeout=DOWNLOAD_TIMEOUT_SECONDS) as response:
            data = response.read(DOWNLOAD_MAX_BYTES + 1)
    except urllib.error.URLError as error:
        raise BenchmarkError(f"download reference {url}: {error}") from error
    except OSError as error:
        raise BenchmarkError(f"download reference {url}: {error}") from error

    if len(data) > DOWNLOAD_MAX_BYTES:
        raise BenchmarkError(
            f"download reference {url}: body exceeds {DOWNLOAD_MAX_BYTES} bytes"
        )
    if not data.strip():
        raise BenchmarkError(f"download reference {url}: body is empty")
    try:
        destination.write_bytes(data)
    except OSError as error:
        raise BenchmarkError(f"write reference {destination}: {error}") from error


def parse_srt(raw: bytes) -> str:
    text = raw.decode("utf-8-sig", errors="replace")
    text = text.replace("\r\n", "\n").replace("\r", "\n")
    blocks = re.split(r"\n\s*\n", text.strip())
    lines: list[str] = []
    for block in blocks:
        block_lines = [line.strip() for line in block.split("\n") if line.strip()]
        if not block_lines:
            continue
        if block_lines[0].isdigit():
            block_lines = block_lines[1:]
        if block_lines and TIMESTAMP_LINE.match(block_lines[0]):
            block_lines = block_lines[1:]
        lines.extend(block_lines)

    joined = " ".join(lines)
    joined = HTML_TAG.sub(" ", joined)
    return html.unescape(joined)


def tokenize(text: str) -> list[str]:
    normalized = unicodedata.normalize("NFKC", text).lower()
    replaced = "".join(
        " " if unicodedata.category(character).startswith("P") else character
        for character in normalized
    )
    return replaced.split()


def word_error_rate(reference: list[str], hypothesis: list[str]) -> float:
    if not reference:
        raise BenchmarkError("word error rate requires a non-empty reference")

    previous = list(range(len(hypothesis) + 1))
    for row, reference_word in enumerate(reference, start=1):
        current = [row]
        for column, hypothesis_word in enumerate(hypothesis, start=1):
            substitution = previous[column - 1] + (
                0 if reference_word == hypothesis_word else 1
            )
            current.append(
                min(
                    previous[column] + 1,
                    current[column - 1] + 1,
                    substitution,
                )
            )
        previous = current

    return previous[-1] / len(reference)


def run_transcription(
    binary: Path,
    reference: Reference,
    provider: str,
    timeout_seconds: int,
) -> TranscriptionRun:
    episode = reference.episode
    command = [
        str(binary),
        "podcast",
        "transcribe",
        episode.feed_url,
        episode.enclosure_guid,
        "--provider",
        provider,
    ]
    if provider == "assemblyai":
        command.append("--diarization")

    started = time.monotonic()
    try:
        completed = subprocess.run(
            command,
            capture_output=True,
            text=True,
            timeout=timeout_seconds,
            check=False,
        )
    except subprocess.TimeoutExpired as error:
        raise BenchmarkError(
            f"{provider} {episode.id}: timed out after {timeout_seconds}s"
        ) from error
    except OSError as error:
        raise BenchmarkError(f"{provider} {episode.id}: run binary: {error}") from error
    latency_ms = round((time.monotonic() - started) * 1000, 3)

    if completed.returncode != 0:
        detail = (completed.stderr or completed.stdout or "").strip()
        detail = " ".join(detail.split())
        if len(detail) > 2000:
            detail = detail[-2000:]
        raise BenchmarkError(
            f"{provider} {episode.id}: binary exit {completed.returncode}: {detail or 'no diagnostic'}"
        )

    transcript, segments, provider_metadata = parse_content_pack(
        completed.stdout, provider, episode.id
    )
    words = tokenize(transcript)
    if not words:
        raise BenchmarkError(f"{provider} {episode.id}: transcript is empty after normalization")

    return TranscriptionRun(
        provider=provider,
        episode=episode,
        transcript=transcript,
        segments=segments,
        provider_metadata=provider_metadata,
        latency_ms=latency_ms,
        words=words,
        wer=word_error_rate(reference.words, words),
    )


def parse_content_pack(
    stdout: str,
    provider: str,
    episode_id: str,
) -> tuple[str, list[dict[str, Any]], dict[str, Any]]:
    try:
        document = json.loads(stdout)
    except json.JSONDecodeError as error:
        raise BenchmarkError(f"{provider} {episode_id}: decode content pack: {error}") from error
    if not isinstance(document, dict) or document.get("type") != "content_pack":
        raise BenchmarkError(f"{provider} {episode_id}: output is not a content_pack")
    items = document.get("items")
    if not isinstance(items, list) or not items or not isinstance(items[0], dict):
        raise BenchmarkError(f"{provider} {episode_id}: content pack has no item")

    transcript = items[0].get("transcript")
    if not isinstance(transcript, str) or not transcript.strip():
        raise BenchmarkError(f"{provider} {episode_id}: content pack transcript is empty")

    item_metadata = items[0].get("metadata")
    if not isinstance(item_metadata, dict):
        item_metadata = {}
    segments = item_metadata.get("segments")
    if segments is None:
        segments = []
    if not isinstance(segments, list) or any(not isinstance(segment, dict) for segment in segments):
        raise BenchmarkError(f"{provider} {episode_id}: metadata.segments must be an array of objects")
    provider_metadata = item_metadata.get("metadata")
    if not isinstance(provider_metadata, dict):
        provider_metadata = {}

    return transcript, segments, provider_metadata


def read_binary_version(binary: Path) -> str:
    try:
        completed = subprocess.run(
            [str(binary), "version"],
            capture_output=True,
            text=True,
            timeout=VERSION_TIMEOUT_SECONDS,
            check=False,
        )
    except (OSError, subprocess.TimeoutExpired) as error:
        raise BenchmarkError(f"read binary version: {error}") from error
    if completed.returncode != 0:
        raise BenchmarkError(f"read binary version: exit {completed.returncode}")
    try:
        document = json.loads(completed.stdout)
    except json.JSONDecodeError as error:
        raise BenchmarkError(f"decode binary version: {error}") from error
    version = document.get("version") if isinstance(document, dict) else None
    if not isinstance(version, str) or not version.strip():
        raise BenchmarkError("binary version is missing")
    return version


def percentile(values: list[float], percent: float) -> float:
    if not values:
        raise BenchmarkError(f"cannot compute p{percent:g} of an empty sample")
    ordered = sorted(values)
    rank = max(1, math.ceil(percent / 100 * len(ordered)))
    return round(ordered[rank - 1], 3)


def rounded(value: float) -> float:
    return round(value, 6)


def summarize_provider(
    provider: str,
    runs: list[TranscriptionRun],
    references: dict[str, Reference],
) -> dict[str, Any]:
    runs_by_episode = {run.episode.id: run for run in runs}
    latency_values = [run.latency_ms for run in runs]
    wer_values = [run.wer for run in runs]
    episode_results = {
        run.episode.id: {
            "latency_ms": run.latency_ms,
            "non_empty": bool(run.words),
            "reference_words": len(references[run.episode.id].words),
            "transcript_words": len(run.words),
            "wer": rounded(run.wer),
        }
        for run in runs
    }
    summary: dict[str, Any] = {
        "diarization": provider == "assemblyai",
        "episodes": episode_results,
        "latency_ms": {
            "p50": percentile(latency_values, 50),
            "p95": percentile(latency_values, 95),
            "samples": latency_values,
        },
        "mean_wer": rounded(statistics.fmean(wer_values)),
        "non_empty_rate": rounded(
            sum(1 for run in runs if run.words) / len(runs)
        ),
        "provider_models": sorted(
            {
                str(run.provider_metadata.get("model", ""))
                for run in runs
                if str(run.provider_metadata.get("model", "")).strip()
            }
        ),
        "wer": {
            episode_id: rounded(run.wer)
            for episode_id, run in runs_by_episode.items()
        },
    }
    if provider == "assemblyai":
        checks = {
            run.episode.id: run.speaker_check
            for run in runs
            if run.speaker_check is not None
        }
        summary["speaker_check"] = {
            "episodes": checks,
            "passed": all(check is not None and check["passed"] for check in checks.values()),
        }

    return summary


def build_report(
    manifest_path: Path,
    manifest_digest: str,
    binary: Path,
    binary_version: str,
    references: dict[str, Reference],
    runs_by_provider: dict[str, list[TranscriptionRun]],
) -> dict[str, Any]:
    episodes = list(references.values())
    provider_summaries = {
        provider: summarize_provider(provider, runs, references)
        for provider, runs in runs_by_provider.items()
    }

    episode_results = []
    deltas = []
    for reference in episodes:
        episode_id = reference.episode.id
        assemblyai = runs_by_provider["assemblyai"]
        openai = runs_by_provider["openai"]
        assemblyai_run = next(run for run in assemblyai if run.episode.id == episode_id)
        openai_run = next(run for run in openai if run.episode.id == episode_id)
        delta = rounded(openai_run.wer - assemblyai_run.wer)
        deltas.append(openai_run.wer - assemblyai_run.wer)
        episode_results.append(
            {
                "id": episode_id,
                "providers": {
                    "assemblyai": {
                        "speaker_check": assemblyai_run.speaker_check,
                        "wer": rounded(assemblyai_run.wer),
                    },
                    "openai": {"wer": rounded(openai_run.wer)},
                },
                "reference_words": len(reference.words),
                "wer_delta_openai_minus_assemblyai": delta,
            }
        )

    mean_assemblyai = statistics.fmean(run.wer for run in runs_by_provider["assemblyai"])
    mean_openai = statistics.fmean(run.wer for run in runs_by_provider["openai"])
    lower_provider = "assemblyai" if mean_assemblyai <= mean_openai else "openai"
    return {
        "binary": {
            "path": str(binary),
            "version": binary_version,
        },
        "comparison": {
            "lower_mean_wer_provider": lower_provider,
            "mean_wer": {
                "assemblyai": rounded(mean_assemblyai),
                "openai": rounded(mean_openai),
            },
            "mean_wer_delta_openai_minus_assemblyai": rounded(statistics.fmean(deltas)),
        },
        "episodes": episode_results,
        "manifest": {
            "episodes": len(episodes),
            "path": str(manifest_path),
            "sha256": manifest_digest,
        },
        "normalization": {
            "punctuation": "replaced by whitespace",
            "text": "Unicode NFKC, lowercase, whitespace collapsed",
            "wer": "word Levenshtein substitutions + insertions + deletions / reference words",
        },
        "providers": provider_summaries,
        "references": {
            episode.episode.id: {
                "guid": episode.episode.guid,
                "rss_guid": episode.episode.rss_guid,
                "sha256": episode.digest,
                "transcript_url": episode.episode.transcript_url,
                "words": len(episode.words),
            }
            for episode in episodes
        },
        "schema_version": 1,
    }


def main() -> int:
    args = parse_args()
    manifest_path = args.manifest.resolve()
    binary = args.binary.resolve()
    if not binary.is_file():
        raise BenchmarkError(f"binary not found: {binary}")

    episodes, manifest_digest = load_manifest(manifest_path)
    binary_version = read_binary_version(binary)
    log(f"binary {binary} version {binary_version}")

    with tempfile.TemporaryDirectory(prefix="moth-transcription-benchmark-") as temp:
        workdir = Path(temp)
        references = download_references(episodes, workdir)
        log("references downloaded; starting timed transcriptions")

        runs_by_provider: dict[str, list[TranscriptionRun]] = {}
        for provider in PROVIDERS:
            runs: list[TranscriptionRun] = []
            for episode in episodes:
                log(f"transcribe {episode.id} with {provider}")
                run = run_transcription(
                    binary,
                    references[episode.id],
                    provider,
                    args.timeout_seconds,
                )
                runs.append(run)
                log(
                    f"transcribe {episode.id} with {provider}: "
                    f"wer={run.wer:.4f} latency_ms={run.latency_ms:.0f}"
                )
            runs_by_provider[provider] = runs

        report = build_report(
            manifest_path,
            manifest_digest,
            binary,
            binary_version,
            references,
            runs_by_provider,
        )

    json.dump(report, sys.stdout, indent=2, sort_keys=True, ensure_ascii=False)
    sys.stdout.write("\n")
    return 0


if __name__ == "__main__":
    try:
        sys.exit(main())
    except BenchmarkError as error:
        print(f"benchmark failed: {error}", file=sys.stderr)
        sys.exit(1)
    except KeyboardInterrupt:
        print("benchmark interrupted", file=sys.stderr)
        sys.exit(130)
