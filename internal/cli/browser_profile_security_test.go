package cli

import (
	"testing"

	"github.com/spf13/cobra"

	"github.com/alnah/moth/internal/config"
)

func TestBrowserStartAcceptsProfileFlag(t *testing.T) {
	harness := newCommandHarness()

	stdout, stderr, err := harness.execute("browser", "start", "--profile", "research", "--local")
	if err != nil {
		t.Fatalf("browser start --profile error = %v\nstderr: %s", err, stderr)
	}
	if stdout == "" {
		t.Fatal("browser start --profile stdout = empty, want status JSON")
	}
	if harness.browser.start.Scope != "local" {
		t.Fatalf("browser start scope = %q, want local", harness.browser.start.Scope)
	}
	// Blocker: browser.StartRequest has no Profile field yet, so profile routing
	// cannot be asserted without inventing a production API.
}

func TestBrowserOpenRoutesProfileFlag(t *testing.T) {
	harness := newCommandHarness()

	stdout, stderr, err := harness.execute("browser", "open", "https://example.test", "--profile", "research")
	if err != nil {
		t.Fatalf("browser open --profile error = %v\nstderr: %s", err, stderr)
	}
	if stdout == "" {
		t.Fatal("browser open --profile stdout = empty, want page JSON")
	}
	if harness.browser.open.ProfileName != "research" {
		t.Fatalf("browser open profile = %q, want research", harness.browser.open.ProfileName)
	}
}

func TestBrowserProfileFlagAcceptedByLifecycleCommands(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{
			name: "stop",
			args: []string{"browser", "stop", "--profile", "research", "--local"},
		},
		{
			name: "status",
			args: []string{"browser", "status", "--profile", "research", "--local"},
		},
		{
			name: "prune",
			args: []string{"browser", "prune", "--profile", "research", "--dry-run"},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			harness := newCommandHarness()
			stdout, stderr, err := harness.execute(tt.args...)
			if err != nil {
				t.Fatalf("browser %s --profile error = %v\nstderr: %s", tt.name, err, stderr)
			}
			if stdout == "" {
				t.Fatalf("browser %s --profile stdout = empty, want JSON", tt.name)
			}
			// Blocker: StopRequest, StatusRequest and MaintenanceOptions have no
			// Profile field yet, so profile routing cannot be asserted.
		})
	}
}

func TestPhase3HostIsolationIsConfigOnly(t *testing.T) {
	t.Run("file accepts host isolation", func(t *testing.T) {
		configPath := writeCLIConfigFile(t, `{"browser": {"isolation": "host"}}`)
		if _, err := config.LoadFile(configPath); err != nil {
			t.Fatalf("LoadFile(host isolation) error = %v, want nil", err)
		}
	})

	t.Run("commands expose no security override flags", func(t *testing.T) {
		root := NewRootCommand(defaultTestDependencies())
		browser := findChildCommand(t, root, "browser")
		commands := []*cobra.Command{root, browser, findChildCommand(t, browser, "start")}

		for _, command := range commands {
			for _, flag := range []string{"isolation", "approve", "no-sandbox"} {
				if commandFlagExists(command, flag) {
					t.Errorf("%s exposes forbidden flag --%s", command.CommandPath(), flag)
				}
			}
		}
	})
}

func TestBrowserCommandsDoNotExposeForbiddenSecurityFlags(t *testing.T) {
	root := NewRootCommand(defaultTestDependencies())
	browser := findChildCommand(t, root, "browser")

	commands := []*cobra.Command{root, browser}
	for _, name := range []string{
		"start",
		"stop",
		"status",
		"connect",
		"open",
		"click",
		"input",
		"download",
	} {
		commands = append(commands, findChildCommand(t, browser, name))
	}

	for _, command := range commands {
		for _, flag := range []string{"isolation", "approve", "no-sandbox"} {
			if commandFlagExists(command, flag) {
				t.Errorf("%s exposes forbidden flag --%s", command.CommandPath(), flag)
			}
		}
	}
}

func findChildCommand(t *testing.T, parent *cobra.Command, name string) *cobra.Command {
	t.Helper()

	for _, child := range parent.Commands() {
		if child.Name() == name {
			return child
		}
	}
	t.Fatalf("command %q not found under %q", name, parent.CommandPath())
	return nil
}

func commandFlagExists(command *cobra.Command, name string) bool {
	if command.Flags().Lookup(name) != nil {
		return true
	}
	if command.PersistentFlags().Lookup(name) != nil {
		return true
	}
	return command.InheritedFlags().Lookup(name) != nil
}
