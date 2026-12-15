package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/alnah/skixx/internal/audit"
	"github.com/alnah/skixx/internal/browser"
	"github.com/alnah/skixx/internal/supervisor"
)

// interactionDocument is the minimal JSON shape shared by approval and dry-run results.
type interactionDocument struct {
	Type   string `json:"type"`
	DryRun bool   `json:"dry_run"`
}

// TestNoInputIsGlobalAndReachesDependencies pins the global --no-input contract.
// NoInput selects the fail-closed approver at the dependency factory boundary.
func TestNoInputIsGlobalAndReachesDependencies(t *testing.T) {
	previousFactory := defaultDependencyFactory
	t.Cleanup(func() { defaultDependencyFactory = previousFactory })

	var got defaultDependencyOptions
	defaultDependencyFactory = func(options defaultDependencyOptions) defaultDependencySet {
		got = options
		return defaultDependencySet{Dependencies: defaultTestDependencies()}
	}

	harness := newCommandHarness()
	deps := harness.deps
	deps.Tools = nil
	cmd := NewRootCommand(deps)

	flag := cmd.PersistentFlags().Lookup("no-input")
	if flag == nil || flag.Value.Type() != "bool" {
		t.Fatalf("--no-input persistent flag = %v, want global bool flag", flag)
	}

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs([]string{"--no-input", "tools", "check"})
	if err := cmd.Execute(); err != nil {
		t.Fatalf("execute --no-input tools check: %v\nstderr: %s", err, stderr.String())
	}
	if !got.NoInput {
		t.Fatalf("dependency options = %#v, want NoInput=true", got)
	}
}

// TestBrowserSessionStopRequiresExplicitApproval covers destructive stop,
// dry-run planning, and explicit --yes approval.
func TestBrowserSessionStopRequiresExplicitApproval(t *testing.T) {
	t.Run("mutation without yes", func(t *testing.T) {
		harness := newCommandHarness()

		stdout, stderr, err := harness.execute(
			"browser", "session", "stop",
			"--scope", "local",
			"--profile", "research",
		)
		requireApprovalFailure(t, stdout, stderr, err)
		if harness.browser.stop != (browser.StopRequest{}) {
			t.Fatalf("Stop request = %#v, want no Stop call without --yes", harness.browser.stop)
		}
	})

	t.Run("dry run", func(t *testing.T) {
		harness := newCommandHarness()

		stdout, stderr, err := harness.execute(
			"browser", "session", "stop",
			"--scope", "local",
			"--profile", "research",
			"--dry-run",
		)
		if err != nil {
			t.Fatalf("execute browser session stop --dry-run: %v\nstderr: %s", err, stderr)
		}
		document := decodeInteractionDocument(t, stdout)
		if document.Type != "browser_status" {
			t.Fatalf("type = %q, want browser_status", document.Type)
		}
		if !document.DryRun {
			t.Fatalf("dry_run = false, want true; payload: %s", stdout)
		}
		if harness.browser.stop != (browser.StopRequest{}) {
			t.Fatalf("Stop request = %#v, want no Stop call during dry-run", harness.browser.stop)
		}
	})

	t.Run("approved mutation", func(t *testing.T) {
		harness := newCommandHarness()

		stdout, stderr, err := harness.execute(
			"browser", "session", "stop",
			"--scope", "local",
			"--profile", "research",
			"--yes",
		)
		if err != nil {
			t.Fatalf("execute browser session stop --yes: %v\nstderr: %s", err, stderr)
		}
		want := browser.StopRequest{Scope: "local", Profile: "research"}
		if harness.browser.stop != want {
			t.Fatalf("Stop request = %#v, want %#v", harness.browser.stop, want)
		}
		document := decodeInteractionDocument(t, stdout)
		if document.DryRun {
			t.Fatalf("dry_run = true, want real mutation; payload: %s", stdout)
		}
	})
}

// TestBrowserPageCloseRequiresExplicitApproval covers destructive close,
// dry-run planning, and explicit --yes approval.
func TestBrowserPageCloseRequiresExplicitApproval(t *testing.T) {
	t.Run("mutation without yes", func(t *testing.T) {
		harness := newCommandHarness()

		stdout, stderr, err := harness.execute(
			"browser", "page", "close", "page-2",
			"--profile", "research",
			"--session", "review",
		)
		requireApprovalFailure(t, stdout, stderr, err)
		if harness.browser.closePage != (browser.PageSelection{}) {
			t.Fatalf("ClosePage request = %#v, want no ClosePage call without --yes", harness.browser.closePage)
		}
	})

	t.Run("dry run", func(t *testing.T) {
		harness := newCommandHarness()

		stdout, stderr, err := harness.execute(
			"browser", "page", "close", "page-2",
			"--profile", "research",
			"--session", "review",
			"--dry-run",
		)
		if err != nil {
			t.Fatalf("execute browser page close --dry-run: %v\nstderr: %s", err, stderr)
		}
		document := decodeInteractionDocument(t, stdout)
		if document.Type != "browser_operation" {
			t.Fatalf("type = %q, want browser_operation", document.Type)
		}
		if !document.DryRun {
			t.Fatalf("dry_run = false, want true; payload: %s", stdout)
		}
		if harness.browser.closePage != (browser.PageSelection{}) {
			t.Fatalf("ClosePage request = %#v, want no ClosePage call during dry-run", harness.browser.closePage)
		}
	})

	t.Run("approved mutation", func(t *testing.T) {
		harness := newCommandHarness()

		stdout, stderr, err := harness.execute(
			"browser", "page", "close", "page-2",
			"--profile", "research",
			"--session", "review",
			"--yes",
		)
		if err != nil {
			t.Fatalf("execute browser page close --yes: %v\nstderr: %s", err, stderr)
		}
		want := browser.PageSelection{ProfileName: "research", SessionName: "review", PageID: "page-2"}
		if harness.browser.closePage != want {
			t.Fatalf("ClosePage request = %#v, want %#v", harness.browser.closePage, want)
		}
		document := decodeInteractionDocument(t, stdout)
		if document.DryRun {
			t.Fatalf("dry_run = true, want real mutation; payload: %s", stdout)
		}
	})
}

// TestBrowserMaintenanceDryRunNeedsNoApproval checks that planning stays read-only.
func TestBrowserMaintenanceDryRunNeedsNoApproval(t *testing.T) {
	t.Run("prune", func(t *testing.T) {
		harness := newCommandHarness()

		stdout, stderr, err := harness.execute(
			"browser", "maintenance", "prune",
			"--profile", "research",
			"--dry-run",
		)
		if err != nil {
			t.Fatalf("execute browser maintenance prune --dry-run: %v\nstderr: %s", err, stderr)
		}
		document := decodeInteractionDocument(t, stdout)
		if document.Type != "browser_prune" || !document.DryRun {
			t.Fatalf("document = %#v, want browser_prune dry-run; payload: %s", document, stdout)
		}
		want := browser.MaintenanceOptions{Profile: "research", DryRun: true}
		if !reflect.DeepEqual(harness.browser.pruneOptions, want) {
			t.Fatalf("Prune options = %#v, want %#v", harness.browser.pruneOptions, want)
		}
	})

	t.Run("reap", func(t *testing.T) {
		harness := newCommandHarness()

		stdout, stderr, err := harness.execute(
			"browser", "maintenance", "reap",
			"--all",
			"--profile", "research",
			"--dry-run",
		)
		if err != nil {
			t.Fatalf("execute browser maintenance reap --dry-run: %v\nstderr: %s", err, stderr)
		}
		document := decodeInteractionDocument(t, stdout)
		if document.Type != "browser_reap" || !document.DryRun {
			t.Fatalf("document = %#v, want browser_reap dry-run; payload: %s", document, stdout)
		}
		want := browser.ReapOptions{All: true, DryRun: true, Profile: "research"}
		if !reflect.DeepEqual(harness.browser.reapOptions, want) {
			t.Fatalf("ReapAll options = %#v, want %#v", harness.browser.reapOptions, want)
		}
	})
}

// TestBrowserMaintenanceMutationRequiresExplicitApproval rejects real cleanup
// without --yes and passes the approved mutation through.
func TestBrowserMaintenanceMutationRequiresExplicitApproval(t *testing.T) {
	t.Run("prune requires yes", func(t *testing.T) {
		harness := newCommandHarness()

		stdout, stderr, err := harness.execute(
			"browser", "maintenance", "prune",
			"--profile", "research",
		)
		requireApprovalFailure(t, stdout, stderr, err)
		if !reflect.DeepEqual(harness.browser.pruneOptions, browser.MaintenanceOptions{}) {
			t.Fatalf("Prune options = %#v, want no Prune call without --yes", harness.browser.pruneOptions)
		}
	})

	t.Run("prune approved", func(t *testing.T) {
		harness := newCommandHarness()

		stdout, stderr, err := harness.execute(
			"browser", "maintenance", "prune",
			"--profile", "research",
			"--yes",
		)
		if err != nil {
			t.Fatalf("execute browser maintenance prune --yes: %v\nstderr: %s", err, stderr)
		}
		want := browser.MaintenanceOptions{Profile: "research"}
		if !reflect.DeepEqual(harness.browser.pruneOptions, want) {
			t.Fatalf("Prune options = %#v, want %#v", harness.browser.pruneOptions, want)
		}
		document := decodeInteractionDocument(t, stdout)
		if document.DryRun {
			t.Fatalf("dry_run = true, want real mutation; payload: %s", stdout)
		}
	})

	t.Run("reap requires yes", func(t *testing.T) {
		harness := newCommandHarness()

		stdout, stderr, err := harness.execute(
			"browser", "maintenance", "reap",
			"--all",
			"--profile", "research",
		)
		requireApprovalFailure(t, stdout, stderr, err)
		if !reflect.DeepEqual(harness.browser.reapOptions, browser.ReapOptions{}) {
			t.Fatalf("ReapAll options = %#v, want no ReapAll call without --yes", harness.browser.reapOptions)
		}
	})

	t.Run("reap approved", func(t *testing.T) {
		harness := newCommandHarness()

		stdout, stderr, err := harness.execute(
			"browser", "maintenance", "reap",
			"--all",
			"--profile", "research",
			"--yes",
		)
		if err != nil {
			t.Fatalf("execute browser maintenance reap --yes: %v\nstderr: %s", err, stderr)
		}
		want := browser.ReapOptions{All: true, Profile: "research"}
		if !reflect.DeepEqual(harness.browser.reapOptions, want) {
			t.Fatalf("ReapAll options = %#v, want %#v", harness.browser.reapOptions, want)
		}
		document := decodeInteractionDocument(t, stdout)
		if document.DryRun {
			t.Fatalf("dry_run = true, want real mutation; payload: %s", stdout)
		}
	})
}

// TestDaemonStopRequiresApprovalAndDryRunKeepsDaemon proves dry-run planning
// never shuts the daemon down and that mutation needs explicit approval.
func TestDaemonStopRequiresApprovalAndDryRunKeepsDaemon(t *testing.T) {
	runtimeDir := newShortRuntimeDir(t)
	startTestDaemon(t, runtimeDir)

	stdout, stderr, err := executeRootCommand("daemon", "stop", "--runtime-dir", runtimeDir)
	requireApprovalFailure(t, stdout, stderr, err)
	assertDaemonStatus(t, runtimeDir, "running")

	stdout, stderr, err = executeRootCommand("daemon", "stop", "--runtime-dir", runtimeDir, "--dry-run")
	if err != nil {
		t.Fatalf("execute daemon stop --dry-run: %v\nstderr: %s", err, stderr)
	}
	document := decodeInteractionDocument(t, stdout)
	if document.Type != "daemon_status" || !document.DryRun {
		t.Fatalf("document = %#v, want daemon_status dry-run; payload: %s", document, stdout)
	}
	assertDaemonStatus(t, runtimeDir, "running")

	stdout, stderr, err = executeRootCommand("daemon", "stop", "--runtime-dir", runtimeDir, "--yes")
	if err != nil {
		t.Fatalf("execute daemon stop --yes: %v\nstderr: %s", err, stderr)
	}
	document = decodeInteractionDocument(t, stdout)
	if document.DryRun {
		t.Fatalf("dry_run = true, want real shutdown; payload: %s", stdout)
	}
	if _, err := supervisor.ReadRuntime(runtimeDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("runtime after approved stop error = %v, want removed", err)
	}
}

// TestApprovalAndPolicyFailuresUsePolicyExitCode covers provider policy errors
// surfaced by commands and the fail-closed process status.
func TestApprovalAndPolicyFailuresUsePolicyExitCode(t *testing.T) {
	tests := []struct {
		name     string
		cause    error
		wantCode string
	}{
		{name: "policy denied", cause: browser.ErrPolicyDenied, wantCode: "policy_denied"},
		{name: "approval required", cause: browser.ErrApprovalRequired, wantCode: "approval_required"},
		{name: "approval not tty", cause: audit.ErrApprovalNotTTY, wantCode: "approval_required"},
		{name: "approval denied", cause: audit.ErrApprovalDenied, wantCode: "approval_denied"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			harness := newCommandHarness()
			harness.browser.err = tt.cause

			stdout, stderr, err := harness.execute(
				"browser", "session", "stop",
				"--scope", "local",
				"--yes",
			)
			if err == nil {
				t.Fatalf("command error = nil, want %s", tt.wantCode)
			}
			if stdout != "" {
				t.Fatalf("stdout = %q, want empty stdout on policy failure", stdout)
			}
			document := decodeSingleJSONErrorDocument(t, stderr)
			if document.Error.Code != tt.wantCode {
				t.Fatalf("error.code = %q, want %q", document.Error.Code, tt.wantCode)
			}
			if code := ExitCode(err); code != 5 {
				t.Fatalf("ExitCode(%v) = %d, want 5", err, code)
			}
		})
	}
}

// TestDestructiveBrowserSpecsDeclareDryRunAndApproval keeps catalog metadata
// aligned with the destructive command behavior.
func TestDestructiveBrowserSpecsDeclareDryRunAndApproval(t *testing.T) {
	ids := []CommandID{
		browserSessionStopID,
		browserPageCloseID,
		browserMaintenancePruneID,
		browserMaintenanceReapID,
	}

	for _, id := range ids {
		t.Run(string(id), func(t *testing.T) {
			spec := newBrowserCommandSpec(id)

			if !slices.Contains(spec.Effects, EffectDestructive) {
				t.Fatalf("effects = %v, want %q", spec.Effects, EffectDestructive)
			}
			if !spec.SupportsDryRun {
				t.Fatal("SupportsDryRun = false, want true")
			}
			if !spec.ApprovalRequired {
				t.Fatal("ApprovalRequired = false, want true")
			}

			flagNames := make(map[string]struct{}, len(spec.Flags))
			for _, flag := range spec.Flags {
				flagNames[flag.Name] = struct{}{}
			}
			if _, found := flagNames["dry-run"]; !found {
				t.Fatalf("flags = %v, want %q", spec.Flags, "dry-run")
			}
			if _, found := flagNames["yes"]; found {
				t.Fatalf("flags = %v, want no local %q", spec.Flags, "yes")
			}
		})
	}
}

// requireApprovalFailure asserts the fail-closed missing-approval contract.
func requireApprovalFailure(t *testing.T, stdout string, stderr string, err error) {
	t.Helper()

	if err == nil {
		t.Fatal("command error = nil, want approval_required")
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty stdout when approval is missing", stdout)
	}
	document := decodeSingleJSONErrorDocument(t, stderr)
	if document.Error.Code != "approval_required" {
		t.Fatalf("error.code = %q, want approval_required", document.Error.Code)
	}
	if code := ExitCode(err); code != 5 {
		t.Fatalf("ExitCode(%v) = %d, want 5", err, code)
	}
}

// decodeInteractionDocument decodes one dry-run or approval JSON document.
func decodeInteractionDocument(t *testing.T, payload string) interactionDocument {
	t.Helper()

	if strings.TrimSpace(payload) == "" {
		t.Fatal("JSON payload is empty")
	}
	var document interactionDocument
	if err := json.Unmarshal([]byte(payload), &document); err != nil {
		t.Fatalf("decode JSON payload %q: %v", payload, err)
	}
	return document
}

// assertDaemonStatus checks the daemon state without starting a missing daemon.
func assertDaemonStatus(t *testing.T, runtimeDir string, want string) {
	t.Helper()

	stdout, stderr, err := executeRootCommand("daemon", "status", "--runtime-dir", runtimeDir)
	if err != nil {
		t.Fatalf("execute daemon status: %v\nstderr: %s", err, stderr)
	}
	document := decodeDaemonStatus(t, stdout)
	if document.Status != want {
		t.Fatalf("daemon status = %q, want %q", document.Status, want)
	}
}
