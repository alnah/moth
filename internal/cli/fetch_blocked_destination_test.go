package cli

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/alnah/skixx/internal/content"
	"github.com/alnah/skixx/internal/egress"
	"github.com/alnah/skixx/internal/webfetch"
)

func TestWebFetchRenderBlockedDestinationIsExplicitPolicyFailure(t *testing.T) {
	harness := newCommandHarness()
	fetch := &blockedDestinationWebFetch{}
	harness.deps.WebFetch = fetch

	stdout, stderr, err := harness.execute(
		"web", "fetch", "https://blocked.test/private", "--render", "--text",
	)
	if err == nil {
		t.Fatal("execute web fetch --render error = nil, want egress refusal")
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty stdout for a blocked response", stdout)
	}
	if !errors.Is(err, egress.ErrBlockedDestination) {
		t.Fatalf("command error = %v, want errors.Is egress.ErrBlockedDestination", err)
	}
	if !fetch.request.UseBrowser {
		t.Fatalf("fetch request = %#v, want browser rendering", fetch.request)
	}
	// The exit code table maps policy refusals to exit 5; an egress refusal is a
	// policy refusal.
	if code := ExitCode(err); code != 5 {
		t.Fatalf("ExitCode(%v) = %d, want 5 (policy refusal)", err, code)
	}

	document := decodeSingleJSONErrorDocument(t, stderr)
	if document.Type != "error" {
		t.Fatalf("type = %q, want error", document.Type)
	}
	if document.Error.Code != "egress_blocked" {
		t.Fatalf("error.code = %q, want egress_blocked", document.Error.Code)
	}
}

type blockedDestinationWebFetch struct {
	request webfetch.Request
}

func (fetch *blockedDestinationWebFetch) Fetch(
	_ context.Context,
	request webfetch.Request,
) (content.Pack, error) {
	fetch.request = request
	return content.Pack{}, fmt.Errorf("fetch %s: %w", request.URL, egress.ErrBlockedDestination)
}
