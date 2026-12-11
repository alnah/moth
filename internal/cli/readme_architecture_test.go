package cli

import (
	"bytes"
	"io"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

// TestReadmeOmitsLegacyCommandPaths rejects the superseded command tree and
// counting flags from the user-facing documentation.
func TestReadmeOmitsLegacyCommandPaths(t *testing.T) {
	readme := readReadmeLowercase(t)

	for _, legacy := range []string{
		"moth search web",
		"moth fetch",
		"moth transcribe",
		"moth pdf2txt",
		"moth tools doctor",
		"browser start --local",
		"--max-results",
		"--page-token",
	} {
		if strings.Contains(readme, legacy) {
			t.Errorf("README still documents legacy path or flag %q", legacy)
		}
	}
}

// TestReadmeDocumentsResourceFirstPaths requires one documented invocation per
// public command group of the resource-first tree.
func TestReadmeDocumentsResourceFirstPaths(t *testing.T) {
	readme := readReadmeLowercase(t)

	for _, path := range []string{
		"moth web search",
		"moth images search",
		"moth videos search",
		"moth browser session start",
		"moth browser page open",
		"moth browser interact click",
		"moth browser capture screenshot",
		"moth browser inspect accessibility",
		"moth browser maintenance prune",
		"moth audio transcribe",
		"moth pdf extract-text",
		"moth tools check",
		"moth schema",
		"moth help ",
		"moth version",
	} {
		if !strings.Contains(readme, path) {
			t.Errorf("README does not document target path %q", path)
		}
	}
}

// TestReadmeDocumentsAgentContract pins the machine-facing contract: schema
// discovery, bounded lists, separated outputs, exit codes, and explicit
// non-interactive or destructive flags.
func TestReadmeDocumentsAgentContract(t *testing.T) {
	readme := readReadmeLowercase(t)

	for _, fragment := range []string{
		"moth schema",
		"--limit",
		"--output-file",
		"--output-dir",
		"exit codes",
		"--no-input",
		"--dry-run",
		"--yes",
	} {
		if !strings.Contains(readme, fragment) {
			t.Errorf("README does not document agent contract fragment %q", fragment)
		}
	}

	for _, meaning := range []string{"invalid arguments", "approval required"} {
		if !strings.Contains(readme, meaning) {
			t.Errorf("README does not document exit code meaning %q", meaning)
		}
	}
}

// TestReadmeDocumentsCompletedToolsCheck requires the README to publish one
// stream contract: a completed check exits 0 with ok false and
// missing_required, and no tools check exception remains.
func TestReadmeDocumentsCompletedToolsCheck(t *testing.T) {
	readme := readReadmeLowercase(t)

	for _, stale := range []string{"documented exception", "stdout report exception", "exits 1"} {
		if strings.Contains(readme, stale) {
			t.Errorf("README still documents retired tools check exception %q", stale)
		}
	}

	section := readmeWindowAround(readme, "when a probed tool is missing", 800)
	if section == "" {
		t.Fatal("README does not document the completed tools check result")
	}
	for _, want := range []string{"ok", "missing_required"} {
		if !strings.Contains(section, want) {
			t.Errorf("README tools check section = %q, want %q", section, want)
		}
	}
	if !containsAny(section, "exit code 0", "exits 0", "rc=0") {
		t.Errorf("README tools check section = %q, want the completed-check exit code 0", section)
	}
}

// TestReadmeContainsAgentWorkflowExample requires one copy-pasteable example
// that discovers the schema, searches the web, and opens a browser page.
func TestReadmeContainsAgentWorkflowExample(t *testing.T) {
	rawReadme, err := os.ReadFile(repositoryReadmePath(t))
	if err != nil {
		t.Fatalf("read README: %v", err)
	}

	for _, block := range readmeCodeBlocks(string(rawReadme)) {
		lowercaseBlock := strings.ToLower(block)
		if strings.Contains(lowercaseBlock, "moth schema") &&
			strings.Contains(lowercaseBlock, "moth web search") &&
			strings.Contains(lowercaseBlock, "moth browser page") {
			return
		}
	}

	t.Error("README contains no agent example with moth schema, moth web search, and moth browser page")
}

// TestNonTTYHelpAndErrorsDoNotReadStdin proves that help and usage errors
// finish without a terminal prompt by counting reads on a non-TTY stdin.
func TestNonTTYHelpAndErrorsDoNotReadStdin(t *testing.T) {
	tests := []struct {
		name      string
		args      []string
		wantError bool
	}{
		{
			name: "help",
			args: []string{"--help"},
		},
		{
			name:      "usage error",
			args:      []string{"missing-command"},
			wantError: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			command := NewRootCommand(defaultTestDependencies())
			stdin := &nonTTYStdin{}
			command.SetIn(stdin)

			var stdout bytes.Buffer
			var stderr bytes.Buffer
			command.SetOut(&stdout)
			command.SetErr(&stderr)
			command.SetArgs(tt.args)

			done := make(chan error, 1)
			go func() {
				done <- command.Execute()
			}()

			select {
			case err := <-done:
				if tt.wantError && err == nil {
					t.Fatalf("execute %v: error = nil, want usage error; stderr: %s", tt.args, stderr.String())
				}
				if !tt.wantError && err != nil {
					t.Fatalf("execute %v: %v\nstderr: %s", tt.args, err, stderr.String())
				}
			case <-time.After(5 * time.Second):
				t.Fatalf("execute %v did not finish within 5s, want no stdin wait", tt.args)
			}

			if reads := stdin.reads.Load(); reads != 0 {
				t.Fatalf("execute %v read stdin %d times on a non-TTY, want 0 prompts", tt.args, reads)
			}
		})
	}
}

// nonTTYStdin is a non-terminal stdin that counts reads so tests can prove a
// command never prompts. It fails immediately instead of blocking.
type nonTTYStdin struct {
	reads atomic.Int32
}

// Read records one attempted prompt read and reports end of input.
func (stdin *nonTTYStdin) Read([]byte) (int, error) {
	stdin.reads.Add(1)
	return 0, io.EOF
}

// readReadmeLowercase reads the repository README as lowercase text.
func readReadmeLowercase(t *testing.T) string {
	t.Helper()

	rawReadme, err := os.ReadFile(repositoryReadmePath(t))
	if err != nil {
		t.Fatalf("read README: %v", err)
	}
	return strings.ToLower(string(rawReadme))
}

// readmeCodeBlocks returns the fenced code blocks of a Markdown document.
func readmeCodeBlocks(document string) []string {
	var blocks []string
	var current strings.Builder
	inBlock := false

	for line := range strings.SplitSeq(document, "\n") {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			if inBlock {
				blocks = append(blocks, current.String())
				current.Reset()
			}
			inBlock = !inBlock
			continue
		}
		if inBlock {
			current.WriteString(line)
			current.WriteString("\n")
		}
	}

	return blocks
}
