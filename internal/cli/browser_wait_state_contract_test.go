package cli

import (
	"strings"
	"testing"
)

// TestBrowserWaitRejectsUnknownStateListingAllowedValues pins the wait state
// enum contract: an invalid value names the accepted states, not only the
// rejected one.
func TestBrowserWaitRejectsUnknownStateListingAllowedValues(t *testing.T) {
	harness := newCommandHarness()

	stdout, stderr, err := harness.execute(
		"browser", "interact", "wait", ".ready", "--state", "hidden",
	)
	if err == nil {
		t.Fatal("execute browser interact wait --state hidden: error = nil, want invalid arguments")
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty stdout", stdout)
	}

	document := decodeSingleJSONErrorDocument(t, stderr)
	if document.Error.Code != "invalid_arguments" {
		t.Fatalf("error.code = %q, want invalid_arguments", document.Error.Code)
	}
	for _, want := range []string{"attached", "visible"} {
		if !strings.Contains(document.Error.Message, want) {
			t.Fatalf("error.message = %q, want accepted wait state %q named", document.Error.Message, want)
		}
	}
	if harness.browser.wait.Selector != "" {
		t.Fatalf("wait request = %#v, want no service call", harness.browser.wait)
	}
}

// TestBrowserWaitHelpAndSchemaListAllowedValues pins the published enum: help
// and schema both name attached and visible.
func TestBrowserWaitHelpAndSchemaListAllowedValues(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{name: "help", args: []string{"browser", "interact", "wait", "--help"}},
		{name: "schema", args: []string{"schema", "browser.interact.wait"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			stdout, stderr, err := executeRootCommand(tt.args...)
			if err != nil {
				t.Fatalf("execute %v: %v\nstderr: %s", tt.args, err, stderr)
			}
			for _, want := range []string{"attached", "visible"} {
				if !strings.Contains(stdout, want) {
					t.Fatalf("%s output = %q, want wait state %q", tt.name, stdout, want)
				}
			}
		})
	}
}
