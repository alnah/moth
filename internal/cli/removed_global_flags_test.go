package cli

import (
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// removedGlobalFlagNames lists the no-op global flags deleted from the CLI.
var removedGlobalFlagNames = []string{"no-color", "quiet"}

// retainedGlobalFlagNames lists global flags whose contract must not change.
var retainedGlobalFlagNames = []string{"no-input", "pretty", "verbose"}

// TestRemovedGlobalFlagsAreRejectedAsUnknownFlags pins the removal of --quiet
// and --no-color: any position must fail parsing with invalid arguments,
// exit status 2, and empty stdout.
func TestRemovedGlobalFlagsAreRejectedAsUnknownFlags(t *testing.T) {
	tests := []struct {
		name string
		args []string
		flag string
	}{
		{name: "quiet before command", args: []string{"--quiet", "version"}, flag: "--quiet"},
		{name: "quiet after command", args: []string{"version", "--quiet"}, flag: "--quiet"},
		{name: "quiet with value", args: []string{"--quiet=true", "version"}, flag: "--quiet"},
		{name: "no-color before command", args: []string{"--no-color", "version"}, flag: "--no-color"},
		{name: "no-color after command", args: []string{"version", "--no-color"}, flag: "--no-color"},
		{name: "no-color with value", args: []string{"--no-color=true", "version"}, flag: "--no-color"},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			joined := strings.Join(tt.args, " ")
			stdout, stderr, err := executeRootCommand(tt.args...)
			if err == nil {
				t.Fatalf("execute %q error = nil, want unknown flag error", joined)
			}
			if got := ExitCode(err); got != exitInvalidArgument {
				t.Fatalf("ExitCode(execute %q) = %d, want %d", joined, got, exitInvalidArgument)
			}
			if stdout != "" {
				t.Fatalf("execute %q stdout = %q, want empty stdout", joined, stdout)
			}

			document := decodeSingleJSONErrorDocument(t, stderr)
			if document.Error.Code != codeInvalidArguments {
				t.Fatalf("execute %q error.code = %q, want %q", joined, document.Error.Code, codeInvalidArguments)
			}
			if !strings.Contains(document.Error.Message, "unknown flag") {
				t.Fatalf("execute %q error.message = %q, want unknown flag", joined, document.Error.Message)
			}
			if !strings.Contains(document.Error.Message, tt.flag) {
				t.Fatalf(
					"execute %q error.message = %q, want it to name %s",
					joined, document.Error.Message, tt.flag,
				)
			}
		})
	}
}

// TestRemovedGlobalFlagsRunNoCommandWork proves rejected flags fail before any
// provider call or artifact write.
func TestRemovedGlobalFlagsRunNoCommandWork(t *testing.T) {
	for _, flag := range []string{"--quiet", "--no-color"} {
		t.Run(flag, func(t *testing.T) {
			harness := newCommandHarness()
			rawFetcher := &rawWebFetch{
				body:        []byte("payload"),
				contentType: "text/plain",
			}
			harness.deps.WebFetch = rawFetcher
			path := filepath.Join(t.TempDir(), "body.txt")

			stdout, stderr, err := harness.execute(
				flag, "web", "fetch", "https://example.test/body.txt",
				"--raw", "--output-file", path,
			)
			if err == nil {
				t.Fatalf("execute %s raw fetch error = nil, want unknown flag error", flag)
			}
			if got := ExitCode(err); got != exitInvalidArgument {
				t.Fatalf("ExitCode(execute %s raw fetch) = %d, want %d", flag, got, exitInvalidArgument)
			}
			if stdout != "" {
				t.Fatalf("execute %s raw fetch stdout = %q, want empty stdout", flag, stdout)
			}
			if rawFetcher.rawCalls != 0 || rawFetcher.fetchCalls != 0 {
				t.Fatalf(
					"web fetch calls = raw:%d fetch:%d, want 0 for rejected %s",
					rawFetcher.rawCalls, rawFetcher.fetchCalls, flag,
				)
			}
			if _, statErr := os.Stat(path); !errors.Is(statErr, fs.ErrNotExist) {
				t.Fatalf("artifact %q stat error = %v, want not exist after rejected %s", path, statErr, flag)
			}

			document := decodeSingleJSONErrorDocument(t, stderr)
			if document.Error.Code != codeInvalidArguments {
				t.Fatalf("execute %s raw fetch error.code = %q, want %q", flag, document.Error.Code, codeInvalidArguments)
			}
		})
	}
}

// TestRemovedGlobalFlagsLeaveDocumentationSurfaces keeps the schema, root help,
// and README aligned with the removed flags while retained global flags stay
// documented.
func TestRemovedGlobalFlagsLeaveDocumentationSurfaces(t *testing.T) {
	root, document := contractSchemaForRoot(t)

	for _, name := range removedGlobalFlagNames {
		if _, found := findSchemaGlobalFlag(document.GlobalFlags, name); found {
			t.Errorf("schema global_flags still lists --%s, want it removed", name)
		}
		if flag := root.PersistentFlags().Lookup(name); flag != nil {
			t.Errorf("root persistent flags still expose --%s, want it removed", name)
		}
	}
	for _, name := range retainedGlobalFlagNames {
		if _, found := findSchemaGlobalFlag(document.GlobalFlags, name); !found {
			t.Errorf("schema global_flags missing retained --%s", name)
		}
	}

	help, stderr, err := executeRootCommand("--help")
	if err != nil {
		t.Fatalf("execute --help: %v\nstderr: %s", err, stderr)
	}
	if stderr != "" {
		t.Fatalf("execute --help stderr = %q, want empty stderr", stderr)
	}
	for _, name := range removedGlobalFlagNames {
		if helpMentionsFlag(help, name) {
			t.Errorf("root help still lists --%s, want it removed:\n%s", name, help)
		}
	}
	for _, name := range retainedGlobalFlagNames {
		if !helpMentionsFlag(help, name) {
			t.Errorf("root help missing retained --%s:\n%s", name, help)
		}
	}

	readme := readReadmeLowercase(t)
	for _, name := range removedGlobalFlagNames {
		if strings.Contains(readme, "--"+name) {
			t.Errorf("README still mentions --%s, want it removed", name)
		}
	}
}

// helpMentionsFlag reports whether rendered help carries a flag line for name.
func helpMentionsFlag(help string, name string) bool {
	for line := range strings.SplitSeq(help, "\n") {
		trimmed := strings.TrimSpace(line)
		if trimmed == "--"+name ||
			strings.HasPrefix(trimmed, "--"+name+" ") ||
			strings.HasPrefix(trimmed, "--"+name+"[") {
			return true
		}
	}
	return false
}
