# Trafilatura benchmark corpus

## Provenance

- Source: Project Gutenberg eBook #11339, *Aesop's Fables; a new translation*.
- Author: Aesop.
- Translator: V. S. Vernon Jones.
- Publication year: 1912.
- License: Public Domain.
- Source URL: https://www.gutenberg.org/ebooks/11339

The 20 HTML snapshots are local, deterministic pages derived from 20 distinct fables in the Gutenberg plain-text edition. No network access is performed by the benchmark.

## References

`reference/*.txt` contains the fable body copied from the Project Gutenberg plain text. References were not produced with Trafilatura or Readability.

## Snapshots

`pages/*.html` contains synthetic HTML chrome around each fable: headers, navigation, asides, footers, inline CSS/JS, links, and fake image references. Images and other assets are not loaded by the benchmark.

## Structure

```text
manifest.json
pages/001.html ... 020.html
reference/001.txt ... 020.txt
```

Each manifest page has a unique `id`, a Gutenberg `url` with fragment, relative `snapshot` and `reference` paths, `language`, `license`, and `notes`.

## Run

```sh
/tmp/skixx-trafilatura-venv/bin/python scripts/benchmark_trafilatura.py \
  --manifest testdata/benchmark/trafilatura/manifest.json \
  --runs 3
```

Optional stable JSON output:

```sh
/tmp/skixx-trafilatura-venv/bin/python scripts/benchmark_trafilatura.py \
  --manifest testdata/benchmark/trafilatura/manifest.json \
  --runs 3 \
  --json /tmp/trafilatura-benchmark.json
```

## Limits

- Only one book, one translator, and 20 short fables.
- Synthetic chrome is simpler than real websites.
- References are closely aligned with the fable bodies, so token F1 is saturated.
- No long real pages, tables, comments, paywalls, or dynamic JavaScript.
- Latencies are local and single-machine; `--runs` reduces but does not remove noise.
