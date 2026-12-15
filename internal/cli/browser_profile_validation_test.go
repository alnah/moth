package cli

import (
	"context"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/alnah/skixx/internal/browser"
)

// profileCommandProbe binds one profile-aware browser command to the fake
// field that receives the profile on an accepted call.
type profileCommandProbe struct {
	name  string
	args  []string
	field func(*fakeBrowser) string
}

// profileCommandProbes covers every browser command that currently exposes
// --profile. Interact and capture commands do not expose it.
func profileCommandProbes() []profileCommandProbe {
	return []profileCommandProbe{
		{
			name:  "session start",
			args:  []string{"browser", "session", "start", "--scope", "local"},
			field: func(fake *fakeBrowser) string { return fake.start.Profile },
		},
		{
			name:  "session stop",
			args:  []string{"browser", "session", "stop", "--scope", "local", "--yes"},
			field: func(fake *fakeBrowser) string { return fake.stop.Profile },
		},
		{
			name:  "session status",
			args:  []string{"browser", "session", "status", "--scope", "local"},
			field: func(fake *fakeBrowser) string { return fake.status.Profile },
		},
		{
			name:  "page open",
			args:  []string{"browser", "page", "open", "https://example.test"},
			field: func(fake *fakeBrowser) string { return fake.open.ProfileName },
		},
		{
			name:  "page list",
			args:  []string{"browser", "page", "list"},
			field: func(fake *fakeBrowser) string { return fake.pages.ProfileName },
		},
		{
			name:  "page select",
			args:  []string{"browser", "page", "select", "page-1"},
			field: func(fake *fakeBrowser) string { return fake.page.ProfileName },
		},
		{
			name:  "page close",
			args:  []string{"browser", "page", "close", "page-1", "--yes"},
			field: func(fake *fakeBrowser) string { return fake.closePage.ProfileName },
		},
		{
			name:  "inspect accessibility",
			args:  []string{"browser", "inspect", "accessibility", "--page", "page-1"},
			field: func(fake *fakeBrowser) string { return fake.ax.ProfileName },
		},
		{
			name:  "inspect challenge",
			args:  []string{"browser", "inspect", "challenge", "--page", "page-1"},
			field: func(fake *fakeBrowser) string { return fake.challenge.ProfileName },
		},
		{
			name:  "maintenance prune",
			args:  []string{"browser", "maintenance", "prune", "--yes"},
			field: func(fake *fakeBrowser) string { return fake.pruneOptions.Profile },
		},
		{
			name:  "maintenance reap",
			args:  []string{"browser", "maintenance", "reap", "--yes"},
			field: func(fake *fakeBrowser) string { return fake.reapOptions.Profile },
		},
	}
}

// invalidProfileNameCase describes one rejected profile name and the rule
// fragment its error message must name.
type invalidProfileNameCase struct {
	name       string
	value      string
	ruleTokens []string
	checkValue bool
}

// invalidProfileNameCases covers the contract: 1-64 ASCII letters, digits,
// dot, hyphen, underscore; no separators, spaces, control characters, hidden
// names, "." or "..", and no explicit empty value.
func invalidProfileNameCases() []invalidProfileNameCase {
	charsetRule := []string{"character", "letters", "allowed", "permitted", "not contain"}
	lengthRule := []string{"64", "length", "at most"}

	return []invalidProfileNameCase{
		{
			name:       "explicit empty",
			value:      "",
			ruleTokens: []string{"empty", "1", "64", "length"},
		},
		{name: "dot", value: ".", checkValue: true},
		{name: "dot dot", value: "..", checkValue: true},
		{
			name:       "leading dot",
			value:      ".hidden",
			checkValue: true,
			ruleTokens: []string{"start", "begin", "leading"},
		},
		{name: "parent traversal", value: "../etc", checkValue: true, ruleTokens: charsetRule},
		{name: "nested slash", value: "a/b", checkValue: true, ruleTokens: charsetRule},
		{name: "backslash", value: `a\b`, checkValue: true, ruleTokens: charsetRule},
		{name: "space", value: "a b", checkValue: true, ruleTokens: charsetRule},
		{name: "tab", value: "a\tb", checkValue: true, ruleTokens: charsetRule},
		{name: "newline", value: "a\nb", checkValue: true, ruleTokens: charsetRule},
		{name: "nul", value: "a\x00b", checkValue: true, ruleTokens: charsetRule},
		{name: "colon", value: "a:b", checkValue: true, ruleTokens: charsetRule},
		{
			name:       "too long",
			value:      strings.Repeat("a", 65),
			checkValue: true,
			ruleTokens: lengthRule,
		},
	}
}

func TestBrowserProfileRejectsInvalidNamesBeforeBrowserCall(t *testing.T) {
	for _, probe := range profileCommandProbes() {
		for _, invalid := range invalidProfileNameCases() {
			t.Run(probe.name+"/"+invalid.name, func(t *testing.T) {
				assertProfileRejected(t, probe, "--profile="+invalid.value, invalid)
			})
		}
	}
}

// TestBrowserProfileRejectsInvalidNamesBeforeApproval pins that a caller
// mistake wins over the approval gate on destructive commands.
func TestBrowserProfileRejectsInvalidNamesBeforeApproval(t *testing.T) {
	probes := []profileCommandProbe{
		{
			name: "session stop",
			args: []string{"browser", "session", "stop", "--scope", "local"},
		},
		{
			name: "page close",
			args: []string{"browser", "page", "close", "page-1"},
		},
		{
			name: "maintenance prune",
			args: []string{"browser", "maintenance", "prune"},
		},
		{
			name: "maintenance reap",
			args: []string{"browser", "maintenance", "reap"},
		},
	}

	for _, probe := range probes {
		for _, invalid := range invalidProfileNameCases() {
			t.Run(probe.name+"/"+invalid.name, func(t *testing.T) {
				assertProfileRejected(t, probe, "--profile="+invalid.value, invalid)
			})
		}
	}
}

// TestBrowserProfileRejectsInvalidNamesOnDryRun pins that dry runs still
// reject a caller mistake even though they skip browser work.
func TestBrowserProfileRejectsInvalidNamesOnDryRun(t *testing.T) {
	probes := []profileCommandProbe{
		{
			name: "session stop dry run",
			args: []string{"browser", "session", "stop", "--scope", "local", "--dry-run"},
		},
		{
			name: "page close dry run",
			args: []string{"browser", "page", "close", "page-1", "--dry-run"},
		},
		{
			name: "maintenance prune dry run",
			args: []string{"browser", "maintenance", "prune", "--dry-run"},
		},
		{
			name: "maintenance reap dry run",
			args: []string{"browser", "maintenance", "reap", "--dry-run"},
		},
	}

	for _, probe := range probes {
		for _, invalid := range invalidProfileNameCases() {
			t.Run(probe.name+"/"+invalid.name, func(t *testing.T) {
				assertProfileRejected(t, probe, "--profile="+invalid.value, invalid)
			})
		}
	}
}

// TestBrowserProfileAcceptsAllowedNamesAndRejectsSixtyFive pins the allowed
// alphabet and both sides of the 1-64 bound. The 65 character case is the RED
// assertion until local validation exists.
func TestBrowserProfileAcceptsAllowedNamesAndRejectsSixtyFive(t *testing.T) {
	probe := profileCommandProbes()[0]

	allowedNames := []struct {
		label string
		value string
	}{
		{label: "single letter", value: "a"},
		{label: "lowercase", value: "research"},
		{label: "dot hyphen underscore", value: "team_a.b-2"},
		{label: "uppercase and digit", value: "A1"},
		{label: "max length", value: strings.Repeat("a", 64)},
	}
	for _, allowed := range allowedNames {
		t.Run("allowed/"+allowed.label, func(t *testing.T) {
			harness, recorder, stdout, stderr, err := runProfileCommand(
				t,
				probe,
				"--profile="+allowed.value,
			)
			if err != nil {
				t.Fatalf(
					"execute with allowed profile %q: %v\nstderr: %s",
					allowed.value,
					err,
					stderr,
				)
			}
			assertJSONType(t, stdout, "browser_status")
			if recorder.calls != 1 {
				t.Fatalf(
					"BrowserService calls = %d, want 1 for allowed profile %q",
					recorder.calls,
					allowed.value,
				)
			}
			if got := probe.field(harness.browser); got != allowed.value {
				t.Fatalf("browser request profile = %q, want %q", got, allowed.value)
			}
		})
	}

	overName := strings.Repeat("a", 65)
	t.Run("rejected/sixty five characters", func(t *testing.T) {
		_, recorder, stdout, stderr, err := runProfileCommand(
			t,
			probe,
			"--profile="+overName,
		)

		document := assertInvalidArguments(t, stdout, stderr, err)
		assertProfileRuleNamed(t, document.Error.Message, invalidProfileNameCase{
			value:      overName,
			checkValue: true,
			ruleTokens: []string{"64", "length", "at most"},
		})

		if recorder.calls != 0 {
			t.Fatalf(
				"BrowserService calls = %d, want 0 for rejected 65 character profile",
				recorder.calls,
			)
		}
	})
}

// assertProfileRejected requires invalid_arguments with a rule-naming message
// and proves the browser service was never called.
func assertProfileRejected(
	t *testing.T,
	probe profileCommandProbe,
	profileArg string,
	invalid invalidProfileNameCase,
) {
	t.Helper()

	_, recorder, stdout, stderr, err := runProfileCommand(t, probe, profileArg)

	if recorder.calls != 0 {
		t.Fatalf(
			"BrowserService calls = %d, want 0 for rejected --profile %q",
			recorder.calls,
			invalid.value,
		)
	}

	document := assertInvalidArguments(t, stdout, stderr, err)
	assertProfileRuleNamed(t, document.Error.Message, invalid)
}

// runProfileCommand executes one probe with an optional --profile argument and
// returns a recorder that counts every browser service call.
func runProfileCommand(
	t *testing.T,
	probe profileCommandProbe,
	profileArg string,
) (*commandHarness, *profileCallRecorder, string, string, error) {
	t.Helper()

	harness := newCommandHarness()
	recorder := &profileCallRecorder{BrowserService: harness.browser}
	harness.deps.Browser = recorder

	args := slices.Clone(probe.args)
	if profileArg != "" {
		args = append(args, profileArg)
	}

	stdout, stderr, err := harness.execute(args...)
	return harness, recorder, stdout, stderr, err
}

// assertProfileRuleNamed requires the error message to name the profile flag,
// the rejected value when printable, and at least one rule token.
func assertProfileRuleNamed(t *testing.T, message string, invalid invalidProfileNameCase) {
	t.Helper()

	lowerMessage := strings.ToLower(message)
	if !strings.Contains(lowerMessage, "profile") {
		t.Fatalf("error.message = %q, want it to name the profile flag", message)
	}
	if invalid.checkValue && !profileValueNamed(message, invalid.value) {
		t.Fatalf(
			"error.message = %q, want it to name rejected value %q",
			message,
			invalid.value,
		)
	}
	if len(invalid.ruleTokens) == 0 {
		return
	}
	for _, token := range invalid.ruleTokens {
		if strings.Contains(lowerMessage, token) {
			return
		}
	}
	t.Fatalf(
		"error.message = %q, want it to name one of the rules %v",
		message,
		invalid.ruleTokens,
	)
}

// profileValueNamed reports whether the message shows the value raw or quoted
// with Go escaping, so control characters stay assertable.
func profileValueNamed(message string, value string) bool {
	lowerMessage := strings.ToLower(message)
	if strings.Contains(lowerMessage, strings.ToLower(value)) {
		return true
	}
	return strings.Contains(lowerMessage, strings.ToLower(strconv.Quote(value)))
}

// profileCallRecorder counts browser service calls made by one command. The
// embedded interface supplies every method the probe does not exercise.
type profileCallRecorder struct {
	BrowserService
	calls int
}

func (rec *profileCallRecorder) Start(
	ctx context.Context,
	request browser.StartRequest,
) (browser.BrowserStatus, error) {
	rec.calls++
	return rec.BrowserService.Start(ctx, request)
}

func (rec *profileCallRecorder) Stop(
	ctx context.Context,
	request browser.StopRequest,
) (browser.BrowserStatus, error) {
	rec.calls++
	return rec.BrowserService.Stop(ctx, request)
}

func (rec *profileCallRecorder) Status(
	ctx context.Context,
	request browser.StatusRequest,
) (browser.BrowserStatus, error) {
	rec.calls++
	return rec.BrowserService.Status(ctx, request)
}

func (rec *profileCallRecorder) Prune(
	ctx context.Context,
	request browser.MaintenanceOptions,
) (browser.ReapReport, error) {
	rec.calls++
	return rec.BrowserService.Prune(ctx, request)
}

func (rec *profileCallRecorder) ReapAll(
	ctx context.Context,
	request browser.ReapOptions,
) (browser.ReapReport, error) {
	rec.calls++
	return rec.BrowserService.ReapAll(ctx, request)
}

func (rec *profileCallRecorder) OpenPage(
	ctx context.Context,
	request browser.OpenPageRequest,
) (browser.PageInfo, error) {
	rec.calls++
	return rec.BrowserService.OpenPage(ctx, request)
}

func (rec *profileCallRecorder) ListPages(
	ctx context.Context,
	request browser.SessionRequest,
) ([]browser.PageInfo, error) {
	rec.calls++
	return rec.BrowserService.ListPages(ctx, request)
}

func (rec *profileCallRecorder) SwitchPage(
	ctx context.Context,
	request browser.PageSelection,
) (browser.PageInfo, error) {
	rec.calls++
	return rec.BrowserService.SwitchPage(ctx, request)
}

func (rec *profileCallRecorder) ClosePage(
	ctx context.Context,
	request browser.PageSelection,
) error {
	rec.calls++
	return rec.BrowserService.ClosePage(ctx, request)
}

func (rec *profileCallRecorder) AccessibilityTree(
	ctx context.Context,
	request browser.AccessibilityRequest,
) (browser.AccessibilityTree, error) {
	rec.calls++
	return rec.BrowserService.AccessibilityTree(ctx, request)
}

func (rec *profileCallRecorder) DetectManualChallenge(
	ctx context.Context,
	request browser.ManualChallengeRequest,
) (browser.ManualChallengeResult, error) {
	rec.calls++
	return rec.BrowserService.DetectManualChallenge(ctx, request)
}
