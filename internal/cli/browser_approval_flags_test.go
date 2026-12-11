package cli

import (
	"strings"
	"testing"
)

// TestBrowserApprovalCommandsRegisterYesWithoutDryRun pins the flag surface of
// every browser capability that may require approval: explicit --yes, no --dry-run.
func TestBrowserApprovalCommandsRegisterYesWithoutDryRun(t *testing.T) {
	harness := newCommandHarness()
	root := NewRootCommand(harness.deps)

	paths := [][]string{
		{"browser", "page", "open"},
		{"browser", "capture", "screenshot"},
		{"browser", "capture", "pdf"},
		{"browser", "capture", "download"},
		{"browser", "interact", "click"},
		{"browser", "interact", "type"},
	}
	for _, path := range paths {
		t.Run(strings.Join(path, " "), func(t *testing.T) {
			command, _, err := root.Find(path)
			if err != nil {
				t.Fatalf("find %q: %v", path, err)
			}
			flag := command.Flags().Lookup("yes")
			if flag == nil {
				t.Fatalf("%s does not register --yes", command.CommandPath())
			}
			if flag.Value.Type() != "bool" {
				t.Fatalf("%s --yes type = %q, want bool", command.CommandPath(), flag.Value.Type())
			}
			if command.Flags().Lookup("dry-run") != nil {
				t.Fatalf("%s registers --dry-run, want no planning flag", command.CommandPath())
			}
		})
	}
}

// TestBrowserApprovalSpecsDeclareYesWithoutDryRun keeps the catalog contract
// aligned with the registered flags of approval-capable commands.
func TestBrowserApprovalSpecsDeclareYesWithoutDryRun(t *testing.T) {
	ids := []CommandID{
		browserPageOpenID,
		browserCaptureScreenshotID,
		browserCapturePDFID,
		browserCaptureDownloadID,
		browserInteractClickID,
		browserInteractTypeID,
	}

	for _, id := range ids {
		t.Run(string(id), func(t *testing.T) {
			spec := newBrowserCommandSpec(id)

			flagNames := make(map[string]struct{}, len(spec.Flags))
			for _, flag := range spec.Flags {
				flagNames[flag.Name] = struct{}{}
			}
			if _, found := flagNames["yes"]; !found {
				t.Fatalf("flags = %v, want %q", spec.Flags, "yes")
			}
			if _, found := flagNames["dry-run"]; found {
				t.Fatalf("flags = %v, want no %q", spec.Flags, "dry-run")
			}
		})
	}
}
