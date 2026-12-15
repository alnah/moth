package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"strings"
	"testing"

	"github.com/alnah/skixx/internal/browser"
)

// contextWaitBrowser simulates a browser service wait that runs until the
// caller context ends and then returns the configured outcome.
type contextWaitBrowser struct {
	*fakeBrowser
	outcome func(context.Context, browser.WaitRequest) error
}

func (fake *contextWaitBrowser) Wait(ctx context.Context, request browser.WaitRequest) error {
	fake.wait = request
	return fake.outcome(ctx, request)
}

// TestBrowserWaitDeadlineContract pins the wait failure contract: an expired
// wait, including a client timeout, reports selector_not_found with exit status
// 1 and names the selector and state while preserving both sentinels. Explicit
// cancellation outside a deadline stays context.Canceled.
func TestBrowserWaitDeadlineContract(t *testing.T) {
	const selector = "#late"

	rawDeadline := func(ctx context.Context, _ browser.WaitRequest) error {
		<-ctx.Done()
		return ctx.Err()
	}
	namedSelector := func(ctx context.Context, request browser.WaitRequest) error {
		<-ctx.Done()
		return fmt.Errorf(
			"selector %q: expected %s state: %w",
			request.Selector,
			request.State,
			browser.ErrSelectorNotFound,
		)
	}

	t.Run("expired wait returns raw deadline", func(t *testing.T) {
		harness := newCommandHarness()
		harness.deps.Browser = &contextWaitBrowser{fakeBrowser: harness.browser, outcome: rawDeadline}

		stdout, stderr, err := harness.execute(
			"--timeout", "50ms",
			"browser", "interact", "wait", selector, "--state", "visible",
		)
		assertNamedWaitFailure(t, stdout, stderr, err, selector, "visible")
	})

	t.Run("expired wait returns named selector error", func(t *testing.T) {
		harness := newCommandHarness()
		harness.deps.Browser = &contextWaitBrowser{fakeBrowser: harness.browser, outcome: namedSelector}

		stdout, stderr, err := harness.execute(
			"--timeout", "50ms",
			"browser", "interact", "wait", selector, "--state", "visible",
		)
		assertNamedWaitFailure(t, stdout, stderr, err, selector, "visible")
	})

	t.Run("explicit cancellation", func(t *testing.T) {
		harness := newCommandHarness()
		harness.deps.Browser = &contextWaitBrowser{fakeBrowser: harness.browser, outcome: rawDeadline}

		ctx, cancel := context.WithCancel(context.Background())
		cancel()

		stdout, stderr, err := executeCommandWithContext(
			ctx, t, harness.deps,
			"browser", "interact", "wait", selector, "--state", "visible",
		)
		if err == nil {
			t.Fatal("execute canceled browser interact wait error = nil, want context.Canceled")
		}
		if stdout != "" {
			t.Fatalf("stdout = %q, want empty stdout on canceled wait", stdout)
		}
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("error = %v, want context.Canceled preserved", err)
		}
		if errors.Is(err, browser.ErrSelectorNotFound) {
			t.Fatalf("error = %v, want no ErrSelectorNotFound on explicit cancellation", err)
		}

		document := decodeSingleJSONErrorDocument(t, stderr)
		if document.Error.Code == "selector_not_found" {
			t.Fatalf("error.code = %q, want cancellation not reported as selector_not_found", document.Error.Code)
		}
	})
}

func assertNamedWaitFailure(
	t *testing.T,
	stdout string,
	stderr string,
	err error,
	selector string,
	state string,
) {
	t.Helper()

	if err == nil {
		t.Fatal("execute browser interact wait error = nil, want selector_not_found")
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty stdout on wait failure", stdout)
	}
	if !errors.Is(err, browser.ErrSelectorNotFound) {
		t.Fatalf("error = %v, want ErrSelectorNotFound preserved", err)
	}
	if !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("error = %v, want context.DeadlineExceeded preserved", err)
	}
	if code := ExitCode(err); code != 1 {
		t.Fatalf("ExitCode(%v) = %d, want 1", err, code)
	}

	document := decodeSingleJSONErrorDocument(t, stderr)
	if document.Error.Code != "selector_not_found" {
		t.Fatalf("error.code = %q, want selector_not_found", document.Error.Code)
	}
	if !strings.Contains(document.Error.Message, selector) {
		t.Fatalf("error.message = %q, want selector %q named", document.Error.Message, selector)
	}
	if !strings.Contains(document.Error.Message, state) {
		t.Fatalf("error.message = %q, want expected state %s named", document.Error.Message, state)
	}
}

func executeCommandWithContext(
	ctx context.Context,
	t *testing.T,
	deps Dependencies,
	args ...string,
) (string, string, error) {
	t.Helper()

	var stdout bytes.Buffer
	var stderr bytes.Buffer

	cmd := NewRootCommand(deps)
	cmd.SetContext(ctx)
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs(args)
	err := cmd.Execute()
	return stdout.String(), stderr.String(), err
}
