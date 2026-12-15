# Contributing

Thanks for contributing to Skixx. This guide covers local setup, checks, and the
documentation rules.

## Requirements

- Go 1.27.5 or newer, matching `go.mod`.
- `make`.
- Podman or Docker for browser integration tests.
- Optional external tools for integration tests: `yt-dlp`, `ffmpeg`, `ffprobe`,
  `pdftotext`, `ocrmypdf`, `tesseract`, and Trafilatura. Run
  `skixx tools check` to inspect what is available.

## Setup

```sh
git clone https://github.com/alnah/skixx
cd skixx
go build ./...
make help
```

## Checks

Run the fast checks while working:

```sh
make quick
```

Before pushing, run the CI-equivalent checks:

```sh
make check
```

Browser integration tests need a browser and are part of the full suite:

```sh
make ci
```

Individual targets:

```sh
make fmt              # format Go files and imports
make fmt-check        # check formatting
make fix              # apply Go modernizer fixes
make fix-check        # check pending modernizer fixes
make lint             # golangci-lint
make vet              # go vet
make test             # unit tests
make test-race        # race tests
make cover            # coverage profile and summary
make test-browser     # browser-tag integration tests
make cover-browser    # browser-tag coverage
make govulncheck      # reachable vulnerabilities
make goreleaser-check # validate release config
```

CI runs the browser job with `ROD_NO_SANDBOX=1` on GitHub Actions, because the
hosted Linux runner cannot use Chrome's sandbox in this setup. Do not copy that
setting to a local machine.

## Style

- Format with `gofmt` and `goimports -local github.com/alnah/skixx`.
- Prefer standard library and explicit errors.
- Wrap errors with context and `%w`.
- Pass `context.Context` as the first parameter.
- Keep files near 500 lines; split by responsibility.
- Name files after what they define, not after the module.
- Write short, behavior-driven doc comments for exported symbols.

## Tests

- Assert observable behavior and stable contracts, not private structure.
- Cover happy paths, failure paths, boundaries, and error propagation.
- Use the race detector for concurrency changes.
- Keep coverage meaningful in `internal/...`; keep `cmd/...` thin.
- Add a regression test with every bug fix.

## Documentation

The README is the entry point, not the reference.

- Generated references stay authoritative: `skixx schema`, `skixx help`, and
  `go doc`. Do not copy them into Markdown.
- Add a note under `docs/` only when the content is not derivable from a
  generated reference, stays stable across releases, and is too long for the
  README.
- Update `docs/README.md` when adding a note.
- Record architectural decisions under `docs/adr/`, one decision per record.
- Update docs in the same change as the code.
- Check links and command examples before opening a pull request.

## Commits and releases

Commit prefixes drive the generated release notes. `docs:`, `test:`, `tests:`,
`chore:`, `ci:`, and `build:` commits are excluded; `feat:` and `fix:` commits
are kept.

Releases follow `v0.Y.Z` tags, validated by
`scripts/ensure-v0-release-tag.sh`. The public interface is unstable until
v1.0.0.

## Security

Report vulnerabilities privately. See [SECURITY.md](SECURITY.md). Do not open
a public issue for a security problem.

## License

Skixx is licensed under the Apache License 2.0. By contributing, you agree that
your contribution is licensed under the same terms. See [LICENSE](LICENSE)
and [NOTICE](NOTICE).
