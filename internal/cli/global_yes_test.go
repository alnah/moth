package cli

import (
	"encoding/json"
	"errors"
	"os"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/alnah/skixx/internal/browser"
	"github.com/alnah/skixx/internal/supervisor"
)

// TestYesIsGlobalPersistentFlag pins the global --yes contract: one root
// persistent bool flag, inherited by every command and never re-registered
// locally.
func TestYesIsGlobalPersistentFlag(t *testing.T) {
	root := NewRootCommand(defaultTestDependencies())

	flag := root.PersistentFlags().Lookup("yes")
	if flag == nil {
		t.Fatal("root persistent flags have no --yes, want one global approval flag")
	}
	if got := flag.Value.Type(); got != "bool" {
		t.Fatalf("--yes type = %q, want bool", got)
	}

	for _, command := range contractAllCommands(root)[1:] {
		if local := command.LocalFlags().Lookup("yes"); local != nil {
			t.Errorf(
				"%s registers a local --yes, want only the inherited global flag",
				command.CommandPath(),
			)
		}
		if inherited := command.InheritedFlags().Lookup("yes"); inherited == nil {
			t.Errorf("%s does not inherit the global --yes", command.CommandPath())
		}
	}
}

// TestGlobalYesIsAcceptedByReadOnlyCommands proves the inherited flag parses
// before and after a subcommand that has no approval gate.
func TestGlobalYesIsAcceptedByReadOnlyCommands(t *testing.T) {
	for _, args := range [][]string{
		{"--yes", "version"},
		{"version", "--yes"},
	} {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			stdout, stderr, err := executeRootCommand(args...)
			if err != nil {
				t.Fatalf("execute %q: %v\nstderr: %s", strings.Join(args, " "), err, stderr)
			}
			if stderr != "" {
				t.Fatalf("execute %q stderr = %q, want empty", strings.Join(args, " "), stderr)
			}
			var document versionDocument
			if err := json.Unmarshal([]byte(stdout), &document); err != nil {
				t.Fatalf("decode version payload %q: %v", stdout, err)
			}
			if document.Type != "version" {
				t.Fatalf("document type = %q, want version", document.Type)
			}
		})
	}
}

// TestGlobalYesApprovesDestructiveMutationsAtAnyPosition proves the one global
// flag satisfies every destructive gate whether written before or after the
// subcommand.
func TestGlobalYesApprovesDestructiveMutationsAtAnyPosition(t *testing.T) {
	tests := []struct {
		name   string
		args   []string
		assert func(*testing.T, *commandHarness)
	}{
		{
			name: "browser session stop",
			args: []string{"browser", "session", "stop", "--scope", "local", "--profile", "research"},
			assert: func(t *testing.T, harness *commandHarness) {
				t.Helper()
				want := browser.StopRequest{Scope: "local", Profile: "research"}
				if harness.browser.stop != want {
					t.Fatalf("Stop request = %#v, want %#v", harness.browser.stop, want)
				}
			},
		},
		{
			name: "browser maintenance prune",
			args: []string{"browser", "maintenance", "prune", "--profile", "research"},
			assert: func(t *testing.T, harness *commandHarness) {
				t.Helper()
				want := browser.MaintenanceOptions{Profile: "research"}
				if !reflect.DeepEqual(harness.browser.pruneOptions, want) {
					t.Fatalf("Prune options = %#v, want %#v", harness.browser.pruneOptions, want)
				}
			},
		},
		{
			name: "browser maintenance reap",
			args: []string{"browser", "maintenance", "reap", "--all", "--profile", "research"},
			assert: func(t *testing.T, harness *commandHarness) {
				t.Helper()
				want := browser.ReapOptions{All: true, Profile: "research"}
				if !reflect.DeepEqual(harness.browser.reapOptions, want) {
					t.Fatalf("Reap options = %#v, want %#v", harness.browser.reapOptions, want)
				}
			},
		},
	}

	for _, tt := range tests {
		for _, position := range []string{"before", "after"} {
			t.Run(tt.name+"/"+position, func(t *testing.T) {
				harness := newCommandHarness()

				args := placeApprovalFlag(tt.args, position, "--yes")
				stdout, stderr, err := harness.execute(args...)
				if err != nil {
					t.Fatalf("execute %q: %v\nstderr: %s", strings.Join(args, " "), err, stderr)
				}
				document := decodeInteractionDocument(t, stdout)
				if document.DryRun {
					t.Fatalf("dry_run = true, want real mutation; payload: %s", stdout)
				}
				tt.assert(t, harness)
			})
		}
	}
}

// TestGlobalYesApprovesDaemonStopBeforeSubcommand proves the global flag
// satisfies the daemon shutdown gate in the leading position.
func TestGlobalYesApprovesDaemonStopBeforeSubcommand(t *testing.T) {
	runtimeDir := newShortRuntimeDir(t)
	startTestDaemon(t, runtimeDir)

	stdout, stderr, err := executeRootCommand("--yes", "daemon", "stop", "--runtime-dir", runtimeDir)
	if err != nil {
		t.Fatalf("execute --yes daemon stop: %v\nstderr: %s", err, stderr)
	}
	document := decodeInteractionDocument(t, stdout)
	if document.DryRun {
		t.Fatalf("dry_run = true, want real shutdown; payload: %s", stdout)
	}
	if _, err := supervisor.ReadRuntime(runtimeDir); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("runtime after approved stop error = %v, want removed", err)
	}
}

// TestSchemaPublishesGlobalYesOnce pins the schema split: yes appears once in
// global_flags as a bool and disappears from every command flag list.
func TestSchemaPublishesGlobalYesOnce(t *testing.T) {
	_, document := contractSchemaForRoot(t)

	flag, found := findSchemaGlobalFlag(document.GlobalFlags, "yes")
	if !found {
		t.Fatalf("schema global_flags missing yes: %+v", document.GlobalFlags)
	}
	if flag.Type != "bool" {
		t.Errorf("schema global yes type = %q, want bool", flag.Type)
	}
	if flag.Required {
		t.Error("schema global yes required = true, want false")
	}
	if strings.TrimSpace(flag.Description) == "" {
		t.Error("schema global yes description is empty, want documentation")
	}

	commands := make(map[string]contractSchemaCommand, len(document.Commands))
	for _, command := range document.Commands {
		commands[command.ID] = command
	}
	for _, id := range []string{
		"daemon.stop",
		"browser.session.stop",
		"browser.page.close",
		"browser.page.open",
		"browser.interact.click",
		"browser.interact.type",
		"browser.capture.screenshot",
		"browser.capture.pdf",
		"browser.capture.download",
		"browser.maintenance.prune",
		"browser.maintenance.reap",
	} {
		command, found := commands[id]
		if !found {
			t.Errorf("schema commands missing %q", id)
			continue
		}
		if _, count := findContractSchemaFlag(command.Flags, "yes"); count != 0 {
			t.Errorf("schema command %q still lists yes, want it only in global_flags", id)
		}
	}
}

// placeApprovalFlag returns args with flag written before or after the command.
func placeApprovalFlag(args []string, position string, flag string) []string {
	if position == "before" {
		return append([]string{flag}, args...)
	}
	return append(slices.Clone(args), flag)
}
