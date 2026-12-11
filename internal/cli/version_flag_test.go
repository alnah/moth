package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// TestRootVersionFlagMatchesVersionCommand pins --version to the existing
// version command contract: same JSON document, same stdout, empty stderr,
// exit status 0, and the same global flag handling.
func TestRootVersionFlagMatchesVersionCommand(t *testing.T) {
	previousVersion := version
	version = "v9.9.9-test"
	t.Cleanup(func() { version = previousVersion })

	tests := []struct {
		name        string
		flagArgs    []string
		commandArgs []string
	}{
		{
			name:        "compact JSON",
			flagArgs:    []string{"--version"},
			commandArgs: []string{"version"},
		},
		{
			name:        "pretty JSON",
			flagArgs:    []string{"--version", "--pretty"},
			commandArgs: []string{"version", "--pretty"},
		},
		{
			name:        "global flags before version flag",
			flagArgs:    []string{"--pretty", "--quiet", "--no-color", "--version"},
			commandArgs: []string{"--pretty", "--quiet", "--no-color", "version"},
		},
		{
			name: "global runtime flags",
			flagArgs: []string{
				"--limit", "5", "--timeout", "2s", "--max-bytes", "1024", "--retries", "1", "--version",
			},
			commandArgs: []string{
				"--limit", "5", "--timeout", "2s", "--max-bytes", "1024", "--retries", "1", "version",
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			wantStdout, wantStderr, wantErr := executeRootCommand(tt.commandArgs...)
			if wantErr != nil {
				t.Fatalf("execute %q: %v\nstderr: %s", tt.commandArgs, wantErr, wantStderr)
			}
			if wantStderr != "" {
				t.Fatalf("version stderr = %q, want empty stderr", wantStderr)
			}

			stdout, stderr, err := executeRootCommand(tt.flagArgs...)
			if err != nil {
				t.Fatalf("execute %q: %v\nstderr: %s", tt.flagArgs, err, stderr)
			}
			if got := ExitCode(err); got != exitSuccess {
				t.Fatalf("exit code = %d, want %d", got, exitSuccess)
			}
			if stderr != "" {
				t.Fatalf("stderr = %q, want empty stderr", stderr)
			}
			if stdout != wantStdout {
				t.Fatalf("--version stdout = %q, want same document as version %q", stdout, wantStdout)
			}

			var document versionDocument
			if err := json.Unmarshal([]byte(stdout), &document); err != nil {
				t.Fatalf("decode --version JSON %q: %v", stdout, err)
			}
			if document.Type != "version" {
				t.Fatalf("type = %q, want version", document.Type)
			}
			if document.Version != version {
				t.Fatalf("version = %q, want %q", document.Version, version)
			}
		})
	}
}

// TestRootVersionFlagHonorsOutputFlag pins --version to the version command
// document destination: --output writes the same JSON to a file or stdout.
func TestRootVersionFlagHonorsOutputFlag(t *testing.T) {
	previousVersion := version
	version = "v9.9.9-test"
	t.Cleanup(func() { version = previousVersion })

	wantStdout, wantStderr, wantErr := executeRootCommand("version")
	if wantErr != nil {
		t.Fatalf("execute version: %v\nstderr: %s", wantErr, wantStderr)
	}
	if wantStderr != "" {
		t.Fatalf("version stderr = %q, want empty stderr", wantStderr)
	}

	t.Run("file", func(t *testing.T) {
		outputPath := filepath.Join(t.TempDir(), "nested", "version.json")

		stdout, stderr, err := executeRootCommand("--version", "--output", outputPath)
		if err != nil {
			t.Fatalf("execute --version --output: %v\nstderr: %s", err, stderr)
		}
		if stdout != "" {
			t.Fatalf("stdout = %q, want empty stdout when --output writes JSON", stdout)
		}
		if stderr != "" {
			t.Fatalf("stderr = %q, want empty stderr", stderr)
		}

		payload, readErr := os.ReadFile(outputPath) //nolint:gosec // Test reads a path under t.TempDir().
		if readErr != nil {
			t.Fatalf("read output JSON: %v", readErr)
		}
		if string(payload) != wantStdout {
			t.Fatalf("output file = %q, want same document as version %q", payload, wantStdout)
		}
	})

	t.Run("stdout dash", func(t *testing.T) {
		stdout, stderr, err := executeRootCommand("--version", "--output", "-")
		if err != nil {
			t.Fatalf("execute --version --output -: %v\nstderr: %s", err, stderr)
		}
		if stderr != "" {
			t.Fatalf("stderr = %q, want empty stderr", stderr)
		}
		if stdout != wantStdout {
			t.Fatalf("stdout = %q, want same document as version %q", stdout, wantStdout)
		}
	})
}

// TestRootVersionFlagRejectsArtifactFlags keeps --version as strict as the
// version command: artifact destinations are invalid arguments and write no file.
func TestRootVersionFlagRejectsArtifactFlags(t *testing.T) {
	if _, _, err := executeRootCommand("--version"); err != nil {
		t.Fatalf("execute --version: %v, want success before artifact flag checks", err)
	}

	for _, flag := range []string{"--output-file", "--output-dir"} {
		t.Run(flag, func(t *testing.T) {
			artifactPath := filepath.Join(t.TempDir(), "artifact")

			wantStdout, wantStderr, wantErr := executeRootCommand("version", flag, artifactPath)
			if wantErr == nil {
				t.Fatalf("execute version %s: error = nil, want refusal", flag)
			}
			if wantStdout != "" {
				t.Fatalf("version %s stdout = %q, want empty stdout", flag, wantStdout)
			}
			wantDocument := decodeSingleJSONErrorDocument(t, wantStderr)
			if wantDocument.Error.Code != codeInvalidArguments {
				t.Fatalf("version %s error.code = %q, want %q", flag, wantDocument.Error.Code, codeInvalidArguments)
			}

			stdout, stderr, err := executeRootCommand("--version", flag, artifactPath)
			if err == nil {
				t.Fatalf("execute --version %s: error = nil, want refusal", flag)
			}
			if stdout != "" {
				t.Fatalf("--version %s stdout = %q, want empty stdout", flag, stdout)
			}
			document := decodeSingleJSONErrorDocument(t, stderr)
			if document.Error.Code != wantDocument.Error.Code {
				t.Fatalf(
					"--version %s error.code = %q, want same code as version %q",
					flag, document.Error.Code, wantDocument.Error.Code,
				)
			}
			if !strings.Contains(document.Error.Message, flag) {
				t.Fatalf("--version %s error.message = %q, want it to name %s", flag, document.Error.Message, flag)
			}
			if got, want := ExitCode(err), ExitCode(wantErr); got != want {
				t.Fatalf("--version %s exit code = %d, want %d", flag, got, want)
			}
			if _, statErr := os.Stat(artifactPath); !errors.Is(statErr, fs.ErrNotExist) {
				t.Fatalf("--version %s created %q, want no file", flag, artifactPath)
			}
		})
	}
}

// TestRootVersionFlagSkipsConfigurationAndDependencies pins --version as a
// side-effect-free root flag: a broken config path must not fail it and the
// dependency factory must never run.
func TestRootVersionFlagSkipsConfigurationAndDependencies(t *testing.T) {
	previousVersion := version
	version = "v9.9.9-test"
	t.Cleanup(func() { version = previousVersion })

	previousFactory := defaultDependencyFactory
	factoryCalls := 0
	defaultDependencyFactory = func(defaultDependencyOptions) defaultDependencySet {
		factoryCalls++
		return defaultDependencySet{}
	}
	t.Cleanup(func() { defaultDependencyFactory = previousFactory })

	missingConfig := filepath.Join(t.TempDir(), "missing.json")
	root := NewRootCommand(Dependencies{})

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	root.SetOut(&stdout)
	root.SetErr(&stderr)
	root.SetArgs([]string{"--config", missingConfig, "--version"})

	err := root.Execute()
	if err != nil {
		t.Fatalf("execute --config missing --version: %v\nstderr: %s", err, stderr.String())
	}
	if got := ExitCode(err); got != exitSuccess {
		t.Fatalf("exit code = %d, want %d", got, exitSuccess)
	}
	if factoryCalls != 0 {
		t.Fatalf("--version built runtime dependencies %d times, want 0", factoryCalls)
	}
	if stderr.Len() != 0 {
		t.Fatalf("stderr = %q, want empty stderr", stderr.String())
	}

	var document versionDocument
	if err := json.Unmarshal(stdout.Bytes(), &document); err != nil {
		t.Fatalf("decode --version JSON %q: %v", stdout.String(), err)
	}
	if document.Type != "version" {
		t.Fatalf("type = %q, want version", document.Type)
	}
	if document.Version != version {
		t.Fatalf("version = %q, want %q", document.Version, version)
	}
}
