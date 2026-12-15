# Rollback

This runbook restores a previous Skixx release without losing browser state or
configuration. It applies to a local, single-user install.

## Before upgrading

1. Record the current version: `skixx version`.
2. Record the target version and keep its release archive and checksum.
3. Stop the daemon: `skixx daemon stop`.
4. Back up local state and configuration:

```sh
backup="$HOME/skixx-rollback-$(date +%Y%m%dT%H%M%S)"
mkdir -p "$backup"
cp -R "$HOME/.skixx" "$backup/skixx" 2>/dev/null || true
cp "$HOME/.config/skixx/config.json" "$backup/config.json" 2>/dev/null || true
```

5. Verify the backup exists before replacing the binary.

## Roll back the binary

Install the previous tagged version, then verify identity:

```sh
go install github.com/alnah/skixx/cmd/skixx@vX.Y.Z
skixx version
```

For a release archive, verify the published checksum before replacing the
binary. Never install a version whose checksum does not match.

## Restore state

1. Start the previous binary: `skixx daemon run` in its usual service context.
2. Run `skixx daemon status`. `status` and `browser.ready` must be read together.
3. Run `skixx tools check`.
4. Smoke test one read command, for example `skixx web fetch https://example.com`.
5. If browser state is incompatible, stop the daemon, move `$HOME/.skixx` aside,
   restore the backup, and start again. Do not mix state directories from two
   versions.

## Failure policy

- A failed rollback keeps the daemon stopped; do not leave two versions running.
- A state downgrade that cannot be read is an explicit failure. Restore the
  backup instead of editing state files by hand.
- Record the version, command output, and state backup path in the incident
  notes.

## Limits

Rollback does not migrate state forward. A state directory written by a newer
version may be unreadable by an older version; the backup is the recovery path.
