# Moth

[![CI](https://github.com/alnah/moth/actions/workflows/ci.yml/badge.svg)](https://github.com/alnah/moth/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/alnah/moth)](https://github.com/alnah/moth/releases)
[![Codecov](https://codecov.io/gh/alnah/moth/graph/badge.svg)](https://codecov.io/gh/alnah/moth)
[![Go Reference](https://pkg.go.dev/badge/github.com/alnah/moth.svg)](https://pkg.go.dev/github.com/alnah/moth)

> Moth is a command-line interface (CLI) that discovers, retrieves,
> extracts, transcribes, and normalizes web and media content as JSON
> for educational purpose.

Moth runs provider API calls, browser capture, and local acquisition tools from
one JSON-first CLI. Coding agents can use its JSON output. Moth keeps no
provider response cache and no database to respect content creators and
providers. Teachers, schools, publishers, or learners should pair it with
[Ogmi](https://github.com/alnah/ogmi) to design educational materials based on
authentic documents.

## Status

Moth is v0 software. Commands and JSON structures may change before a stable
release.

Moth is not affiliated with Brave, YouTube, Google, Podcast Index, AssemblyAI,
OpenAI, Chrome, Chromium, yt-dlp, FFmpeg, Poppler, OCRmyPDF, Tesseract, or any
content provider. Provider APIs, websites, and downloaded content keep their
own terms and rights.

## What it does

- Returns JSON by default.
- Groups commands by resource: web, images, videos, audio, PDF, browser,
  YouTube, podcast, and tools.
- Searches web, image, and video results through Brave Search.
- Retrieves 1 to 20 URLs per call, extracts text with Trafilatura, and lists
  page links, with optional browser rendering and a local visible-text
  fallback.
- Searches YouTube, gets YouTube metadata, downloads subtitles, and extracts
  audio through `yt-dlp`.
- Searches podcasts through Podcast Index, lists episodes with published
  transcripts, downloads episode audio, and reads episode transcripts.
- Extracts PDF text with optional OCR fallback.
- Transcribes local audio files and podcast episodes through AssemblyAI or
  OpenAI, with optional diarization and speaker names.
- Starts and controls a persistent Chrome/Chromium browser.
- Captures browser screenshots, PDFs, downloads, response metadata,
  accessibility trees with node ids and bounds, and manual challenge state.
- Reports external tool availability with `moth tools check`.
- Prints a machine-readable command schema with `moth schema`.

## Install

### Go install

```sh
go install github.com/alnah/moth/cmd/moth@latest
```

### Release assets

Tagged releases publish archives and checksums on GitHub Releases.

```text
https://github.com/alnah/moth/releases
```

### Python and Trafilatura

Text extraction through Trafilatura needs Python 3 and the `trafilatura`
package. Moth does not install Python automatically.

Unix:

```sh
python3 -m venv .venv
. .venv/bin/activate
python -m pip install --upgrade pip
python -m pip install trafilatura==2.4.0
export MOTH_TRAFILATURA_PYTHON="$PWD/.venv/bin/python"
```

Windows PowerShell:

```powershell
py -3 -m venv .venv
.venv\Scripts\Activate.ps1
python -m pip install --upgrade pip
python -m pip install trafilatura==2.4.0
$env:MOTH_TRAFILATURA_PYTHON = "$PWD\.venv\Scripts\python.exe"
```

Interpreter resolution order:

1. `MOTH_TRAFILATURA_PYTHON`
2. Moth virtual environment:
   - Unix: `$XDG_DATA_HOME/moth/venv/bin/python`, otherwise
     `~/.local/share/moth/venv/bin/python`
   - Windows: `%LOCALAPPDATA%\moth\venv\Scripts\python.exe`
3. `python3` from `PATH`, then `python` from `PATH`

`MOTH_TRAFILATURA_PYTHON` is a path setting, not a credential. The value is
never logged. If Python or Trafilatura is unavailable, automatic extraction
falls back to visible HTML text.

## Quick start

Print the installed version and inspect the command schema:

```sh
moth version
moth --version
moth schema --pretty
```

Inspect required and optional external tools:

```sh
moth tools check --pretty
moth tools check --tool ffmpeg --tool tesseract --pretty
```

Retrieve and extract one or more URLs:

```sh
moth web fetch https://example.com --text --pretty
moth web fetch https://example.com https://example.org --text --pretty
```

One call accepts 1 to 20 URLs and fetches them sequentially in argument
order, so a batch costs one process instead of one per URL. The result is one
`content_pack` whose items are concatenated and whose warnings are merged once
in first-seen order, item warnings included. A failing URL keeps its successful
siblings: the pack carries one `fetch_failed` warning, lists the failed URL
under `metadata.failed_urls`, and the command still exits 0. Only a call where
every URL fails exits non-zero, names the failing URLs, and prints no partial
output.

Page text is extracted by default, so `--text` is optional and
`--text=false` skips extraction. By default, one item's text stops at 64 KiB on
a whole word, then the item sets `truncated` to true and both the item and the
pack carry the `truncated` warning. `--max-text-bytes N` replaces that ceiling
for one call, upward or downward; zero and negative values fail as
`invalid_arguments`. `limits.max_text_bytes` in the `--config` file sets the
same ceiling when the flag is absent, must be greater than 0, and defaults to
65536 bytes (64 KiB); the flag wins when both are present. The budget applies
only when text extraction runs, so `--text=false` and `--raw` ignore it. Every
fetched page item with extracted text publishes the shared text accounting
schema described under Output, so a consumer reads the kept, source, and budget
byte counts and locates the truncation without guessing the default.

Select the extractor explicitly:

```sh
moth web fetch https://example.com --text --extractor auto --pretty
moth web fetch https://example.com --text --extractor trafilatura --pretty
moth web fetch https://example.com --text --extractor visible --pretty
```

Extractor modes:

- `auto` tries Trafilatura, then silently falls back to visible HTML text when
  Python, Trafilatura, or extraction output is unavailable.
- `trafilatura` uses Trafilatura only and returns the extraction error instead
  of falling back.
- `visible` uses local visible HTML text only and never starts Python.

Page links are always extracted from HTML, with or without text, and never
depend on the selected extractor.

Cache HTTP responses across runs:

```sh
moth web fetch https://example.com --cache-dir .moth-cache
moth web fetch https://example.com --no-cache
```

Caching stays off unless `--cache-dir` names a directory. Entries are keyed by
URL, written with owner-only permissions, and reused by later runs until the
directory is removed. A cached body larger than the request byte limit counts
as a miss, so the cache never bypasses a bound. With a cache attached, each
plain HTTP item reports `metadata.cache` as `hit` or `miss`, so a caller can
tell a network fetch from a reused response. `--no-cache` turns caching off
explicitly and excludes `--cache-dir`. The cache covers plain HTTP fetches only:
`--render` always goes to the browser, and entries are never revalidated or
expired, so remove the directory when freshness matters.

`--render` performs one navigation per URL. The item reports `metadata.status`,
the HTTP status of the navigation response, or 0 when the browser records none,
and `metadata.timings` with `spawn`, `navigation`, `wait`, `body`, and `total`
as Go duration strings, so a slow render can be attributed to one phase.
`navigation`, `wait`, `body`, and `total` come from the browser; `total` is
wall-clock for the render and is at least the sum of `navigation`, `wait`, and
`body`. `spawn` is the rest of the browser call, such as a cold daemon start and
transport, and is never negative. Compare warm fetches on `navigation` and
`total`, because a first fetch also pays `spawn` and is not a navigation
regression. The status and HTML come from that single navigation, and the page
load wait stays unchanged. `--render` follows browser isolation: with container
isolation and no container runtime the fetch fails with
`browser_isolation_unavailable` instead of rendering, and `browser.isolation=host`
is the explicit fallback to render on the host. There is no automatic fallback,
so a degraded browser never turns into a host render.

Download one raw response body without extraction:

```sh
moth web fetch https://example.com/data.json --raw --output-file data.json
moth web fetch https://example.com/report.pdf --raw --output-dir downloads
```

`--raw` performs one HTTP download and writes the exact server bytes with
owner-only permissions to `--output-file`, to a generated file below
`--output-dir`, or to standard output with `--output -`. It accepts exactly one
URL, requires one of those destinations, and rejects `--render` and an explicit
`--text`: raw mode never renders and never extracts text, and `--extractor` does
not apply. A directory destination derives the file name from the URL last path
segment, keeps portable file name characters only, and adds a numeric suffix
instead of overwriting an existing file. A destination on disk prints a
`content_pack` manifest with one `file` item whose `metadata.artifacts` entry
records the server `content_type`, or `application/octet-stream` when the server
omits one. `--output -` writes the bytes alone, with no manifest.

Search the web, images, and videos:

```sh
BRAVE_API_KEY=... moth web search "open data portals" --limit 5 --pretty
BRAVE_API_KEY=... moth images search "open data" --limit 5 --pretty
BRAVE_API_KEY=... moth videos search "open data" --limit 5 --pretty
```

Any search group accepts `--strict`: it keeps, in provider order, only items
whose combined title and text carry every query term. Matching is
case-insensitive, the provider query stays unchanged, and the flag is off by
default, so existing calls keep every provider item. Filtering may drop a
relevant item that never repeats a query term, so enable it only when off-topic
results cost more than a missing one. When nothing survives the filter, the
pack reports `no_results` after the filter.

Every search group reports `low_relevance` when no returned item carries every
query term: the pack keeps every provider item and adds the warning, so an
off-topic result stays visible but flagged instead of disappearing. The check
uses the same case-insensitive query-term match as `--strict` and never drops
an item by itself. An empty result reports `no_results` alone, never
`low_relevance`.

Get YouTube metadata:

```sh
YOUTUBE_API_KEY=... moth youtube metadata VIDEO_ID --pretty
YOUTUBE_API_KEY=... moth youtube metadata https://youtu.be/VIDEO_ID --pretty
```

Transcribe a local file and inspect provider capabilities:

```sh
ASSEMBLYAI_API_KEY=... moth audio transcribe talk.mp3 --provider assemblyai --diarization
OPENAI_API_KEY=... moth audio transcribe talk.mp3 --provider openai
moth audio transcribe --capabilities --provider openai --pretty
```

Pass `-` as the file to read the audio from standard input.

Extract PDF text:

```sh
moth pdf extract-text document.pdf --pretty
moth pdf extract-text scan.pdf --ocr --ocr-language fra --output-file scan.txt
```

Remote PDFs are not fetched: download the file first, then pass its local path.
Pass `-` as the file to read the PDF from standard input.

PDF text is capped at 64 KiB by default. `--max-text-bytes N` changes the cap,
and `--max-text-bytes 0` disables it. Extracted PDF text publishes the shared
accounting schema described under Output; a cut also sets `truncated: true`,
appends the `truncated` warning, and publishes `metadata.text_truncated_at`.
`--pages 1-40` extracts one inclusive, one-based page range; `--pages 7`
selects a single page. A ranged extraction publishes `page_start`, `page_end`,
`pages_returned`, and, when pdfinfo is available, `pages_total`. A selection
beyond the document total fails as `invalid_arguments` with exit code 2
before pdftotext runs, and the message names the requested range and the
reported total. Without pdfinfo the bound is skipped and the range is still
passed to pdftotext best effort. With `--output-file`, the file receives the
text and stdout carries the pack without `text`, so the payload is not
duplicated.

Start a persistent browser, open a page, and inspect it:

```sh
moth browser session start --scope local
moth browser page open https://example.com --profile research
moth browser page list --profile research --pretty
moth browser interact click '#accept' --page PAGE_ID
moth browser interact click --a11y-id 27 --page PAGE_ID
moth browser capture screenshot https://example.com --output-file shot.png
moth browser capture screenshot --output-file active.png --page PAGE_ID
moth browser capture screenshot https://example.com --output-file half.png --scale 0.5
moth browser inspect accessibility --page PAGE_ID --max-depth 3
moth browser session stop --scope local --profile research --yes
moth browser maintenance prune --dry-run
moth browser maintenance reap --all --dry-run
```

## Agent workflow

The schema is the first discovery step. Its `global_flags` section lists the
root persistent flags shared by every command. Artifact destinations are
published per command instead: `--output-file` and `--output-dir` appear only
in commands whose `artifacts` array names that kind, so no command is promised
a flag it rejects. Each command entry lists paths,
flags, effects, output schemas, declared artifact destinations, examples, and
exit codes without network access or credentials. Required flags, such as
`--output-file` for `podcast audio`, carry `"required": true`.

```sh
# Discover the machine-readable contract.
moth schema
moth schema web.search --pretty
moth schema web --pretty
moth schema browser.capture --pretty

# Search, then retrieve one result.
moth web search "open data portals" --limit 5 --pretty
moth web fetch https://example.com --text --pretty

# Use the persistent browser and inspect the page.
moth browser session start --scope local
moth browser page open https://example.com --profile research
moth browser page list --profile research --pretty
moth browser inspect accessibility --page PAGE_ID --max-depth 3
moth browser interact click --a11y-id 27 --page PAGE_ID
moth browser session stop --profile research --yes
```

Agent contract:

- Data commands print exactly one JSON document per run. Without `--output`,
  that document goes to standard output; in a non-interactive run, stderr is empty.
- Failures are JSON documents too: the error document goes to standard error
  and stdout is empty, with a non-zero exit code. Error documents carry `code`
  and `message`, plus `hint` and `docs` when the CLI can offer guidance. They
  also carry a `warnings` array.
- Content, browser, daemon, and tools result documents always include a
  `warnings` array, present even when empty. `version`, `schema`, and
  `--capabilities` documents carry no warnings.
- Content packs repeat item warnings at pack level: pack warnings keep their
  order, item warnings follow in item order, and an item warning is added only
  when the pack does not already carry it. Items keep their own `warnings`
  array, so a consumer reading only pack warnings still sees every code.
- An exit code of 0 is verifiable. A content pack proves success through
  `items`, an explicit `warnings` entry, or an artifact manifest whose entry has
  an absolute `path`, a `bytes` value equal to the file size, and a
  `content_type`. An empty pack gains `empty_result`, and an item that publishes
  an empty artifact manifest gains `missing_artifact`, so an empty success
  always names why it is empty. Documents that are not content packs are
  self-describing: they carry a `type` and a non-null payload.
- Read warnings even when the exit code is 0: an empty result can be a success
  with warnings. `web`, `images`, and `videos search`, `youtube search` and
  `metadata`, and `podcast search` and `episodes` report empty `items` with the
  `no_results` warning; a non-empty search reports `low_relevance` when no item
  carries every query term, so off-topic items stay visible and flagged;
  `podcast transcript` reports `no_transcript_found` when
  no transcript matches; `youtube subtitles` reports `automatic_fallback` when
  no published subtitle was written and a retry produced automatic captions,
  and `language_unavailable` when at least one requested `--language` has no
  subtitle file; a run that produces no subtitle file at all fails with
  `language_unavailable` and exit code 1; `web fetch`
  reports `text_unsupported` when text extraction targets a non-HTML file,
  `truncated` when item text reaches the configured text budget (64 KiB by
  default), and `fetch_failed`
  when at least one URL of a batch fails. `web fetch` also reports
  `empty_page` when a page has no visible text, `captcha_possible` when the body
  carries a reCAPTCHA, hCaptcha, or Turnstile widget, `login_wall` when sign-in
  text pairs with a login URL or a known login host, or the body carries a
  password field, and `login_required` when the visible text names gated content
  such as members only, subscribers only, or login required. Detection is
  heuristic: it reads URL, body, and visible text markers, never solves a
  challenge, and never changes the exit code. It reports captcha_possible
  alongside a login warning when both apply, and prefers login_required over
  login_wall.
- `moth schema [command-path]` prints the versioned `cli_schema` document.
  Pass an exact command ID such as `web.search`, or a command path such as
  `web`, `browser page`, or `browser.capture` at any depth, to print that
  command or every command below it. Dots and spaces both separate path
  segments, so `browser.capture` and `browser capture` select the same group.
  An exact command ID wins over a group path; a selection that matches neither
  fails with an invalid arguments error. `global_flags` lists the root flags;
  command `flags` set `required: true` only for flags every run needs and
  describe conditional requirements in the flag text. The `artifacts` array
  names the destination kinds a command can write: `file` for `--output-file`,
  `directory` for `--output-dir`, and empty when the command writes none. The
  `output_modes` array publishes the same destinations as `json` for `--output`,
  `artifact_file` for `--output-file`, and `artifact_dir` for `--output-dir`,
  in that order. The `output_kind` field classifies the success result from
  `output_schema` and `artifacts`: `artifact` for a `content_pack` declaring an
  artifact destination, `pack` for any other `content_pack`, and `document` for
  every other schema, such as `version`, `schema`, or `tools check`.
  Artifact destinations are absent from `global_flags`; read the command
  `flags` list before passing one.
  `warning_codes` and `error_codes` publish every public code with a
  description in ascending order, so agents can discover them without a run.
  The Warning codes table below lists the same warning codes. Recipe signals
  are validated against `warning_codes`, and `when` error codes against
  `error_codes`. `next` publishes one entry
  per catalog command, including empty arrays, so agents can follow a result
  to the command that reads it; every cited command, flag, and warning is
  validated against the catalog before publication, every `when` cites a real
  output fact or a published warning/error code, and every edge source is a
  recipe step. `recipes` publishes twenty-one named workflows with steps,
  trigger signals, cost, and failure guidance; every consecutive step pair is
  a published `next` edge. A non-blocking lint reports flow edges that no
  recipe pair exercises; branch, recovery, and terminal edges are excluded.
  `moth schema web.fetch --pretty` prints one command entry.
- `moth help [command]` prints human-readable catalog help, such as
  `moth help browser page open` for one command; without `--json`, help stays
  text. Each help page, root included, ends with a `Streams` section stating
  where success, error, and warning output goes. The success invariant applies
  to data commands only: a `pack` or `artifact` command exiting 0 implies items,
  warnings, or one artifact on disk. `document` commands such as `version`,
  `schema`, and `tools check` exit 0 without pack evidence. `moth help --json [command]`
  is equivalent to `moth schema [command]`: it prints the same `cli_schema`
  document for the same selection, and `--pretty` indents it. `--json` needs no
  configuration and no runtime dependency.
- `--limit N` bounds provider-backed result lists to 1-20 inclusive and
  defaults to 10. Values outside the range fail with an invalid arguments error
  before any provider call. `--offset` paginates search results and accepts 0
  through 9 inclusive; other values fail with an invalid arguments error before
  any provider call. `--lang` takes an ISO 639-1 language code and `--country`
  an ISO 3166-1 alpha-2 country code, both case-insensitively. An empty query,
  an unknown code, or an out-of-range offset never reaches the provider.
- Provider-backed lists report what the provider returned. `podcast search` and
  `podcast episodes` set `metadata.count` to the exact number of returned
  `items`. `youtube search` keeps `metadata.total_results`, a provider estimate
  of all matching videos, and sets `metadata.has_more` to true when
  `metadata.next_page_token` is present.
- `moth pdf extract-text` and `moth audio transcribe` validate their local
  input before any external tool or provider runs: a missing or unreadable
  path, and a non-regular absolute path, fail with exit code 3, and no tool or
  provider runs. A relative path is passed unchanged to the command adapter,
  which stats it against the working directory before tool or provider work;
  its filesystem causes also keep exit code 3. `moth pdf extract-text` reports
  extraction metadata. `metadata.source` echoes
  the local path as given, `metadata.ocr_used` is true only when the OCR pass
  produced the returned text, and `pages_returned` counts the returned
  pdftotext pages from form feed separators, omitted when the text is blank.
  Blank text also adds the `no_text` warning to the item and repeats it at pack
  level.
- `moth images search` reports image metadata. `metadata.width` and
  `metadata.height` hold the full image dimensions, while
  `metadata.thumbnail_width` and `metadata.thumbnail_height` hold the thumbnail
  dimensions; each is omitted when the provider does not report it.
  `metadata.format` is the MIME type derived from the image URL extension,
  case-insensitively and ignoring query strings and fragments: `.jpg` and
  `.jpeg` map to `image/jpeg`, while `.png`, `.webp`, `.gif`, `.avif`, and
  `.svg` map to `image/png`, `image/webp`, `image/gif`, `image/avif`, and
  `image/svg+xml`. The field is absent when the extension is unknown. The
  provider does not report image byte size, so image metadata carries no bytes
  field.
- `--profile NAME` selects a browser profile. Names are 1-64 characters from
  `A-Z`, `a-z`, `0-9`, `.`, `-`, and `_`, and must not start with a dot. An
  explicit empty or invalid name fails with an invalid arguments error before
  any browser call or approval prompt. Omit the flag to use the default
  profile.
- `--page PAGE_ID` targets one page; omitting it targets the active page
  recorded in browser state. Inspection commands and `page close` repair a
  stale recorded id to the most recently used live page, and a named id that no
  longer exists fails with `page_not_found` and exit 1.
- `moth browser capture screenshot` and `moth browser capture pdf` accept one
  optional URL. With a URL they render a fresh stateless page; without it they
  capture the selected persistent page without reloading it, and a missing page
  fails with `page_not_found`. `--profile`, `--session`, and `--page` are
  accepted only without a URL. `moth browser inspect metadata` follows the same
  rule and probes the selected page URL when no URL is given.
- `moth browser inspect accessibility` prints `tree.nodes`, one entry per
  unignored accessibility node. `role`, `name`, and `value` hold the
  accessibility values. `id` is the decimal backend DOM node id, or the
  accessibility node id when the backend id is absent. `state` carries the
  boolean properties `disabled`, `checked`, `expanded`, `selected`, `focused`,
  `required`, `readonly`, and `multiline`, each present only when true, so
  `state` is an empty object when no property is set. An absent, false, or
  tristate `mixed` property reports false.
  `bounds` holds the node rectangle in CSS pixels as `x`, `y`, `width`, and
  `height`: the accessibility rect when the tree reports one, otherwise the DOM
  content rect. It is omitted when the node has no layout box or no backend DOM
  node id. Rect coordinates are relative to the viewport of the frame that owns
  the node, so nodes inside a nested frame report frame-local coordinates.
- `moth browser interact click --a11y-id ID` and `moth browser interact type
  --a11y-id ID TEXT` act on the node with that accessibility `id` instead of a
  selector. Only decimal backend DOM node ids are targetable: an empty,
  non-decimal, or unknown id fails with `selector_not_found` and names the id.
  Pair `--a11y-id` with the flags of the selected page, and pass no selector to
  `click` and no selector with the text to `type`. A backend node id outlives
  its node: an id that no longer resolves to an attached element after a
  navigation fails with `selector_not_found`, names the id, and never reports
  `element_not_interactive`.
- `moth browser inspect metadata` prints `response` with the final `url`,
  `status`, `content_type`, bounded `headers`, `body_bytes`, `body_truncated`,
  `redirects`, and `elapsed_ms`. Without a URL it probes the selected
  persistent page URL; a missing page fails with `page_not_found`. URL
  fragments are removed from `url` and from
  each redirect. `headers` drops `authorization`, `cookie`,
  `proxy-authorization`, and `set-cookie`, lowercases names, lists
  `content-type` then `cache-control` before the rest, and stops at
  `--max-header-bytes` bytes (default 4096); `headers` is omitted when no entry
  fits.
  `body_bytes` is the declared `Content-Length` when the server sends one,
  otherwise the bytes drained up to 1 MiB. `body_truncated` is true only when
  that bound stops an undeclared body. `redirects` lists the followed hop URLs
  in order, final URL included, initial URL excluded, and is omitted when the
  response is not redirected. `elapsed_ms` covers the request through the end
  of the body read, in milliseconds, and is always present.
- `--timeout D`, `--max-bytes N`, `--retries N`, `--retry-base D`, and
  `--retry-max D` bound runtime work. `--timeout 0` disables the command
  deadline. `--max-bytes`, `--retry-base`, and `--retry-max` must be greater
  than 0, and `--retry-base` must not exceed `--retry-max`. `--retries` must be
  at least 0. Out-of-range values, from flags or config, fail with an invalid
  arguments error before any provider call.
- `moth pdf extract-text -` and `moth audio transcribe -` read their payload
  from standard input. Moth copies stdin into one owner-only temporary file,
  applies `--max-bytes`, rejects an empty payload with `invalid_arguments`, and
  removes the file before exiting. The `-` placeholder is not a path, so path
  validation does not apply to it. `web fetch` and `podcast audio` read no
  stdin and reject `-`.
- `--retries N` retries transient HTTP failures with exponential backoff
  derived from `--retry-base` and capped by `--retry-max`. Retryable failures
  are connection timeouts, connection resets, and HTTP 408, 409, 425, 429,
  500, 502, 503, and 504. A `Retry-After` response header overrides the
  computed delay. `web fetch` HTTP downloads make N+1 attempts, so
  `--retries 0` makes one attempt. Provider API clients make three attempts
  by default; a positive `--retries` sets their total attempts to N+1.
- `--output PATH` writes the success JSON command document to a file instead
  of standard output. `--output -` keeps the document on standard output, the
  default. `moth help` and `moth schema` ignore `--output`.
- `--output-file PATH` and `--output-dir DIR` write command artifacts such as
  screenshots, PDFs, browser downloads, raw fetch bodies, YouTube audio and
  subtitles, podcast episode audio, and extracted PDF text. `web fetch --raw`
  accepts either destination, YouTube audio and subtitles use `--output-dir`,
  and the other artifact commands use `--output-file`.
  Omit `--output-dir` for `youtube audio` and `youtube subtitles` to write into
  the user cache directory `moth/artifacts`, such as `~/.cache/moth/artifacts`
  on Linux, `~/Library/Caches/moth/artifacts` on macOS, or
  `%LocalAppData%\moth\artifacts` on Windows; Moth creates it with private
  permissions. `web fetch --raw` requires `--output-file`, `--output-dir`, or
  `--output -`.
  Every artifact destination and manifest `path` is absolute, and `bytes` is
  measured after the write. Commands writing an artifact print a `content_pack`
  manifest on stdout while the artifact files are written to disk. The manifest
  holds one item whose `metadata.artifacts` list names every file on disk in
  command order, with `path`, `bytes`, and `content_type`; `--output` writes the
  manifest to a file instead. Legacy `metadata.path` and `metadata.paths` fields
  remain for compatibility, and missing files are omitted. A file over
  `limits.max_bytes` is removed and fails with `file_too_large`, never a missing
  path. A `--max-filesize` refusal from yt-dlp fails the same way, whatever the
  output channel and exit code, and so does a limited YouTube download that
  prints no path at all, because yt-dlp can abort it silently. Commands that do not declare an artifact
  destination reject these flags. `--output-file -` and `--output-dir -` are
  rejected too: only `--output -` selects standard output.
- `moth podcast audio` reports `metadata.timings` with `resolve`, `connect`,
  `transfer`, and `commit` durations as Go duration strings, so a slow download
  can be attributed to feed resolution, connection, body transfer, or
  destination commit. Phases are measured sequentially in wall-clock time, and
  `commit` covers the destination permission change and close, so it stays
  `0s` when no file is committed. The enclosure body is requested once and
  read once, with at most one end-of-body read, so a copied buffer or a second
  read cannot hide in the transfer phase.
- `--no-input` disables interactive approval prompts. A non-TTY run never waits
  for input. `--no-input` never grants approval: only `--yes` does.
- `browser.mode` accepts `readonly`, `interactive`, and `approval`. `readonly`
  denies mutating actions, `interactive` allows local mutation without prompts,
  and `approval` prompts for configured hosts and critical actions. `--yes`
  cannot override a `readonly` denial; review `browser.mode` and
  `browser.approval_hosts` before retrying.
- Destructive commands support `--dry-run` to report decisions without changing
  state, and require the global `--yes` to approve the action. Without `--yes`,
  the command fails with an approval error before changing state.
- Commands that can trigger a browser approval prompt honor the same global
  `--yes`: `browser page open`, `browser capture screenshot`, `browser capture
  pdf`, `browser capture download`, `browser interact click`, and `browser
  interact type`. `--yes` records explicit consent in the command context, so
  scripted runs need no TTY. Only pass `--yes` from a script that is trusted to
  consent on the user's behalf. Without `--yes`, a non-TTY run fails closed with
  `approval_required` instead of waiting for input.
- Use `--pretty` for indented JSON and `--config PATH` for non-secret
  operational settings. `--verbose` writes debug traces to stderr: exactly one
  `command started` trace and one `command finished` trace per run, while
  stdout still carries exactly one JSON document. Each finished trace carries
  `command`, `exit_code`, and `duration`; a failed run adds the full cause chain
  in `cause`, the failing step in `step`, and `provider`, `url`, and `attempt`
  when the failure names them. `cause` joins the chain outermost first with
  ` <- `, bounded to eight causes. URLs are redacted: sensitive query values
  such as `token` are hidden before they reach the log, while the scheme, host,
  path, and fragment stay readable.

Exit codes:

`moth help` and `moth schema` publish the same list.

| Code | Meaning |
| --- | --- |
| 0 | Success. |
| 1 | Negative result: the command completed but reported no usable result. |
| 2 | Invalid arguments: unknown command, bad flag, bad input, or unsupported option. |
| 3 | Local failure: missing or unreadable local file, non-regular absolute local path, permission denied, browser state, daemon, extraction tool, or local resource unavailable. |
| 4 | Remote failure: provider, network, or remote operation failed. |
| 5 | Policy refusal, including approval required: destructive action not approved, browser policy denied, or egress destination blocked. |

### Warning codes

`moth schema` and `moth help --json` publish the same `warning_codes` array,
with one description per code in ascending code order. A warning reports a
stable technical fact and never changes the exit code by itself: read the
`warnings` array even when the exit code is 0. Match on the code, not the
description text: a description may gain detail without changing its code.

| Code | Meaning |
| --- | --- |
| `automatic_fallback` | Automatic captions were used because no published subtitle was written. |
| `captcha_possible` | The page body carries a reCAPTCHA, hCaptcha, or Turnstile widget marker. |
| `empty_page` | The page returned no visible text. |
| `empty_result` | The command returned no items and no other warning. |
| `fetch_failed` | At least one URL in a batch failed to fetch. |
| `file_too_large` | A downloaded or extracted file exceeded the configured size limit. |
| `language_unavailable` | At least one requested language has no matching subtitle, or the run produced no subtitle. |
| `login_required` | The visible text names a content gate such as members only, subscribers only, or login required. |
| `login_wall` | The page is a login page: a login URL with sign-in text, a known login host with sign-in text, or a password field. |
| `low_relevance` | No returned item carries every query term. |
| `missing_artifact` | An artifact manifest was published without a file entry. |
| `missing_required_tools` | One or more required external tools are missing; the command still exits 0. |
| `no_results` | The result list is empty. |
| `no_text` | No text could be extracted from the source. |
| `no_transcript_found` | No transcript matches the requested source. |
| `ocr_failed` | The OCR pass failed to extract text. |
| `ocr_used` | Text was recovered by an OCR pass. |
| `partial_content` | Only part of the requested content was retrieved. |
| `provider_rate_limited` | The provider refused or throttled the request. |
| `text_unsupported` | Text extraction targets a file type it does not support. |
| `timeout` | An operation exceeded its deadline. |
| `tool_missing` | An external tool is missing; the affected check or command stays usable. |
| `truncated` | Text or content reached the configured size budget and was cut. |

A bare `fetch --help` is not a command: it fails as an unknown command,
suggests `web fetch`, and exits with exit code 2. It never prints root help.

## Output

Data commands return JSON. The default normalized payload is a `content_pack`:

```json
{
  "type": "content_pack",
  "items": [
    {
      "kind": "page",
      "url": "https://example.com",
      "title": "Example Domain",
      "text": "Example Domain...",
      "links": [],
      "warnings": []
    }
  ],
  "warnings": []
}
```

Command-specific fields include `url`, `title`, `text`, `truncated`,
`transcript`, `links`, `metadata`, and `warnings`.

### Text accounting

Page items with extracted text and PDF items publish the same byte accounting
under `metadata`:

| Key | Meaning |
| --- | --- |
| `text_bytes` | kept text length, in bytes |
| `source_bytes` | full extracted text length before the cut, in bytes |
| `text_budget_bytes` | effective ceiling applied to the item, in bytes; 0 when uncapped |
| `text_truncated_at` | byte length of the kept prefix, which is the offset where the cut happened; truncated items only |

A cut also sets `truncated` to true and adds the `truncated` warning, so
`text_truncated_at` marks the truncation instead of a guessed default.

Page items always carry `links`, an array in document order. Each link has an
absolute `url` resolved against the final page URL and a whitespace-compacted
`text` label that is empty when the anchor renders no text. Duplicate URLs keep
their first occurrence. Fragment-only references and `javascript:`, `mailto:`,
`tel:`, and `data:` references are dropped. Link URLs are never appended to
`text`.

Brave search results and Podcast Index items carry plain `title` and `text`
values: HTML tags and character references are removed, whitespace collapses to
one space, and punctuation that follows markup stays attached to the previous
word.

Errors are JSON too:

```json
{
  "type": "error",
  "error": {
    "code": "invalid_arguments",
    "message": "unknown flag: --json",
    "hint": "run \"moth --help\" to review command usage",
    "docs": "moth help"
  },
  "warnings": []
}
```

`hint` and `docs` are omitted when the CLI has no guidance; `warnings` is
always present. Policy refusals, unavailable browser state, upstream throttling,
and unnamed command failures carry a hint: `policy_denied` points at
`browser.mode` and `--yes`, `browser_state_unavailable` points at
`moth browser session start`, `rate_limited` reports an HTTP 429
(too many requests) from yt-dlp, including its metadata fallback, and says to
retry later, and `command_failed` points at `--verbose`.

Use `--pretty` for indented JSON and `--output PATH` to write the success JSON
command document to a file instead of stdout; `--output -` writes to stdout
explicitly. Artifact commands declare `--output-file PATH` or
`--output-dir DIR` to write the artifacts and print a `content_pack` manifest
on stdout. `--output` writes the manifest to a file instead. Other commands
reject `--output-file` and `--output-dir` with `invalid_arguments`.

The `Output` section of `moth help <command>` lists the declared artifact kinds
as one sorted `artifacts:` line naming every kind, the `output_modes` values the
command honors (`json`, `artifact_file`, `artifact_dir`), and then states whether `--output`,
`--output-file`, and `--output-dir` are accepted or rejected, so a refusal is
visible before a run. A rejected artifact flag carries a `hint` naming the
output flags the command accepts. `moth schema <command-path>` publishes the
same destinations as the `artifacts` and `output_modes` arrays.

| Flag | Destination | `output_modes` value |
| --- | --- | --- |
| `--output PATH` | JSON document file, standard output by default | `json` |
| `--output-file PATH` | one file artifact | `artifact_file` |
| `--output-dir DIR` | directory artifacts | `artifact_dir` |

## Commands

Final command tree:

```text
moth
  audio transcribe <file>
  browser
    capture download <selector> --output-file <path>
    capture pdf [url] --output-file <path>
    capture screenshot [url] --output-file <path>
    inspect accessibility
    inspect challenge
    inspect metadata [url]
    interact click <selector>
    interact type <selector> <text>
    interact wait <selector>
    maintenance prune
    maintenance reap --all
    page close <page-id>
    page list
    page open <url>
    page select <page-id>
    session connect <host:port>
    session start
    session status
    session stop
  daemon
    status
    stop
  help [command]
  images search <query>
  pdf extract-text <file>
  podcast
    audio <feed-url> <episode-guid> --output-file <path>
    episodes --feed-id <feed-id>
    search <query>
    transcribe <feed-url> <episode-guid>
    transcript <feed-id> <episode-guid>
  schema [command-path]
  tools check
  version
  videos search <query>
  web
    fetch <url>...
    search <query>
  youtube
    audio <url> [--output-dir <dir>]
    metadata <video-id-or-url>
    search <query>
    subtitles <url> [--output-dir <dir>]
```

| Command group | Purpose |
| --- | --- |
| `moth web search <query>` | Search web pages. `--strict` is opt-in and off by default: it keeps only items whose combined title and text carry every query term, in provider order. When filtering removes every item, the pack reports `no_results` after the filter. Without `--strict`, every provider item is kept, and the pack adds `low_relevance` when no item carries every query term. |
| `moth web fetch <url>...` | Retrieve 1 to 20 URLs sequentially into one `content_pack`. Page text is extracted by default; `--text=false` skips it. Text stops at 64 KiB on a whole word by default with `truncated`; `--max-text-bytes N` replaces that ceiling. A failing URL keeps the other items, adds `fetch_failed`, and exits 0. `--render` uses the browser, reports `metadata.status` and `metadata.timings` for the single navigation, separates `spawn` from the render phases, and fails with `egress_blocked` when the rendered page is the egress refusal, `--extractor` selects auto, trafilatura, or visible, `--cache-dir` reuses stored HTTP responses and reports `metadata.cache` as `hit` or `miss` on plain HTTP items, `--no-cache` disables caching, and `--raw --output-file <path>` writes the exact response body of one URL, `--raw --output-dir <dir>` writes it under a name derived from the URL, or `--raw --output -` streams it to stdout, while rejecting `--text` and `--render`. |
| `moth images search <query>` | Search images. Accepts `--strict` to filter items on query terms like `web search`; without it, adds `low_relevance` when no item carries every query term. |
| `moth videos search <query>` | Search videos. Accepts `--strict` to filter items on query terms like `web search`; without it, adds `low_relevance` when no item carries every query term. |
| `moth audio transcribe <file>` | Transcribe one local audio file through AssemblyAI or OpenAI. |
| `moth pdf extract-text <file>` | Extract text from a local PDF with optional `--ocr` fallback. Download remote PDFs first. |
| `moth youtube search <query>` | Search YouTube videos. `--cursor` paginates results. `--lang` takes an ISO 639-1 code and an unknown code fails with `invalid_arguments` before any provider call. |
| `moth youtube metadata <video-id-or-url>` | Get YouTube video metadata for one video. Accepts an 11-character video ID from `A-Z`, `a-z`, `0-9`, `_`, and `-`, or one single-video URL such as `https://youtu.be/<id>`, `https://www.youtube.com/watch?v=<id>`, `https://www.youtube.com/shorts/<id>`, or `https://www.youtube.com/embed/<id>`. Playlist and channel URLs are rejected, and any other input fails with `invalid_arguments` before the API call. Items publish `metadata.duration_seconds` in seconds, `metadata.channel`, `metadata.upload_date` as the UTC date of `snippet.publishedAt`, and `metadata.view_count` as an integer; a missing field is omitted, never null, and a live broadcast (`P0D`) omits `duration_seconds` because its playback length is unknown. When the API omits duration, channel, or upload date, yt-dlp runs as a named fallback and fills only the missing keys, never overwriting API values; an API failure is reported explicitly and never triggers the fallback. See `docs/youtube-metadata.md` for the API contract. |
| `moth youtube subtitles <url>` | Download YouTube subtitles from one video URL. A bare video ID is rejected. `--language` takes an ISO 639-1 code, optionally with a region suffix such as `pt-BR`, and an unknown code fails with `invalid_arguments` before yt-dlp runs. An upstream HTTP 429 fails with `rate_limited`, exit code 4, a retry later hint, and the requested language in the message; a throttled run is not retried with automatic captions. Files are matched on disk by video ID, requested `--language` values when set, and `--format` extensions, including automatic subtitles that repeat the language as `<id>.<language>.<language>.<ext>`; without `--language`, every matching subtitle file is kept, and `metadata.paths` lists the files kept. Language matching compares the lowercased base tag, so `en-US` accepts an `en` file. `--max-bytes` removes oversized files and fails with `file_too_large`, and so does a `--max-filesize` refusal from yt-dlp. Without `--output-dir`, files go to `moth/artifacts` below the user cache directory. `--automatic` includes automatic captions in the first run and disables the retry. Without `--automatic`, a run that writes no published subtitle retries once with automatic captions and reports `automatic_fallback`; a run that still writes no subtitle fails with `language_unavailable`, exit code 1, and no artifact manifest. |
| `moth youtube audio <url>` | Extract YouTube audio from one video URL. A bare video ID is rejected. `--max-bytes` removes an oversized file and fails with `file_too_large`, and so does a `--max-filesize` refusal from yt-dlp, including a silent one that prints no path. Without `--output-dir`, the file goes to `moth/artifacts` below the user cache directory. |
| `moth podcast search <query>` | Search Podcast Index. |
| `moth podcast episodes --feed-id <feed-id>` | List Podcast Index episodes, with `metadata.transcripts` when published. |
| `moth podcast audio <feed-url> <episode-guid> --output-file <path>` | Download one podcast episode enclosure. |
| `moth podcast transcribe <feed-url> <episode-guid>` | Download and transcribe one podcast episode. |
| `moth podcast transcript <feed-id> <episode-guid>` | Read one published episode transcript. |
| `moth browser session start`, `moth browser session stop`, `moth browser session status`, `moth browser session connect` | Manage the persistent browser session. |
| `moth browser page open` | Open a URL in the persistent session. Reuses and activates an existing page whose URL matches after normalization, instead of opening a new page. Normalization trims surrounding whitespace, lowercases the scheme and host, drops default ports and fragments, and ignores one trailing slash; path case and query order still distinguish pages. A page that is the egress refusal fails with `egress_blocked` and is never registered. A session holds at most 8 navigable pages; opening one more fails with `page_limit_reached` and leaves the existing pages intact. |
| `moth browser page list`, `moth browser page select`, `moth browser page close` | List, select, or close pages in the persistent session. Only navigable `http` and `https` pages are listed; Chromium internal targets such as `chrome://` pages, DevTools, extensions, and `about:blank` are hidden, and selecting or closing one fails with `page_not_found`. |
| `moth browser interact click`, `moth browser interact type`, `moth browser interact wait` | Interact with the selected page. |
| `moth browser capture screenshot`, `moth browser capture pdf`, `moth browser capture download` | Write browser artifacts through `--output-file`. Screenshot and PDF accept one optional URL: without it they capture the selected persistent page without reloading it, and a missing page fails with `page_not_found`. `--profile`, `--session`, and `--page` are accepted only without a URL. `browser capture screenshot` accepts `--scale` from 0.1 through 1, default 1, to shrink the PNG; a scale below 1 captures the full page content. `--full-page` captures the whole page. |
| `moth browser inspect accessibility`, `moth browser inspect challenge`, `moth browser inspect metadata` | Inspect page structure, challenge state, and response metadata. `inspect challenge` carries the page warnings and adds `captcha_possible` when the visible text names a CAPTCHA or a human check, without solving it. `inspect metadata` accepts one optional URL: without it it probes the selected persistent page URL. |
| `moth browser maintenance prune`, `moth browser maintenance reap --all` | `prune` removes orphan state, lifecycle files, proxies, and networks, and expires inactive pages; it never kills a browser process. `reap --all` performs the same non-killing work plus verified stale owned process kills. `reap` without `--all` is rejected with `invalid_arguments` and points at `prune`. Both report their own decisions under a distinct `mode`: `prune` drops process decisions, `reap` keeps them. |
| `moth tools check` | Report external tool availability. `--tool NAME` narrows the report to named tools. |
| `moth schema [command-path]` | Print the machine-readable command schema, or one command ID or group path at any depth. |
| `moth help [command]` | Print catalog help for a command path; `--json` prints the `cli_schema` document. |
| `moth version`, `moth --version` | Print the Moth version. |

Flags with a closed value set (`--safe`, `--freshness`, `--lang`, `--country`,
`--response-format`, `--timestamp-granularity`) accept values
case-insensitively. Moth passes the canonical lowercase value to the provider
and rejects an unknown value with exit code 2 before any provider call;
`--country` keeps the caller's spelling. Rejection messages list the accepted
values. `--safe` takes `off`, `moderate`, or `strict` for `web`, `images`, and
`videos`, and `none`, `moderate`, or `strict` for `youtube`. `--freshness`
applies to `web search` only and maps to the Brave `freshness` parameter: `pd`
(past day), `pw` (past week), `pm` (past month), `py` (past year).

Run help for details:

```sh
moth --help
moth help web fetch
moth help browser page open
```

## Transcription

`moth audio transcribe` and `moth podcast transcribe` share one provider
contract. AssemblyAI is the default provider. Select a provider explicitly when
needed:

```sh
ASSEMBLYAI_API_KEY=... moth audio transcribe talk.mp3 --provider assemblyai
OPENAI_API_KEY=... moth audio transcribe talk.mp3 --provider openai
moth podcast transcribe FEED_URL EPISODE_GUID --provider assemblyai --diarization
```

An unknown `--provider` fails with invalid arguments before any download or
audio work and lists the accepted providers: `assemblyai` and `openai`.

There is no fallback between providers. Without ASSEMBLYAI_API_KEY, the
AssemblyAI provider returns an explicit error before reaching the API. The
error names ASSEMBLYAI_API_KEY and states that no provider fallback is
attempted; it never includes the key value. Without OPENAI_API_KEY,
`--provider openai` fails the same way and names the missing variable.

Provider and feature flags:

| Flag | Meaning |
| --- | --- |
| `--provider assemblyai` | Use AssemblyAI. This is the default. |
| `--provider openai` | Use OpenAI transcription. |
| `--language CODE` | Language hint passed to the provider. |
| `--model NAME` | Override the provider default model. The value is open, but an explicit empty value is rejected. |
| `--diarization` | Label transcript segments with speaker identifiers. |
| `--speaker-name NAME` | Known speaker name. Repeat for several names. |
| `--capabilities` | Print the provider feature matrix. No credentials or audio needed. |
| `--response-format FORMAT` | OpenAI only. One of `json`, `text`, `srt`, `verbose_json`, `vtt`. `json` and `text` accept any model; `srt`, `verbose_json`, and `vtt` require an explicit `--model whisper-1`. |
| `--timestamp-granularity VALUE` | OpenAI only. One of `word`, `segment`. Requires `--model whisper-1 --response-format verbose_json`. |

AssemblyAI supports diarization and speaker identification. OpenAI supports
neither: `--diarization` or `--speaker-name` with `--provider openai` returns an
unsupported-features error before any provider call. OpenAI-only options with
`--provider assemblyai` return an invalid-arguments error before audio work.
An OpenAI combination the provider cannot serve also fails before audio work
with an invalid-arguments error naming the conflicting values: for example
`--response-format srt --model gpt-4o-transcribe`,
`--response-format srt` without `--model whisper-1`, or
`--timestamp-granularity word` without `--model whisper-1` and
`--response-format verbose_json`.

Before any provider upload, Moth probes the source with `ffprobe` and downmixes
multichannel audio to mono with `ffmpeg -ac 1`. The source file stays untouched.
Generated mono audio is written owner-only (`0600`) and removed after
transcription, including on failure. Podcast transcription also downloads the
episode into an owner-only temporary file (`0600`) and removes it afterwards.

Transcription JSON keeps one `audio` item. `metadata.segments` lists timed
segments in normalized units: integer `start_ms` and `end_ms` millisecond
bounds, truncated toward zero, plus `text` and an optional `speaker`. Provider
metadata sits at the same level as `segments`, never nested in a `metadata`
object, and provider keys never override `segments`. Every provider publishes
`provider`, `model`, and `chunks`. `language` is optional and `duration_seconds`
is optional too: each key is omitted when the provider reports no value, so a
consumer never reads a fake zero. `duration_seconds` is measured in seconds.
AssemblyAI maps its `language_code` to
`language`, its `audio_duration_seconds` to `duration_seconds`, and reports
`chunks` 1; OpenAI maps the response `duration` and detected `language`,
falling back to the last segment end when `duration` is absent or zero and to
the request language hint when the response carries none; chunked OpenAI
uploads report the covered audio duration and the chunk count.

Podcast transcripts:

```sh
moth podcast episodes --feed-id FEED_ID --pretty
moth podcast transcript FEED_ID EPISODE_GUID --format srt --language fr
```

`moth podcast episodes` exposes published transcripts under
`metadata.transcripts` with URL, type, and language. `moth podcast transcript`
downloads one transcript and converts it to plain text. `--type` filters by MIME
type, and `--format vtt|srt|text|json` selects the matching MIME type; output
text does not keep subtitle timestamps. When no transcript matches, the result
carries the `no_transcript_found` warning.

Podcast Index transcripts, including SRT subtitles, may be generated
automatically by the publisher or an ASR service. They are not necessarily
human-reviewed references.

## Credentials

Credentials are read from environment variables only. Do not put secrets in the
config file.

| Environment variable | Used by |
| --- | --- |
| `BRAVE_API_KEY` | `moth web search`, `moth images search`, `moth videos search` |
| `YOUTUBE_API_KEY` | `moth youtube search`, `moth youtube metadata` |
| `PODCASTINDEX_API_KEY` | `moth podcast search`, `moth podcast episodes` |
| `PODCASTINDEX_API_SECRET` | `moth podcast search`, `moth podcast episodes` |
| `ASSEMBLYAI_API_KEY` | `moth audio transcribe`, `moth podcast transcribe` with the default provider |
| `OPENAI_API_KEY` | `moth audio transcribe`, `moth podcast transcribe` with `--provider openai` |

## Extraction and browser settings

These settings are paths or modes. They are not credentials.

| Environment variable | Used by | Meaning |
| --- | --- | --- |
| `MOTH_TRAFILATURA_PYTHON` | `moth web fetch --text` | Explicit Python interpreter path for Trafilatura. Takes precedence over the Moth venv and `PATH`. |
| `ROD_BROWSER_BIN` | host-mode browser commands | Explicit host browser executable path. Container mode does not use it. |

`MOTH_TRAFILATURA_PYTHON` and `ROD_BROWSER_BIN` stay optional. Secrets remain
limited to the credentials table above.

## Config

Moth loads a config file only when `--config PATH` is passed. The config file is
JSON and contains non-secret operational settings only. It accepts `browser`,
`limits`, and `audit` objects, and an unknown field fails. Run `moth help config`
for the full key list and the accepted `browser.mode` values.

Example:

```json
{
  "browser": {
    "isolation": "container",
    "image": "localhost/moth/browser:latest",
    "bin": "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"
  },
  "limits": {
    "timeout": "30s",
    "limit": 10,
    "max_bytes": 26214400,
    "max_text_bytes": 200000,
    "retries": 2,
    "retry_base": "500ms",
    "retry_max": "5s"
  }
}
```

Precedence:

1. flags
2. explicit config file
3. environment and defaults

`limits.limit` accepts values from 1 to 20 inclusive. Values outside the range
fail before any provider call.

`limits.timeout` must be non-negative, and zero disables the command deadline. `limits.max_bytes`, `limits.retry_base`, and `limits.retry_max` must
be greater than 0, `limits.retries` must be at least 0, and
`limits.retry_base` must not exceed `limits.retry_max`. Negative values fail
when the config file loads; the stricter bounds fail after flags and config
merge, so a flag override rescues an invalid config value.

`limits.max_text_bytes` is the config-file ceiling for extracted page and
PDF text: it must be greater than 0 and defaults to 65536 bytes (64 KiB).
For `moth web fetch`, an explicit `--max-text-bytes` wins over the config
value. `moth pdf extract-text` uses the config value or the default.

Secrets always come from environment variables.

## External tools

Some commands need local executables. Run `moth tools check` to inspect what is
available.

`moth tools check --tools-dir DIR` restricts discovery to one directory of
user-local binaries. A missing path, or a path that is not a directory, fails
with `invalid_arguments` before any tool is probed.

`moth tools check --tool NAME` probes only the named tool and may be repeated
for several tools. Accepted names are `yt-dlp`, `ffmpeg`, `ffprobe`,
`pdftotext`, `ocrmypdf`, `tesseract`, `trafilatura`, and `chromium`. An unknown
name fails with `invalid_arguments` before any tool is probed, and the message
lists the accepted names.

Probes run concurrently with bounded parallelism, and tools that resolve to the
same executable share one version lookup. The report keeps a fixed tool order,
so results stay stable across runs.

| Tool | Used by |
| --- | --- |
| Python 3 + Trafilatura | `moth web fetch --text` through Trafilatura |
| Chrome/Chromium | browser commands, browser-backed fetch |
| `yt-dlp` | YouTube metadata, subtitles, audio extraction |
| `ffmpeg` | media conversion, including mono downmix for transcription |
| `ffprobe` | media metadata probing |
| `pdftotext` | PDF text extraction |
| `ocrmypdf` | PDF OCR fallback |
| `tesseract` | OCR engine used by `ocrmypdf` |

Run `moth tools check --pretty` to inspect Python resolution, the Trafilatura
version, and the module status. Each `tools` entry uses `ok`, `missing`, or
`warning` status and adds actionable warnings such as `tool_missing`. A
warning keeps a tool usable, while a missing tool carries install hints. The
report-level `ok` is false when `missing_required` is non-empty.

When a probed tool is missing, `moth tools check` still writes the report to
stdout and exits with exit code 0, so a completed check is never a command
failure. The report carries `ok: false`, `missing_required` lists the missing
probed tools in report order, and a `missing_required_tools` warning keeps that
exit code 0 outcome verifiable from one document. Only a check that cannot
complete returns a JSON error document on stderr and exit code 1, with stdout
empty.

Add `--verbose` for debug traces on stderr: `moth --verbose tools check --pretty`.

An external tool failure keeps the executable basename and the basename of any
path argument, and hides executable directories, non-path arguments, and full
paths, so the diagnostic names the failing tool without exposing argv or
filesystem layout.

## Local daemon

Moth runs one local daemon per runtime directory. Browser commands start it on
demand, and `moth daemon status` reports `missing`, `stale`, or `running`.
It also publishes `browser` readiness with `isolation`, `ready`, `reason`, and
`hint`, so `running` never hides an unavailable browser: container isolation
without a container runtime stays `running` with `browser.ready` false,
`browser.reason` set to `browser_isolation_unavailable`, and the
`browser.isolation=host` hint.
`moth daemon stop` asks the daemon to stop and waits for its runtime file to
disappear, which happens only after browser resources are closed. A missing
runtime file, or one left by a dead daemon, is treated as stopped.

Each stop attempt waits up to fifteen seconds for the runtime file to
disappear, so a slow browser close reports `stopped` instead of a false
`daemon_unavailable`. The command is idempotent: a retry, or a second stop
issued while the first one still closes the browser, waits for the same
shutdown and returns `stopped` once the runtime file is gone. A canceled
command returns immediately and leaves the daemon to finish closing.
`daemon_unavailable` is reserved for real failures, such as an unreachable
daemon or a stop that exceeds its budget.

## Browser isolation

Container isolation is the default for browser commands. Build the browser and
egress proxy images first:

```sh
podman build -f docker/browser.Containerfile -t localhost/moth/browser:latest .
podman build -f docker/egress.Containerfile -t localhost/moth/egress:latest .
# Or with Docker:
docker build -f docker/browser.Containerfile -t localhost/moth/browser:latest .
docker build -f docker/egress.Containerfile -t localhost/moth/egress:latest .
```

On Linux, use rootless Podman with cgroups v2. On macOS and Windows, Docker
Desktop is the supported runtime. Browser containers have no host browser
fallback. The backend follows `browser.backend`: `auto` selects Podman on Linux
and Docker on macOS and Windows, while `podman` or `docker` pins one.

Host mode is explicit. Configure it in the JSON config file:

```json
{
  "browser": {
    "isolation": "host",
    "bin": "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"
  }
}
```

When no container runtime is available, `moth daemon run` still starts so
non-browser commands keep working. Every browser command then fails with
`browser_isolation_unavailable` and the hint to set `browser.isolation=host`.
Runtime selection happens on the first browser command, not at startup, and
Moth never switches to host isolation on its own.

Host mode requires `browser.bin` or `ROD_BROWSER_BIN`. The internal
`moth daemon run` command also accepts `--browser-bin`. Moth does not search
common install paths for a host browser.

The embedded seccomp profile is written owner-only into each browser profile
state directory. Set `browser.seccomp_profile` to override it.

`ROD_NO_SANDBOX=1` disables the Chromium sandbox in host mode. Use it only in
trusted CI or container environments where Chrome cannot start with its sandbox
enabled.

## Browser state

Persistent browser session commands use state scopes selected by
`--scope auto|local|global`:

- `local` stores state under `.moth/browser` in the current directory.
- `global` stores state under `~/.moth/browser`.
- `auto` resolves at call time. `moth browser session status` prefers a running
  local browser, then a running global browser, and otherwise reports local
  state. `moth browser session start`, `stop`, and `connect` use local state
  when a local state file exists, otherwise global.

`--scope` selects state for `browser session` commands only. `browser page`
and `browser maintenance` publish it in help and schema marked `not accepted`
and fail an explicit `--scope` with an invalid arguments error, because page
commands follow the session of their profile and maintenance sweeps every
scope. `browser interact`, `browser capture`, and `browser inspect` do not
accept the flag at all. No command promises a state scope it cannot honor.

State includes the debugger endpoint, process metadata, and active page
identifiers. Profiles isolate concurrent browser instances within a scope; an
omitted `--profile` uses the default profile. A status reports the resolved
scope and the requested profile, while `data_dir` points at the state that was
found. Treat browser state as local operational data. Do not share it across
machines or users.

Commands that omit `--page` target the active page recorded in state, so a page
opened by one command is inspected by the next:

```sh
moth browser session start --scope local
moth browser page open https://example.com
moth browser inspect accessibility --max-depth 3
```

`moth browser inspect accessibility`, `moth browser inspect challenge`, and
`moth browser page close` check the recorded id against the live session first.
A vanished id is repaired to the most recently used live page and saved before
the command runs. A named `--page` id that no longer exists fails with
`page_not_found`, names the stale id and the fallback or active page, and exits
1 instead of surfacing a raw context cancellation. A fresh session records no
active page and adopts the most recently used live page on the first command.

A page lookup that hits a canceled internal page context or a closed transport
rebuilds its page handles and retries once under the calling command's context.
A failure that persists is reported as `browser_state_unavailable` with the
underlying cause in `error.message`; a canceled command context is returned as
such and is never retried or relabeled.

A session holds at most 8 navigable pages. `moth browser page open` reuses an
equivalent page even at the cap, and fails with `page_limit_reached` when a new
page would exceed it, without closing an existing page. Only navigable `http`
and `https` pages count and are listed: Chromium internal targets such as
`chrome://` pages, DevTools, extensions, `about:blank`, and `file` or `data`
documents stay hidden, and selecting or closing one fails with
`page_not_found`. A user document that never leaves `about:blank` is hidden as
well. `browser_page` and `browser_pages` JSON carry the HTTP `status` observed
for the current navigation, read from the browser performance navigation entry
and omitted when no navigation response was recorded.

`moth browser maintenance prune` removes orphan state, lifecycle files,
proxies, and networks, and expires inactive pages without killing a browser
process. Its report keeps state, lifecycle, proxy, network, and page decisions
only, and carries `mode: prune`. `moth browser maintenance reap` requires
`--all`: without `--all` it is rejected with `invalid_arguments` and points at
`prune`, because `prune` is the non-killing form. `moth browser maintenance
reap --all` performs the same non-killing work and also kills verified stale
owned browser processes; process decisions and kills appear in the reap
report, which carries `mode: reap`. Both accept `--dry-run` and `--strict`,
and both honor the global `--yes`.

## Benchmark

The local benchmark compares Trafilatura with Readability on 20 public-domain
Aesop fables from Project Gutenberg eBook #11339. Snapshots, references, and
the manifest live under `testdata/benchmark/trafilatura`.

```sh
/tmp/moth-trafilatura-venv/bin/python scripts/benchmark_trafilatura.py \
  --manifest testdata/benchmark/trafilatura/manifest.json \
  --runs 3
```

Add `--json PATH` for stable machine-readable output. The benchmark reads only
local files and performs no network requests. It is a local maintenance tool;
no CI job is required.

Limits: short fables, synthetic HTML chrome, references closely aligned with
the fable bodies, saturated token F1, and no long real-world pages. Treat the
scores as a smoke check, not a general web extraction ranking.

### Transcription

The transcription benchmark compares AssemblyAI with OpenAI on three French
podcast episodes from one show. References are publisher SRT subtitles, and the
manifest lives under `testdata/benchmark/transcription`:

```sh
go build -o /tmp/moth-transcription ./cmd/moth
python3 scripts/benchmark_transcription.py \
  --manifest testdata/benchmark/transcription/manifest.json \
  --binary /tmp/moth-transcription
```

The script downloads the references before any provider call, computes word
error rate (WER) on normalized words, and measures end-to-end latency. It needs
network access and both provider keys. It never reads, writes, or prints
credentials, and no CI job calls these paid APIs.

| Provider | WER mean | WER p50 | WER p95 | Latency p50 | Latency p95 |
| --- | --- | --- | --- | --- | --- |
| AssemblyAI with diarization | 0.0573 | 0.0585 | 0.0800 | 14.2 s | 17.2 s |
| OpenAI | 0.0983 | 0.0984 | 0.1481 | 12.4 s | 12.5 s |

Limits: only three episodes from one show, feed, and studio; reference SRT
subtitles may be generated automatically and are not human-certified ground
truth; three samples per provider, so p95 is the observed maximum; latency is
end-to-end and not decomposed; a single machine and run; OpenAI ran without
diarization, so the WER comparison does not cover speaker labels; WER depends on
normalization choices. Detailed notes live in the private local report
`docs/_phase4-transcription.md`.

## Development

Use the Makefile for local checks:

```sh
make help
make quick
make check
make ci
```

Common targets:

```sh
make fmt              # format Go files and imports
make fix              # apply Go modernizer fixes
make fix-check        # check for pending Go modernizer fixes
make lint             # run golangci-lint
make test             # run tests
make test-race        # run race tests
make test-browser     # run browser-tag integration tests
make cover            # write coverage.out and print coverage summary
make cover-browser    # write browser-tag coverage profile
make govulncheck      # check reachable Go vulnerabilities
make goreleaser-check # validate GoReleaser config
make snapshot         # build local snapshot release artifacts
make clean            # remove generated local artifacts
```

Before pushing changes:

```sh
make check
```

CI keeps the standard test, race, coverage, and browser-tag jobs. The standard
and browser suites need no content-provider key and make no paid API call. The
browser job runs with `ROD_NO_SANDBOX=1` on GitHub Actions because the hosted
Linux runner cannot use Chrome's sandbox in this setup.

## Security notes

Moth retrieves untrusted URLs, starts browsers, executes explicit local tools,
and writes files requested by CLI arguments. Use it locally or in trusted job
runners. Validate inputs before exposing Moth through another service.

Approval tokens are short-lived HMAC grants signed with the local daemon bearer
token. They are bound to the daemon method, exact params, and expiration. This
protects an agent that can only call the Moth CLI and has no shell or TTY. It
does not protect against an arbitrary shell: such a process can read the daemon
token, sign its own grants, or bypass Moth entirely. Tokens are replayable
within their short lifetime.

`--yes` is a global flag that records explicit consent for one invocation.
Every command accepts it, but it gates only destructive commands and
approval-capable browser commands. On those commands it bypasses the TTY prompt
by design, so a script that passes `--yes` must be trusted to consent on the
user's behalf. The consent marker lives in the process context; it is not an
authentication token, and any in-process caller can set it. `--no-input` never
grants approval: it only disables prompts, so without `--yes` approval stays
fail-closed and a non-TTY run fails with `approval_required`.

Security boundaries:

- credentials are environment-only;
- config files are non-secret;
- downloads and captures are bounded by limits;
- external tools are executed without shell interpolation;
- provider API responses and website content remain untrusted input.

Report vulnerabilities privately. See [SECURITY.md](SECURITY.md).

## Third-party notices

The browser seccomp profile is based on the Playwright Docker seccomp profile
(Apache License 2.0). Attribution and the source revision are in
`docker/THIRD_PARTY_NOTICES.md`.

## License

Moth software source code is licensed under the Apache License, Version 2.0. See
[LICENSE](LICENSE).

Third-party services, APIs, websites, media, trademarks, and downloaded content
remain subject to their original terms and rights. See [NOTICE](NOTICE).
