package cli

import (
	"slices"
	"strings"
	"testing"
)

// TestYouTubeSearchHelpExposesOnlyCursorPagination requires catalog help to
// advertise --cursor and no retired pagination alias.
func TestYouTubeSearchHelpExposesOnlyCursorPagination(t *testing.T) {
	harness := newCommandHarness()

	stdout, stderr, err := harness.execute("help", "youtube", "search")
	if err != nil {
		t.Fatalf("execute help youtube search: %v\nstderr: %s", err, stderr)
	}
	if !strings.Contains(stdout, "--cursor") {
		t.Fatalf("youtube search help missing --cursor:\n%s", stdout)
	}
	if strings.Contains(stdout, "--page-token") {
		t.Fatalf("youtube search help still advertises --page-token:\n%s", stdout)
	}
}

// TestYouTubeSearchSchemaExposesOnlyCursorPagination pins the pagination flag
// surface of youtube.search: --cursor stays, --page-token is gone.
func TestYouTubeSearchSchemaExposesOnlyCursorPagination(t *testing.T) {
	_, document := contractSchemaForRoot(t)

	command, found := findContractSchemaCommand(document, "youtube.search")
	if !found {
		t.Fatal("schema missing command youtube.search")
	}

	got := make([]string, 0, len(command.Flags))
	for _, flag := range command.Flags {
		got = append(got, flag.Name)
	}
	for _, want := range []string{"region", "lang", "safe", "cursor"} {
		if !slices.Contains(got, want) {
			t.Errorf("youtube.search schema flags = %v, missing --%s", got, want)
		}
	}
	if slices.Contains(got, "page-token") {
		t.Errorf("youtube.search schema still exposes --page-token: %v", got)
	}
	if len(got) != 4 {
		t.Errorf("youtube.search schema flags = %v, want exactly region, lang, safe, cursor", got)
	}
}

// findContractSchemaCommand returns the schema command with the given ID.
func findContractSchemaCommand(
	document contractSchemaDocument,
	id CommandID,
) (contractSchemaCommand, bool) {
	for _, command := range document.Commands {
		if CommandID(command.ID) == id {
			return command, true
		}
	}
	return contractSchemaCommand{}, false
}
