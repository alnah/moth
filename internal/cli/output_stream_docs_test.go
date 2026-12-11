package cli

import (
	"os"
	"strings"
	"testing"
)

// TestReadmeDocumentsAgentOutputStreamContract pins the machine-facing stream
// contract: one JSON document per run, errors on stderr, warning semantics,
// shared exit codes, and artifact manifests.
//
//nolint:gocyclo // Documentation assertions stay in one table.
func TestReadmeDocumentsAgentOutputStreamContract(t *testing.T) {
	rawReadme, err := os.ReadFile(repositoryReadmePath(t))
	if err != nil {
		t.Fatalf("read README: %v", err)
	}
	readme := strings.ToLower(string(rawReadme))

	t.Run("success", func(t *testing.T) {
		if !containsAny(readme,
			"one json document",
			"single json document",
			"exactly one json document",
		) {
			t.Error("README does not state that success prints one JSON document")
		}
		if !containsAny(readme, "stdout", "standard output") {
			t.Error("README does not name stdout as the success stream")
		}
		if !containsAny(readme, "stderr", "standard error") {
			t.Error("README does not name stderr in the success contract")
		}
		if !containsAny(readme,
			"nothing on stderr",
			"nothing to stderr",
			"stderr is empty",
			"stderr stays empty",
			"empty stderr",
			"no stderr output",
		) {
			t.Error("README does not state that success leaves stderr empty")
		}
	})

	t.Run("error", func(t *testing.T) {
		if !containsAny(readme, "errors are json", "error document", "json error") {
			t.Error("README does not state that errors are JSON documents")
		}
		if !containsAny(readme, "stderr", "standard error") {
			t.Error("README does not name stderr as the error stream")
		}
		if !containsAny(readme,
			"stdout is empty",
			"empty stdout",
			"nothing on stdout",
			"no stdout output",
			"stdout stays empty",
		) {
			t.Error("README does not state that errors leave stdout empty")
		}
		if !containsAny(readme,
			"non-zero exit",
			"nonzero exit",
			"non-zero status",
			"non-zero exit code",
			"exit code is not zero",
			"non-zero code",
		) {
			t.Error("README does not state that errors return a non-zero exit code")
		}
	})

	t.Run("warnings", func(t *testing.T) {
		if !strings.Contains(readme, "warnings") {
			t.Fatal("README does not mention warnings")
		}
		if !containsAny(readme,
			"warnings array is always present",
			"warnings array is always included",
			"warnings array is always emitted",
			"warnings are always present",
			"warnings is always present",
			"warnings is always included",
			"always include a warnings array",
			"always includes a warnings array",
			"always emit a warnings array",
			"always emits a warnings array",
			"warnings always present",
			"present even when empty",
		) {
			t.Error("README does not state that the warnings array is always present")
		}
		if !containsAny(readme,
			"read warnings even when the exit code is 0",
			"read warnings even on success",
			"inspect warnings even on success",
			"warnings even when the exit code is 0",
			"warnings even on success",
			"warnings on every result",
			"warnings are meaningful on success",
		) {
			t.Error("README does not state that warnings must be read when the exit code is 0")
		}
		if !containsAny(readme,
			"empty result can be a success",
			"empty result may be a success",
			"empty results can be a success",
			"empty results may be a success",
			"no results can be a success",
			"no results may be a success",
			"empty result with warnings",
			"empty results with warnings",
			"success with warnings",
			"succeeds with warnings",
			"can succeed with warnings",
		) {
			t.Error("README does not state that an empty result can be a success with warnings")
		}
	})

	t.Run("exit codes", func(t *testing.T) {
		for _, code := range []string{
			"| 0 |",
			"| 1 |",
			"| 2 |",
			"| 3 |",
			"| 4 |",
			"| 5 |",
		} {
			if !strings.Contains(readme, code) {
				t.Errorf("README does not document exit code row %q", code)
			}
		}
		if !containsAny(readme,
			"publish the same list",
			"publish the same exit codes",
			"publish identical exit codes",
			"publish an identical list",
			"same exit code list",
		) {
			t.Error("README does not state that help and schema publish the same exit codes")
		}
	})

	t.Run("artifacts", func(t *testing.T) {
		if !strings.Contains(readme, "manifest") {
			t.Error("README does not mention artifact manifests")
		}
		if !containsAny(readme, "stdout", "standard output") {
			t.Error("README does not state that artifact manifests go to stdout")
		}
		if !containsAny(readme, "file on disk", "files on disk", "written to disk", "on disk") {
			t.Error("README does not state that artifact commands write files to disk")
		}
	})
}
