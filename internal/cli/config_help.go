package cli

// configHelpTopic is the help topic that documents the JSON config file.
const configHelpTopic = "config"

// newConfigHelp renders the config file contract: the JSON shape, where
// browser.mode lives, and every non-secret setting Moth accepts. It never
// loads a config file or a runtime dependency.
func newConfigHelp() string {
	return `moth config - Configuration file format

Usage:
  moth --config PATH <command>

File:
  JSON object holding non-secret settings only. Unknown fields fail.
  Moth loads the file only when --config PATH is passed.
  Precedence: flags, then the --config file, then environment and defaults.

browser:
  browser.bin: string, browser executable path
  browser.backend: auto, podman, docker
  browser.isolation: container, host
  browser.mode: readonly, interactive, approval (default readonly)
  browser.approval_hosts: array of host names approved in approval mode
  browser.critical_actions: array of download, input, connect
  browser.image: string, browser container image
  browser.seccomp_profile: string, browser seccomp profile path
  browser.network.allow_hosts: array of host names
  browser.network.allow_ports: array of ports

limits:
  limits.timeout: duration string such as 30s; 0 disables the deadline
  limits.limit: integer from 1 to 20
  limits.max_bytes: integer greater than 0
  limits.retries: integer at least 0
  limits.retry_base: duration greater than 0
  limits.retry_max: duration greater than 0 and at least limits.retry_base

audit:
  audit.max_bytes: integer at least 0
  audit.retention: duration string

Example:
{
  "browser": {
    "mode": "approval",
    "approval_hosts": ["example.com"]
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
`
}
