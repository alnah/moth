package cli

import (
	"regexp"
	"strconv"
	"strings"
	"testing"
)

// browserAccessibilityArgs builds the accessibility command with an optional
// --max-depth value. A nil depth leaves the flag absent.
func browserAccessibilityArgs(maxDepth *int) []string {
	args := []string{"browser", "inspect", "accessibility", "--page", "page-2"}
	if maxDepth != nil {
		args = append(args, "--max-depth", strconv.Itoa(*maxDepth))
	}
	return args
}

func TestBrowserAccessibilityMaxDepthRejectsOutOfRangeBeforeBrowserCall(t *testing.T) {
	for _, depth := range []int{0, -1, -50, 101, 1000} {
		t.Run(strconv.Itoa(depth), func(t *testing.T) {
			harness := newCommandHarness()
			args := browserAccessibilityArgs(&depth)

			stdout, stderr, err := harness.execute(args...)
			document := assertInvalidArguments(t, stdout, stderr, err)
			assertMaxDepthRangeNamed(t, document.Error.Message)

			if got := harness.browser.axCalls; got != 0 {
				t.Fatalf("AccessibilityTree calls = %d, want 0 for rejected --max-depth %d", got, depth)
			}
		})
	}
}

func TestBrowserAccessibilityMaxDepthPropagatesAcceptedValues(t *testing.T) {
	for _, depth := range []int{1, 42, 100} {
		t.Run(strconv.Itoa(depth), func(t *testing.T) {
			harness := newCommandHarness()
			args := browserAccessibilityArgs(&depth)

			stdout, stderr, err := harness.execute(args...)
			if err != nil {
				t.Fatalf("execute %q: %v\nstderr: %s", strings.Join(args, " "), err, stderr)
			}
			assertJSONType(t, stdout, "browser_accessibility_tree")

			if got := harness.browser.axCalls; got != 1 {
				t.Fatalf("AccessibilityTree calls = %d, want 1 for accepted --max-depth %d", got, depth)
			}
			if got := harness.browser.ax.MaxDepth; got != depth {
				t.Fatalf("accessibility max depth = %d, want %d", got, depth)
			}
		})
	}
}

// TestBrowserAccessibilityWithoutMaxDepthKeepsFullTree characterizes the
// no-flag behavior: depth 0 still means the full tree.
func TestBrowserAccessibilityWithoutMaxDepthKeepsFullTree(t *testing.T) {
	harness := newCommandHarness()
	args := browserAccessibilityArgs(nil)

	stdout, stderr, err := harness.execute(args...)
	if err != nil {
		t.Fatalf("execute %q: %v\nstderr: %s", strings.Join(args, " "), err, stderr)
	}
	assertJSONType(t, stdout, "browser_accessibility_tree")

	if got := harness.browser.axCalls; got != 1 {
		t.Fatalf("AccessibilityTree calls = %d, want 1 without --max-depth", got)
	}
	if got := harness.browser.ax.MaxDepth; got != 0 {
		t.Fatalf("accessibility max depth = %d, want 0 without --max-depth", got)
	}
}

func TestBrowserAccessibilityMaxDepthHelpDocumentsInclusiveRange(t *testing.T) {
	harness := newCommandHarness()

	stdout, stderr, err := harness.execute("browser", "inspect", "accessibility", "--help")
	if err != nil {
		t.Fatalf("execute browser inspect accessibility --help: %v\nstderr: %s", err, stderr)
	}
	if stderr != "" {
		t.Fatalf("execute browser inspect accessibility --help stderr = %q, want empty stderr", stderr)
	}
	assertMaxDepthRangeNamed(t, helpFlagLine(t, stdout, "max-depth"))
}

// assertMaxDepthRangeNamed requires text to name the inclusive 1-100 range
// with both bounds as standalone integers.
func assertMaxDepthRangeNamed(t *testing.T, text string) {
	t.Helper()

	for _, bound := range []string{"1", "100"} {
		pattern := `(?:^|[^0-9])` + bound + `(?:[^0-9]|$)`
		if !regexp.MustCompile(pattern).MatchString(text) {
			t.Fatalf("text = %q, want it to name max-depth bound %s", text, bound)
		}
	}
}
