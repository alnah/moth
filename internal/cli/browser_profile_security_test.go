package cli

import (
	"testing"

	"github.com/spf13/cobra"

	"github.com/alnah/skixx/internal/config"
)

func TestBrowserStartAcceptsProfileFlag(t *testing.T) {
	harness := newCommandHarness()

	stdout, stderr, err := harness.execute("browser", "session", "start", "--profile", "research", "--scope", "local")
	if err != nil {
		t.Fatalf("browser session start --profile error = %v\nstderr: %s", err, stderr)
	}
	if stdout == "" {
		t.Fatal("browser start --profile stdout = empty, want status JSON")
	}
	if harness.browser.start.Scope != "local" {
		t.Fatalf("browser start scope = %q, want local", harness.browser.start.Scope)
	}
	if harness.browser.start.Profile != "research" {
		t.Fatalf("browser start profile = %q, want research", harness.browser.start.Profile)
	}
}

func TestBrowserOpenRoutesProfileFlag(t *testing.T) {
	harness := newCommandHarness()

	stdout, stderr, err := harness.execute("browser", "page", "open", "https://example.test", "--profile", "research")
	if err != nil {
		t.Fatalf("browser page open --profile error = %v\nstderr: %s", err, stderr)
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
		name   string
		args   []string
		expect func(*testing.T, *fakeBrowser)
	}{
		{
			name: "stop",
			args: []string{"browser", "session", "stop", "--profile", "research", "--scope", "local", "--yes"},
			expect: func(t *testing.T, fake *fakeBrowser) {
				t.Helper()
				if fake.stop.Profile != "research" {
					t.Fatalf("browser stop profile = %q, want research", fake.stop.Profile)
				}
			},
		},
		{
			name: "status",
			args: []string{"browser", "session", "status", "--profile", "research", "--scope", "local"},
			expect: func(t *testing.T, fake *fakeBrowser) {
				t.Helper()
				if fake.status.Profile != "research" {
					t.Fatalf("browser status profile = %q, want research", fake.status.Profile)
				}
			},
		},
		{
			name: "prune",
			args: []string{"browser", "maintenance", "prune", "--profile", "research", "--dry-run"},
			expect: func(t *testing.T, fake *fakeBrowser) {
				t.Helper()
				if fake.pruneOptions.Profile != "research" {
					t.Fatalf("browser prune profile = %q, want research", fake.pruneOptions.Profile)
				}
			},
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
			tt.expect(t, harness.browser)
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
		commands := []*cobra.Command{root}
		for _, path := range [][]string{
			{"browser"},
			{"browser", "session"},
			{"browser", "session", "start"},
		} {
			command, _, err := root.Find(path)
			if err != nil {
				t.Fatalf("find command %v: %v", path, err)
			}
			commands = append(commands, command)
		}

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
	for _, path := range [][]string{
		{"session", "start"},
		{"session", "stop"},
		{"session", "status"},
		{"session", "connect"},
		{"page", "open"},
		{"interact", "click"},
		{"interact", "type"},
		{"capture", "download"},
	} {
		parent := browser
		for _, name := range path {
			parent = findChildCommand(t, parent, name)
		}
		commands = append(commands, parent)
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
