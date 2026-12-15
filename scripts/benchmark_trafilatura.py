#!/usr/bin/env python3
"""Local Trafilatura versus Readability benchmark for Skixx."""

from __future__ import annotations

import argparse
import json
import math
import re
import sys
import time
import warnings
from collections import Counter
from dataclasses import dataclass
from pathlib import Path
from typing import Any

warnings.filterwarnings("ignore", category=Warning, module="urllib3.*")

import lxml.html
import trafilatura
from readability import Document

EXPECTED_PAGES = 20
REQUIRED_FIELDS = ("id", "url", "snapshot", "reference", "language", "license", "notes")


class BenchmarkError(Exception):
    """Raised when the local benchmark corpus or configuration is invalid."""


@dataclass(frozen=True)
class BenchmarkPage:
    id: str
    url: str
    snapshot: Path
    reference: Path
    language: str
    license: str
    notes: str


def positive_int(value: str) -> int:
    try:
        parsed = int(value)
    except ValueError as error:
        raise argparse.ArgumentTypeError("runs must be an integer") from error
    if parsed < 1:
        raise argparse.ArgumentTypeError("runs must be at least 1")
    return parsed


def parse_args() -> argparse.Namespace:
    parser = argparse.ArgumentParser(description="Benchmark Trafilatura against Readability on local snapshots.")
    parser.add_argument("--manifest", required=True, type=Path, help="path to benchmark manifest.json")
    parser.add_argument("--runs", type=positive_int, default=3, help="timed extraction runs per page (default: 3)")
    parser.add_argument("--json", type=Path, help="optional path for stable machine-readable JSON output")
    return parser.parse_args()


def load_manifest(path: Path) -> list[BenchmarkPage]:
    try:
        raw = json.loads(path.read_text(encoding="utf-8"))
    except OSError as error:
        raise BenchmarkError(f"read manifest {path}: {error}") from error
    except json.JSONDecodeError as error:
        raise BenchmarkError(f"decode manifest {path}: {error}") from error

    if not isinstance(raw, dict):
        raise BenchmarkError("manifest root must be an object")
    raw_pages = raw.get("pages")
    if not isinstance(raw_pages, list):
        raise BenchmarkError("manifest pages must be an array")
    if len(raw_pages) != EXPECTED_PAGES:
        raise BenchmarkError(f"manifest pages = {len(raw_pages)}, want exactly {EXPECTED_PAGES}")

    benchmark_dir = path.parent.resolve()
    pages: list[BenchmarkPage] = []
    ids: set[str] = set()
    for index, raw_page in enumerate(raw_pages):
        page = validate_page(benchmark_dir, index, raw_page)
        if page.id in ids:
            raise BenchmarkError(f"duplicate page id {page.id!r}")
        ids.add(page.id)
        pages.append(page)
    return pages


def validate_page(benchmark_dir: Path, index: int, raw_page: Any) -> BenchmarkPage:
    if not isinstance(raw_page, dict):
        raise BenchmarkError(f"page {index} must be an object")

    missing = [field for field in REQUIRED_FIELDS if field not in raw_page]
    if missing:
        raise BenchmarkError(f"page {index} missing fields: {', '.join(missing)}")

    values: dict[str, str] = {}
    for field in REQUIRED_FIELDS:
        value = raw_page[field]
        if not isinstance(value, str):
            raise BenchmarkError(f"page {index} field {field!r} must be a string")
        values[field] = value

    page_id = values["id"].strip()
    if not page_id:
        raise BenchmarkError(f"page {index} id is empty")
    for field in ("url", "language", "license"):
        if not values[field].strip():
            raise BenchmarkError(f"page {page_id} field {field!r} is empty")

    snapshot = resolve_local_path(benchmark_dir, page_id, "snapshot", values["snapshot"])
    reference = resolve_local_path(benchmark_dir, page_id, "reference", values["reference"])
    snapshot_text = read_non_empty(snapshot, page_id, "snapshot")
    reference_text = read_non_empty(reference, page_id, "reference")
    if "<" not in snapshot_text or ">" not in snapshot_text:
        raise BenchmarkError(f"page {page_id} snapshot does not contain HTML markup")
    if not reference_text.strip():
        raise BenchmarkError(f"page {page_id} reference is empty")

    return BenchmarkPage(
        id=page_id,
        url=values["url"],
        snapshot=snapshot,
        reference=reference,
        language=values["language"],
        license=values["license"],
        notes=values["notes"],
    )


def resolve_local_path(benchmark_dir: Path, page_id: str, kind: str, raw_path: str) -> Path:
    candidate = Path(raw_path)
    if candidate.is_absolute():
        raise BenchmarkError(f"page {page_id} {kind} path {raw_path!r} must be relative")
    resolved = (benchmark_dir / candidate).resolve()
    try:
        resolved.relative_to(benchmark_dir)
    except ValueError as error:
        raise BenchmarkError(f"page {page_id} {kind} path {raw_path!r} escapes benchmark directory") from error
    if not resolved.is_file():
        raise BenchmarkError(f"page {page_id} {kind} file not found: {resolved}")
    return resolved


def read_non_empty(path: Path, page_id: str, kind: str) -> str:
    try:
        text = path.read_text(encoding="utf-8")
    except OSError as error:
        raise BenchmarkError(f"read page {page_id} {kind} {path}: {error}") from error
    if not text.strip():
        raise BenchmarkError(f"page {page_id} {kind} is empty")
    return text


def tokenize(text: str) -> list[str]:
    return re.findall(r"\w+", text.casefold())


def normalize_title(text: str) -> str:
    return " ".join(re.findall(r"\w+", text.casefold()))


def strip_leading_title(text: str, title: str) -> str:
    stripped = text.lstrip()
    if title and stripped.casefold().startswith(title.casefold()):
        return stripped[len(title):].lstrip(" \t\r\n:.-—")
    return stripped


def token_f1(reference: str, candidate: str) -> float:
    reference_tokens = Counter(tokenize(reference))
    candidate_tokens = Counter(tokenize(candidate))
    overlap = sum((reference_tokens & candidate_tokens).values())
    if not reference_tokens or not candidate_tokens or overlap == 0:
        return 0.0
    precision = overlap / sum(candidate_tokens.values())
    recall = overlap / sum(reference_tokens.values())
    return 2 * precision * recall / (precision + recall)


def percentile(values: list[float], percent: float) -> float:
    if not values:
        return 0.0
    ordered = sorted(values)
    index = max(0, math.ceil(percent / 100 * len(ordered)) - 1)
    return ordered[index]


def latency_metrics(values: list[float]) -> dict[str, float]:
    return {
        "p50_ms": percentile(values, 50),
        "p95_ms": percentile(values, 95),
        "min_ms": min(values) if values else 0.0,
        "max_ms": max(values) if values else 0.0,
    }


def run_trafilatura(html: str, url: str) -> tuple[str, str]:
    raw = trafilatura.extract(
        html,
        url=url,
        output_format="json",
        with_metadata=True,
        include_comments=False,
        include_tables=True,
        include_links=False,
        include_images=False,
    )
    if raw is None:
        return "", ""
    document = json.loads(raw)
    return document.get("text") or "", document.get("title") or ""


def run_readability(html: str) -> tuple[str, str]:
    document = Document(html)
    summary = document.summary(html_partial=True)
    text = lxml.html.fromstring(summary).text_content()
    return text, document.short_title() or ""


def snapshot_title(html: str) -> str:
    try:
        return lxml.html.fromstring(html).findtext(".//title") or ""
    except lxml.etree.ParserError:
        return ""


def benchmark_page(page: BenchmarkPage, runs: int) -> dict[str, Any]:
    html = page.snapshot.read_text(encoding="utf-8")
    reference = page.reference.read_text(encoding="utf-8").strip()
    expected_title = snapshot_title(html) or page.id

    trafilatura_latencies: list[float] = []
    readability_latencies: list[float] = []
    trafilatura_text, trafilatura_title, trafilatura_error = "", "", ""
    readability_text, readability_title, readability_error = "", "", ""

    for run in range(runs):
        started = time.perf_counter()
        try:
            current_text, current_title = run_trafilatura(html, page.url)
            if run == 0:
                trafilatura_text, trafilatura_title = current_text, current_title
        except Exception as error:  # noqa: BLE001 - benchmark records per-run failures.
            if run == 0:
                trafilatura_error = f"{type(error).__name__}: {error}"
        trafilatura_latencies.append((time.perf_counter() - started) * 1000)

        started = time.perf_counter()
        try:
            current_text, current_title = run_readability(html)
            if run == 0:
                readability_text, readability_title = current_text, current_title
        except Exception as error:  # noqa: BLE001 - benchmark records per-run failures.
            if run == 0:
                readability_error = f"{type(error).__name__}: {error}"
        readability_latencies.append((time.perf_counter() - started) * 1000)

    trafilatura_body = strip_leading_title(trafilatura_text, expected_title)
    readability_body = strip_leading_title(readability_text, expected_title)

    return {
        "id": page.id,
        "url": page.url,
        "expected_title": expected_title,
        "runs": runs,
        "trafilatura": {
            "text": trafilatura_text,
            "title": trafilatura_title,
            "error": trafilatura_error,
            "f1": token_f1(reference, trafilatura_body),
            "non_empty": bool(trafilatura_text.strip()),
            "title_match": normalize_title(trafilatura_title) == normalize_title(expected_title),
            "latency": latency_metrics(trafilatura_latencies),
            "latencies_ms": trafilatura_latencies,
        },
        "readability": {
            "text": readability_text,
            "title": readability_title,
            "error": readability_error,
            "f1": token_f1(reference, readability_body),
            "non_empty": bool(readability_text.strip()),
            "title_match": normalize_title(readability_title) == normalize_title(expected_title),
            "latency": latency_metrics(readability_latencies),
            "latencies_ms": readability_latencies,
        },
    }


def summarize(pages: list[dict[str, Any]], runs: int) -> dict[str, Any]:
    def metrics(name: str) -> dict[str, Any]:
        values = [page[name] for page in pages]
        latencies = [sample for value in values for sample in value["latencies_ms"]]
        f1_scores = [value["f1"] for value in values]
        return {
            "non_empty": sum(1 for value in values if value["non_empty"]),
            "f1_mean": sum(f1_scores) / len(f1_scores) if f1_scores else 0.0,
            "f1_p50": percentile(f1_scores, 50),
            "title_accuracy": sum(1 for value in values if value["title_match"]),
            "latency_samples": len(latencies),
            "latency": latency_metrics(latencies),
            "errors": sum(1 for value in values if value["error"]),
        }

    trafilatura = metrics("trafilatura")
    readability = metrics("readability")
    return {
        "versions": {
            "python": sys.version.split()[0],
            "trafilatura": trafilatura_version(),
            "readability": readability_version(),
            "lxml": lxml_version(),
        },
        "pages": len(pages),
        "runs_per_page": runs,
        "trafilatura": trafilatura,
        "readability": readability,
        "criteria": {
            "pages_processed": len(pages) == EXPECTED_PAGES,
            "f1_at_least_readability": trafilatura["f1_mean"] >= readability["f1_mean"],
            "p95_under_500ms": trafilatura["latency"]["p95_ms"] < 500,
        },
    }


def trafilatura_version() -> str:
    return getattr(trafilatura, "__version__", "unknown")


def readability_version() -> str:
    try:
        import readability

        return getattr(readability, "__version__", "unknown")
    except Exception:  # noqa: BLE001 - version discovery must not break the benchmark.
        return "unknown"


def lxml_version() -> str:
    return getattr(lxml.etree, "__version__", "unknown")


def print_report(pages: list[dict[str, Any]], summary: dict[str, Any]) -> None:
    versions = summary["versions"]
    print("Trafilatura versus Readability benchmark")
    print(
        f"Python {versions['python']} | trafilatura {versions['trafilatura']} | "
        f"readability-lxml {versions['readability']} | runs/page {summary['runs_per_page']}"
    )
    print("")
    print("Per page")
    for page in pages:
        trafilatura = page["trafilatura"]
        readability = page["readability"]
        title = "ok" if trafilatura["title_match"] else "no"
        print(
            f"{page['id']}  F1 traf={trafilatura['f1']:.4f} read={readability['f1']:.4f}  "
            f"title={title}  traf={trafilatura['latency']['p50_ms']:.1f}ms "
            f"read={readability['latency']['p50_ms']:.1f}ms"
        )
        if trafilatura["error"]:
            print(f"    trafilatura error: {trafilatura['error']}")
        if readability["error"]:
            print(f"    readability error: {readability['error']}")
    print("")
    print("Summary")
    for name in ("trafilatura", "readability"):
        metrics = summary[name]
        latency = metrics["latency"]
        print(
            f"{name}: non_empty={metrics['non_empty']}/{summary['pages']} "
            f"F1 mean={metrics['f1_mean']:.4f} p50={metrics['f1_p50']:.4f} "
            f"title={metrics['title_accuracy']}/{summary['pages']} "
            f"p50={latency['p50_ms']:.1f}ms p95={latency['p95_ms']:.1f}ms "
            f"samples={metrics['latency_samples']} errors={metrics['errors']}"
        )
    print("")
    print("Criteria")
    for name, passed in summary["criteria"].items():
        print(f"  {'PASS' if passed else 'FAIL'} {name}")


def write_json(path: Path, pages: list[dict[str, Any]], summary: dict[str, Any]) -> None:
    try:
        path.parent.mkdir(parents=True, exist_ok=True)
        path.write_text(
            json.dumps({"summary": summary, "pages": pages}, ensure_ascii=False, indent=2, sort_keys=True) + "\n",
            encoding="utf-8",
        )
    except OSError as error:
        raise BenchmarkError(f"write JSON report {path}: {error}") from error


def main() -> int:
    args = parse_args()
    try:
        pages = load_manifest(args.manifest.resolve())
        results = [benchmark_page(page, args.runs) for page in pages]
        summary = summarize(results, args.runs)
        if args.json:
            write_json(args.json, results, summary)
    except BenchmarkError as error:
        print(f"benchmark error: {error}", file=sys.stderr)
        return 2

    print_report(results, summary)
    return 0 if all(summary["criteria"].values()) else 1


if __name__ == "__main__":
    raise SystemExit(main())
