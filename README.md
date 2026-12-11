# Moth

[![CI](https://github.com/alnah/moth/actions/workflows/ci.yml/badge.svg)](https://github.com/alnah/moth/actions/workflows/ci.yml)
[![Release](https://img.shields.io/github/v/release/alnah/moth)](https://github.com/alnah/moth/releases)
[![Codecov](https://codecov.io/gh/alnah/moth/graph/badge.svg)](https://codecov.io/gh/alnah/moth)
[![Go Reference](https://pkg.go.dev/badge/github.com/alnah/moth.svg)](https://pkg.go.dev/github.com/alnah/moth)

> Moth is a command-line interface (CLI) that discovers, fetches,
> extracts, transcribes, and normalizes web and media content as JSON
> for educational purpose.

Moth runs provider API calls, browser capture, and local acquisition tools from
one JSON-first CLI. Coding agents can use its JSON output. Moth has no cache and no database
to respect content creators and providers. Teachers, schools, publishers, or learners
should pair it with [Ogmi](https://github.com/alnah/ogmi) to design educational materials
based on authentic documents.

## Status

Moth is v0 software. Commands and JSON structures may change before a stable
release.

Moth is not affiliated with Brave, YouTube, Google, Podcast Index, AssemblyAI,
OpenAI, Chrome, Chromium, yt-dlp, FFmpeg, Poppler, OCRmyPDF, Tesseract, or any
content provider. Provider APIs, websites, and downloaded content keep their
own terms and rights.

## What it does

- Returns JSON by default.
- Searches web, image, and video results through Brave Search.
- Fetches one URL and extracts text with Trafilatura, with optional browser
  rendering and a local visible-text fallback.
- Searches YouTube, fetches YouTube metadata, downloads subtitles, and extracts
  audio through `yt-dlp`.
- Searches podcasts through Podcast Index, lists episodes with published
  transcripts, downloads episode audio, and reads episode transcripts.
- Extracts PDF text with optional OCR fallback.
- Transcribes local audio files and podcast episodes through AssemblyAI (the
  default provider) or OpenAI, with optional diarization and speaker names.
- Starts and controls a persistent Chrome/Chromium browser.
- Captures browser screenshots, PDFs, downloads, response metadata,
  accessibility trees, and manual challenge state.
- Reports external tool availability with `moth tools doctor`.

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

Print the installed version:

```sh
moth version
```

Inspect required and optional external tools:

```sh
moth tools doctor --pretty
```

Fetch and extract one URL:

```sh
moth fetch https://example.com --text --pretty
```

Select the extractor explicitly:

```sh
moth fetch https://example.com --text --extractor auto --pretty
moth fetch https://example.com --text --extractor trafilatura --pretty
moth fetch https://example.com --text --extractor visible --pretty
```

Modes:

- `auto` tries Trafilatura, then silently falls back to visible HTML text when
  Python, Trafilatura, or extraction output is unavailable.
- `trafilatura` uses Trafilatura only and returns the extraction error instead
  of falling back.
- `visible` uses local visible HTML text only and never starts Python.

Search the web:

```sh
BRAVE_API_KEY=... moth search web "open data portals" --limit 5 --pretty
```

Fetch YouTube metadata:

```sh
YOUTUBE_API_KEY=... moth youtube metadata VIDEO_ID --pretty
```

Transcribe a local file and inspect provider capabilities:

```sh
ASSEMBLYAI_API_KEY=... moth transcribe talk.mp3 --provider assemblyai --diarization
OPENAI_API_KEY=... moth transcribe talk.mp3 --provider openai
moth transcribe --capabilities --provider openai --pretty
```

Start a persistent browser and open a page:

```sh
moth browser start --local
moth browser open https://example.com --local --pretty
moth browser pages --local --pretty
moth browser stop --local
moth browser prune --pretty
moth browser reap --all --pretty
```

## Transcription

`moth transcribe` and `moth podcast transcribe` share one provider contract.
AssemblyAI is the default provider. Select a provider explicitly when needed:

```sh
ASSEMBLYAI_API_KEY=... moth transcribe talk.mp3 --provider assemblyai
OPENAI_API_KEY=... moth transcribe talk.mp3 --provider openai
moth podcast transcribe FEED_URL EPISODE_GUID --provider assemblyai --diarization
```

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
| `--model NAME` | Override the provider default model. |
| `--diarization` | Label transcript segments with speaker identifiers. |
| `--speaker-name NAME` | Known speaker name. Repeat for several names. |
| `--capabilities` | Print the provider feature matrix. No credentials or audio needed. |
| `--response-format FORMAT` | OpenAI only. Example: `verbose_json`. |
| `--timestamp-granularity VALUE` | OpenAI only. Requires `--model whisper-1 --response-format verbose_json`. |

AssemblyAI supports diarization and speaker identification. OpenAI supports
neither: `--diarization` or `--speaker-name` with `--provider openai` returns an
unsupported-features error before any provider call. OpenAI-only options with
`--provider assemblyai` return an invalid-arguments error before audio work.

Before any provider upload, Moth probes the source with `ffprobe` and downmixes
multichannel audio to mono with `ffmpeg -ac 1`. The source file stays untouched.
Generated mono audio is written owner-only (`0600`) and removed after
transcription, including on failure. Podcast transcription also downloads the
episode into an owner-only temporary file (`0600`) and removes it afterwards.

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
      "warnings": []
    }
  ],
  "warnings": []
}
```

Command-specific fields include `url`, `title`, `text`, `transcript`,
`metadata`, and `warnings`.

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

Use `--pretty` for indented JSON and `--output PATH` to write the JSON command
document to a file instead of stdout. Artifact commands use the global
`--output-file PATH` or `--output-dir DIR`; they write the artifact without
printing JSON to stdout. `--output` still writes their JSON document when set.
Other commands reject `--output-file` and `--output-dir` with
`invalid_arguments`.

## Credentials

Credentials are read from environment variables only. Do not put secrets in the
config file.

| Environment variable | Used by |
| --- | --- |
| `BRAVE_API_KEY` | `moth search ...` |
| `YOUTUBE_API_KEY` | `moth youtube search`, `moth youtube metadata` |
| `PODCASTINDEX_API_KEY` | `moth podcast search`, `moth podcast episodes` |
| `PODCASTINDEX_API_SECRET` | `moth podcast search`, `moth podcast episodes` |
| `ASSEMBLYAI_API_KEY` | `moth transcribe`, `moth podcast transcribe` with the default provider |
| `OPENAI_API_KEY` | `moth transcribe`, `moth podcast transcribe` with `--provider openai` |

## Extraction and browser settings

These settings are paths or modes. They are not credentials.

| Environment variable | Used by | Meaning |
| --- | --- | --- |
| `MOTH_TRAFILATURA_PYTHON` | `moth fetch --text` | Explicit Python interpreter path for Trafilatura. Takes precedence over the Moth venv and `PATH`. |
| `ROD_BROWSER_BIN` | host-mode browser commands | Explicit host browser executable path. Container mode does not use it. |

`MOTH_TRAFILATURA_PYTHON` and `ROD_BROWSER_BIN` stay optional. Secrets remain
limited to the credentials table above.

## Config

Moth loads a config file only when `--config PATH` is passed. The config file is
JSON and contains non-secret operational settings only.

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

Secrets always come from environment variables.

## External tools

Some commands need local executables. Run `moth tools doctor` to inspect what is
available.

| Tool | Used by |
| --- | --- |
| Python 3 + Trafilatura | `moth fetch --text` through Trafilatura |
| Chrome/Chromium | browser commands, browser-backed fetch |
| `yt-dlp` | YouTube metadata, subtitles, audio extraction |
| `ffmpeg` | media conversion, including mono downmix for transcription |
| `ffprobe` | media metadata probing |
| `pdftotext` | PDF text extraction |
| `ocrmypdf` | PDF OCR fallback |
| `tesseract` | OCR engine used by `ocrmypdf` |

Run `moth tools doctor --pretty` to inspect Python resolution, the Trafilatura
version, and the module status. Doctor reports `missing` when Python or the
Trafilatura module is unavailable.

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
fallback.

Host mode is explicit. Configure it in the JSON config file:

```json
{
  "browser": {
    "isolation": "host",
    "bin": "/Applications/Google Chrome.app/Contents/MacOS/Google Chrome"
  }
}
```

Host mode requires `browser.bin` or `ROD_BROWSER_BIN`. The internal
`moth daemon run` command also accepts `--browser-bin`. Moth does not search
common install paths or fall back to a host browser when container isolation
fails.

The embedded seccomp profile is written owner-only into each browser profile
state directory. Set `browser.seccomp_profile` to override it.

`ROD_NO_SANDBOX=1` disables the Chromium sandbox in host mode. Use it only in
trusted CI or container environments where Chrome cannot start with its sandbox
enabled.

## Commands

| Command | Purpose |
| --- | --- |
| `moth search web <query>` | Search web pages. |
| `moth search images <query>` | Search images. |
| `moth search videos <query>` | Search videos. |
| `moth fetch <url>` | Fetch one URL. `--text` extracts text and `--extractor` selects auto, trafilatura, or visible. |
| `moth youtube search <query>` | Search YouTube videos. `--cursor` or `--page-token` paginates results. |
| `moth youtube metadata <video-id>` | Fetch YouTube video metadata. |
| `moth youtube subtitles <url-or-id>` | Download YouTube subtitles. |
| `moth youtube audio <url-or-id>` | Extract YouTube audio. |
| `moth podcast search <query>` | Search Podcast Index. |
| `moth podcast episodes --feed-id <feed-id>` | List Podcast Index episodes, with `metadata.transcripts` when published. |
| `moth podcast audio <feed-url> <episode-guid> --output-file <path>` | Download one podcast episode enclosure. |
| `moth podcast transcribe <feed-url> <episode-guid>` | Download and transcribe one podcast episode. |
| `moth podcast transcript <feed-id> <episode-guid>` | Read one published episode transcript as plain text. |
| `moth pdf extract-text <file-or-url>` | Extract text from a PDF. |
| `moth transcribe <file>` | Transcribe one local audio file through AssemblyAI or OpenAI. |
| `moth browser session start`, `moth browser session stop`, `moth browser page open`, `moth browser page list` | Run persistent browser operations. |
| `moth browser maintenance prune`, `moth browser maintenance reap` | Remove dead browser state and stale owned browsers. |
| `moth tools doctor` | Inspect external tools. |
| `moth version` | Print the Moth version. |

Run help for details:

```sh
moth --help
moth fetch --help
moth browser --help
```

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

## Third-party notices

The browser seccomp profile is based on the Playwright Docker seccomp profile
(Apache License 2.0). Attribution and the source revision are in
`docker/THIRD_PARTY_NOTICES.md`.

## Browser state

Persistent browser commands store state under `.moth/browser` for local scope
and `~/.moth/browser` for global scope. State includes the debugger endpoint,
process metadata, and active page identifiers.

Treat browser state as local operational data. Do not share it across machines
or users.

## Security notes

Moth fetches untrusted URLs, starts browsers, executes explicit local tools, and
writes files requested by CLI arguments. Use it locally or in trusted job
runners. Validate inputs before exposing Moth through another service.

Approval tokens are short-lived HMAC grants signed with the local daemon bearer
token. They are bound to the daemon method, exact params, and expiration. This
protects an agent that can only call the Moth CLI and has no shell or TTY. It
does not protect against an arbitrary shell: such a process can read the daemon
token, sign its own grants, or bypass Moth entirely. Tokens are replayable
within their short lifetime.

Security boundaries:

- credentials are environment-only;
- config files are non-secret;
- downloads and captures are bounded by limits;
- external tools are executed without shell interpolation;
- provider API responses and website content remain untrusted input.

Report vulnerabilities privately. See [SECURITY.md](SECURITY.md).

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

Browser-tag CI also runs with `ROD_NO_SANDBOX=1` on GitHub Actions because the
hosted Linux runner cannot use Chrome's sandbox in this setup.

## License

Moth software source code is licensed under the Apache License, Version 2.0. See
[LICENSE](LICENSE).

Third-party services, APIs, websites, media, trademarks, and downloaded content
remain subject to their original terms and rights. See [NOTICE](NOTICE).
