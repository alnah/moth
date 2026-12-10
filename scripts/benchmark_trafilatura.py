#!/usr/bin/env python3
"""Local Trafilatura versus Readability benchmark for Moth."""

from __future__ import annotations

import argparse
import json
import math
import re
import sys
import time
import warnings
from collections import Counter
from pathlib import Path
from typing import Any

warnings.filterwarnings("ignore", category=Warning, module="urllib3.*")

import lxml.html
import trafilatura
from readability import Document


def parse_args() -> argparse.Namespace:
    parser = argparse.ArgumentParser(description="Benchmark Trafilatura against Readability on local snapshots.")
    parser.add_argument("--manifest", required=True, type=Path, help="path to benchmark manifest.json")
    parser.add_argument("--json", type=Path, help="optional path for machine-readable JSON output")
    return parser.parse_args()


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


def benchmark_page(manifest_path: Path, page: dict[str, Any]) -> dict[str, Any]:
    benchmark_dir = manifest_path.parent
    snapshot_path = benchmark_dir / page["snapshot"]
    reference_path = benchmark_dir / page["reference"]
    html = snapshot_path.read_text(encoding="utf-8")
    reference = reference_path.read_text(encoding="utf-8").strip()
    expected_title = snapshot_title(html) or page["id"]

    started = time.perf_counter()
    try:
        trafilatura_text, trafilatura_title = run_trafilatura(html, page["url"])
        trafilatura_error = ""
    except Exception as error:  # noqa: BLE001 - benchmark records per-page failures.
        trafilatura_text, trafilatura_title = "", ""
        trafilatura_error = f"{type(error).__name__}: {error}"
    trafilatura_ms = (time.perf_counter() - started) * 1000

    started = time.perf_counter()
    try:
        readability_text, readability_title = run_readability(html)
        readability_error = ""
    except Exception as error:  # noqa: BLE001 - benchmark records per-page failures.
        readability_text, readability_title = "", ""
        readability_error = f"{type(error).__name__}: {error}"
    readability_ms = (time.perf_counter() - started) * 1000

    trafilatura_body = strip_leading_title(trafilatura_text, expected_title)
    readability_body = strip_leading_title(readability_text, expected_title)

    return {
        "id": page["id"],
        "url": page["url"],
        "trafilatura": {
            "text": trafilatura_text,
            "title": trafilatura_title,
            "error": trafilatura_error,
            "f1": token_f1(reference, trafilatura_body),
            "non_empty": bool(trafilatura_text.strip()),
            "title_match": normalize_title(trafilatura_title) == normalize_title(expected_title),
            "latency_ms": trafilatura_ms,
        },
        "readability": {
            "text": readability_text,
            "title": readability_title,
            "error": readability_error,
            "f1": token_f1(reference, readability_body),
            "non_empty": bool(readability_text.strip()),
            "title_match": normalize_title(readability_title) == normalize_title(expected_title),
            "latency_ms": readability_ms,
        },
        "expected_title": expected_title,
    }


def summarize(pages: list[dict[str, Any]]) -> dict[str, Any]:
    def metrics(name: str) -> dict[str, Any]:
        values = [page[name] for page in pages]
        f1_scores = [value["f1"] for value in values]
        latencies = [value["latency_ms"] for value in values]
        return {
            "non_empty": sum(1 for value in values if value["non_empty"]),
            "f1_mean": sum(f1_scores) / len(f1_scores) if f1_scores else 0.0,
            "f1_p50": percentile(f1_scores, 50),
            "title_accuracy": sum(1 for value in values if value["title_match"]),
            "p50_ms": percentile(latencies, 50),
            "p95_ms": percentile(latencies, 95),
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
        "trafilatura": trafilatura,
        "readability": readability,
        "criteria": {
            "pages_processed": len(pages) == 20,
            "f1_at_least_readability": trafilatura["f1_mean"] >= readability["f1_mean"],
            "p95_under_500ms": trafilatura["p95_ms"] < 500,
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
    print(f"Python {versions['python']} | trafilatura {versions['trafilatura']} | readability-lxml {versions['readability']}")
    print("")
    print("Per page")
    for page in pages:
        trafilatura = page["trafilatura"]
        readability = page["readability"]
        title = "ok" if trafilatura["title_match"] else "no"
        print(
            f"{page['id']}  F1 traf={trafilatura['f1']:.4f} read={readability['f1']:.4f}  "
            f"title={title}  traf={trafilatura['latency_ms']:.1f}ms read={readability['latency_ms']:.1f}ms"
        )
        if trafilatura["error"]:
            print(f"    trafilatura error: {trafilatura['error']}")
        if readability["error"]:
            print(f"    readability error: {readability['error']}")
    print("")
    print("Summary")
    for name in ("trafilatura", "readability"):
        metrics = summary[name]
        print(
            f"{name}: non_empty={metrics['non_empty']}/{summary['pages']} "
            f"F1 mean={metrics['f1_mean']:.4f} p50={metrics['f1_p50']:.4f} "
            f"title={metrics['title_accuracy']}/{summary['pages']} "
            f"p50={metrics['p50_ms']:.1f}ms p95={metrics['p95_ms']:.1f}ms "
            f"errors={metrics['errors']}"
        )
    print("")
    print("Criteria")
    for name, passed in summary["criteria"].items():
        print(f"  {'PASS' if passed else 'FAIL'} {name}")


def main() -> int:
    args = parse_args()
    manifest_path = args.manifest.resolve()
    manifest = json.loads(manifest_path.read_text(encoding="utf-8"))
    pages = [benchmark_page(manifest_path, page) for page in manifest["pages"]]
    summary = summarize(pages)
    print_report(pages, summary)

    if args.json:
        args.json.parent.mkdir(parents=True, exist_ok=True)
        args.json.write_text(
            json.dumps({"summary": summary, "pages": pages}, ensure_ascii=False, indent=2) + "\n",
            encoding="utf-8",
        )

    return 0 if all(summary["criteria"].values()) else 1


if __name__ == "__main__":
    raise SystemExit(main())
