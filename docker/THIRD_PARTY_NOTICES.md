# Third-party notices

## Playwright seccomp profile

`seccomp.json` in this directory and `internal/browser/seccomp.json` are based
on the Playwright Docker seccomp profile:

- Project: Playwright
- Source: https://github.com/microsoft/playwright/blob/main/utils/docker/seccomp_profile.json
- Revision used: `ae935a43d9e376e4759548f6b3c6905c7b282333`
- License: Apache License 2.0

The profile is used to run Chromium with its sandbox under the browser
container. Skixx keeps `SYS_CHROOT` in its container capabilities.
