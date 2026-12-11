package cli

import (
	"strings"
	"testing"
)

// TestBrowserApprovalCommandsInheritGlobalYesWithoutDryRun pins the flag
// surface of every browser capability that may require approval: the inherited
// global --yes, never a local approval flag or --dry-run.
func TestBrowserApprovalCommandsInheritGlobalYesWithoutDryRun(t *testing.T) {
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
			if local := command.LocalFlags().Lookup("yes"); local != nil {
				t.Fatalf("%s registers a local --yes, want the inherited global flag", command.CommandPath())
			}
			flag := command.InheritedFlags().Lookup("yes")
			if flag == nil {
				t.Fatalf("%s does not inherit the global --yes", command.CommandPath())
			}
			if flag.Value.Type() != "bool" {
				t.Fatalf("%s inherited --yes type = %q, want bool", command.CommandPath(), flag.Value.Type())
			}
			if command.Flags().Lookup("dry-run") != nil {
				t.Fatalf("%s registers --dry-run, want no planning flag", command.CommandPath())
			}
		})
	}
}

// TestBrowserApprovalSpecsDeclareGlobalYesWithoutDryRun keeps the catalog
// contract aligned with the global approval flag: no local yes, no --dry-run.
func TestBrowserApprovalSpecsDeclareGlobalYesWithoutDryRun(t *testing.T) {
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
			if _, found := flagNames["yes"]; found {
				t.Fatalf("flags = %v, want no local %q", spec.Flags, "yes")
			}
			if _, found := flagNames["dry-run"]; found {
				t.Fatalf("flags = %v, want no %q", spec.Flags, "dry-run")
			}
		})
	}
}
