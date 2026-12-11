package cli

import (
	"bytes"
	"strconv"
	"strings"
	"testing"
	"time"
)

// invalidGlobalLimitCase binds one out-of-range global limit value to the
// message fragments its rejection must carry.
type invalidGlobalLimitCase struct {
	name         string
	flag         string
	value        string
	messageParts []string
}

// invalidGlobalLimitCases covers every out-of-range global limit value:
// timeout must be non-negative, max-bytes must be greater than zero, retries
// must be non-negative, retry delays must be greater than zero.
func invalidGlobalLimitCases() []invalidGlobalLimitCase {
	return []invalidGlobalLimitCase{
		{name: "timeout negative", flag: "timeout", value: "-1s", messageParts: []string{"timeout", "0"}},
		{name: "timeout negative sub-second", flag: "timeout", value: "-500ms", messageParts: []string{"timeout", "0"}},
		{name: "max bytes zero", flag: "max-bytes", value: "0", messageParts: []string{"max-bytes", "0"}},
		{name: "max bytes negative", flag: "max-bytes", value: "-1", messageParts: []string{"max-bytes", "0"}},
		{name: "retries negative", flag: "retries", value: "-1", messageParts: []string{"retries", "0"}},
		{name: "retries deeply negative", flag: "retries", value: "-10", messageParts: []string{"retries", "0"}},
		{name: "retry base zero", flag: "retry-base", value: "0s", messageParts: []string{"retry-base", "0"}},
		{name: "retry base negative", flag: "retry-base", value: "-1s", messageParts: []string{"retry-base", "0"}},
		{name: "retry max zero", flag: "retry-max", value: "0s", messageParts: []string{"retry-max", "0"}},
		{name: "retry max negative", flag: "retry-max", value: "-1s", messageParts: []string{"retry-max", "0"}},
	}
}

// TestGlobalLimitFlagsRejectOutOfRangeValuesBeforeService requires every
// out-of-range global limit flag to fail as invalid arguments before the
// provider runs. The bound is 0 for non-negative constraints.
func TestGlobalLimitFlagsRejectOutOfRangeValuesBeforeService(t *testing.T) {
	for _, tt := range invalidGlobalLimitCases() {
		t.Run(tt.name, func(t *testing.T) {
			harness := newCommandHarness()

			stdout, stderr, err := harness.execute("--"+tt.flag, tt.value, "web", "search", "moth")
			assertGlobalLimitRejected(t, stdout, stderr, err, tt.messageParts...)

			if got := harness.webSearch.calls; got != 0 {
				t.Fatalf("provider calls = %d, want 0 for rejected --%s %s", got, tt.flag, tt.value)
			}
		})
	}
}

// TestTimeoutFlagRejectsNegativeAndZeroDisablesDeadline pins both ends of the
// timeout contract: negative values are invalid arguments, zero disables the
// command deadline.
func TestTimeoutFlagRejectsNegativeAndZeroDisablesDeadline(t *testing.T) {
	for _, value := range []string{"-1s", "-500ms"} {
		t.Run("rejects "+value, func(t *testing.T) {
			harness := newCommandHarness()

			stdout, stderr, err := harness.execute("--timeout", value, "web", "search", "moth")
			assertGlobalLimitRejected(t, stdout, stderr, err, "timeout", "0")

			if got := harness.webSearch.calls; got != 0 {
				t.Fatalf("provider calls = %d, want 0 for rejected --timeout %s", got, value)
			}
		})
	}

	t.Run("zero disables the deadline", func(t *testing.T) {
		harness := newCommandHarness()

		stdout, stderr, err := harness.execute("--timeout", "0s", "web", "search", "moth")
		if err != nil {
			t.Fatalf("execute --timeout 0s: %v\nstderr: %s", err, stderr)
		}
		assertContentPackJSON(t, stdout)

		if harness.webSearch.hadDeadline {
			t.Fatalf("--timeout 0s created a context deadline, want no timeout")
		}
	})
}

// TestMaxBytesFlagRequiresPositiveValue rejects zero and negative max-bytes,
// with no unlimited mode, and propagates valid values unchanged.
func TestMaxBytesFlagRequiresPositiveValue(t *testing.T) {
	for _, value := range []string{"0", "-1", "-4096"} {
		t.Run("rejects "+value, func(t *testing.T) {
			harness := newCommandHarness()

			stdout, stderr, err := harness.execute("--max-bytes", value, "web", "fetch", "https://example.test")
			assertGlobalLimitRejected(t, stdout, stderr, err, "max-bytes", "0")

			if got := harness.webFetch.request.MaxBytes; got != 0 {
				t.Fatalf("fetch max bytes = %d, want the rejected value not to reach the service", got)
			}
		})
	}

	for _, value := range []string{"1", "8192"} {
		t.Run("accepts "+value, func(t *testing.T) {
			want, err := strconv.ParseInt(value, 10, 64)
			if err != nil {
				t.Fatalf("parse fixture %q: %v", value, err)
			}

			harness := newCommandHarness()
			stdout, stderr, err := harness.execute("--max-bytes", value, "web", "fetch", "https://example.test")
			if err != nil {
				t.Fatalf("execute --max-bytes %s: %v\nstderr: %s", value, err, stderr)
			}
			assertContentPackJSON(t, stdout)

			if got := harness.webFetch.request.MaxBytes; got != want {
				t.Fatalf("fetch max bytes = %d, want %d", got, want)
			}
		})
	}
}

// TestRetriesFlagRejectsNegative rejects negative retry counts and propagates
// a valid count to the default dependency assembly.
func TestRetriesFlagRejectsNegative(t *testing.T) {
	for _, value := range []string{"-1", "-10"} {
		t.Run("rejects "+value, func(t *testing.T) {
			harness := newCommandHarness()

			stdout, stderr, err := harness.execute("--retries", value, "web", "search", "moth")
			assertGlobalLimitRejected(t, stdout, stderr, err, "retries", "0")

			if got := harness.webSearch.calls; got != 0 {
				t.Fatalf("provider calls = %d, want 0 for rejected --retries %s", got, value)
			}
		})
	}

	t.Run("accepts zero", func(t *testing.T) {
		harness := newCommandHarness()

		stdout, stderr, err := harness.execute("--retries", "0", "web", "search", "moth")
		if err != nil {
			t.Fatalf("execute --retries 0: %v\nstderr: %s", err, stderr)
		}
		assertContentPackJSON(t, stdout)
	})

	t.Run("propagates a positive count", func(t *testing.T) {
		_, stderr, err, options, factoryCalled := executeWithRecordedDependencyFactory(
			t,
			"--retries", "3",
			"tools", "check",
		)
		if err != nil {
			t.Fatalf("execute --retries 3: %v\nstderr: %s", err, stderr)
		}
		if !factoryCalled {
			t.Fatal("default dependency factory was not called")
		}
		if got := options.Limits.Retries; got != 3 {
			t.Fatalf("default dependency retries = %d, want 3", got)
		}
	})
}

// TestRetryDelayFlagsRequirePositiveValues rejects zero and negative retry
// delays and propagates valid delays unchanged.
func TestRetryDelayFlagsRequirePositiveValues(t *testing.T) {
	for _, tt := range []struct {
		name  string
		flag  string
		value string
	}{
		{name: "retry base zero", flag: "retry-base", value: "0s"},
		{name: "retry base negative", flag: "retry-base", value: "-1s"},
		{name: "retry max zero", flag: "retry-max", value: "0s"},
		{name: "retry max negative", flag: "retry-max", value: "-1s"},
	} {
		t.Run(tt.name, func(t *testing.T) {
			harness := newCommandHarness()

			stdout, stderr, err := harness.execute("--"+tt.flag, tt.value, "web", "search", "moth")
			assertGlobalLimitRejected(t, stdout, stderr, err, tt.flag, "0")

			if got := harness.webSearch.calls; got != 0 {
				t.Fatalf("provider calls = %d, want 0 for rejected --%s %s", got, tt.flag, tt.value)
			}
		})
	}

	t.Run("propagates valid delays", func(t *testing.T) {
		_, stderr, err, options, factoryCalled := executeWithRecordedDependencyFactory(
			t,
			"--retry-base", "250ms",
			"--retry-max", "2s",
			"tools", "check",
		)
		if err != nil {
			t.Fatalf("execute valid retry delays: %v\nstderr: %s", err, stderr)
		}
		if !factoryCalled {
			t.Fatal("default dependency factory was not called")
		}
		if got := options.Limits.RetryBase; got != 250*time.Millisecond {
			t.Fatalf("default dependency retry base = %v, want 250ms", got)
		}
		if got := options.Limits.RetryMax; got != 2*time.Second {
			t.Fatalf("default dependency retry max = %v, want 2s", got)
		}
	})
}

// TestRetryBaseMustNotExceedRetryMax rejects an inverted retry window and
// accepts equal bounds, which is the inclusive boundary.
func TestRetryBaseMustNotExceedRetryMax(t *testing.T) {
	t.Run("rejects inverted window", func(t *testing.T) {
		harness := newCommandHarness()

		stdout, stderr, err := harness.execute(
			"--retry-base", "2s",
			"--retry-max", "1s",
			"web", "search", "moth",
		)
		assertGlobalLimitRejected(t, stdout, stderr, err, "retry-base", "retry-max")

		if got := harness.webSearch.calls; got != 0 {
			t.Fatalf("provider calls = %d, want 0 for an inverted retry window", got)
		}
	})

	t.Run("accepts equal bounds", func(t *testing.T) {
		harness := newCommandHarness()

		stdout, stderr, err := harness.execute(
			"--retry-base", "1s",
			"--retry-max", "1s",
			"web", "search", "moth",
		)
		if err != nil {
			t.Fatalf("execute equal retry bounds: %v\nstderr: %s", err, stderr)
		}
		assertContentPackJSON(t, stdout)
	})
}

// TestConfigGlobalLimitsValidatedAfterMerge requires the merged configuration
// and flags to be validated before any service is built, so a config file
// cannot smuggle an out-of-range limit past the flag validation.
func TestConfigGlobalLimitsValidatedAfterMerge(t *testing.T) {
	for _, tt := range []struct {
		name         string
		config       string
		messageParts []string
	}{
		{
			name:         "zero max bytes",
			config:       `{"limits": {"max_bytes": 0}}`,
			messageParts: []string{"max-bytes", "0"},
		},
		{
			name:         "zero retry base",
			config:       `{"limits": {"retry_base": "0s"}}`,
			messageParts: []string{"retry-base", "0"},
		},
		{
			name:         "zero retry max",
			config:       `{"limits": {"retry_max": "0s"}}`,
			messageParts: []string{"retry-max", "0"},
		},
		{
			name:         "inverted retry window",
			config:       `{"limits": {"retry_base": "2s", "retry_max": "1s"}}`,
			messageParts: []string{"retry-base", "retry-max"},
		},
	} {
		t.Run(tt.name, func(t *testing.T) {
			configPath := writeCLIConfigFile(t, tt.config)
			harness := newCommandHarness()

			stdout, stderr, err := harness.execute("--config", configPath, "web", "search", "moth")
			assertGlobalLimitRejected(t, stdout, stderr, err, tt.messageParts...)

			if got := harness.webSearch.calls; got != 0 {
				t.Fatalf("provider calls = %d, want 0 for invalid config limits", got)
			}
		})
	}

	t.Run("flag overrides an invalid config value", func(t *testing.T) {
		configPath := writeCLIConfigFile(t, `{"limits": {"max_bytes": 0}}`)
		harness := newCommandHarness()

		stdout, stderr, err := harness.execute(
			"--config", configPath,
			"--max-bytes", "8192",
			"web", "fetch", "https://example.test",
		)
		if err != nil {
			t.Fatalf("execute flag override: %v\nstderr: %s", err, stderr)
		}
		assertContentPackJSON(t, stdout)

		if got := harness.webFetch.request.MaxBytes; got != 8192 {
			t.Fatalf("fetch max bytes = %d, want flag value 8192", got)
		}
	})

	t.Run("config timeout zero disables the deadline", func(t *testing.T) {
		configPath := writeCLIConfigFile(t, `{"limits": {"timeout": "0s"}}`)
		harness := newCommandHarness()

		stdout, stderr, err := harness.execute("--config", configPath, "web", "search", "moth")
		if err != nil {
			t.Fatalf("execute config timeout 0s: %v\nstderr: %s", err, stderr)
		}
		assertContentPackJSON(t, stdout)

		if harness.webSearch.hadDeadline {
			t.Fatal("config timeout 0s created a context deadline, want no timeout")
		}
	})
}

// globalLimitDocExpectation pins the semantics each global limit help text and
// schema description must document.
type globalLimitDocExpectation struct {
	flag     string
	keywords []string
	bound    string
}

// positiveDurationKeywords are the accepted wordings for a strict positive bound.
func positiveDurationKeywords() []string {
	return []string{"greater than 0", "positive", "must be > 0", "at least 1"}
}

// TestGlobalLimitFlagsDocumentBoundsInHelpAndSchema requires root help, root
// flag usage, and schema descriptions to state every bound, including that
// --timeout 0 disables the timeout.
func TestGlobalLimitFlagsDocumentBoundsInHelpAndSchema(t *testing.T) {
	expectations := []globalLimitDocExpectation{
		{
			flag:     "timeout",
			keywords: []string{"no timeout", "disable", "unlimited"},
			bound:    "0",
		},
		{
			flag:     "max-bytes",
			keywords: positiveDurationKeywords(),
			bound:    "0",
		},
		{
			flag:     "retries",
			keywords: []string{"non-negative", "not negative", ">= 0", "at least 0"},
			bound:    "0",
		},
		{
			flag:     "retry-base",
			keywords: positiveDurationKeywords(),
			bound:    "0",
		},
		{
			flag:     "retry-max",
			keywords: positiveDurationKeywords(),
			bound:    "0",
		},
	}

	root, document := contractSchemaForRoot(t)

	stdout, stderr, err := executeRootCommand("--help")
	if err != nil {
		t.Fatalf("execute --help: %v\nstderr: %s", err, stderr)
	}
	if stderr != "" {
		t.Fatalf("execute --help stderr = %q, want empty stderr", stderr)
	}

	for _, expectation := range expectations {
		flag := root.PersistentFlags().Lookup(expectation.flag)
		if flag == nil {
			t.Fatalf("root persistent flags have no --%s", expectation.flag)
		}
		assertGlobalLimitDocumented(t, "--"+expectation.flag+" usage", flag.Usage, expectation)

		schemaFlag, found := findSchemaGlobalFlag(document.GlobalFlags, expectation.flag)
		if !found {
			t.Fatalf("schema global_flags missing %q: %+v", expectation.flag, document.GlobalFlags)
		}
		assertGlobalLimitDocumented(t, "schema --"+expectation.flag, schemaFlag.Description, expectation)

		line := helpFlagLine(t, stdout, expectation.flag)
		assertGlobalLimitDocumented(t, "rendered --help --"+expectation.flag, line, expectation)
	}
}

// TestGlobalLimitFlagsDocumentRetryOrdering requires help and schema to state
// that the retry base must not exceed the retry maximum.
func TestGlobalLimitFlagsDocumentRetryOrdering(t *testing.T) {
	root, document := contractSchemaForRoot(t)

	texts := make([]string, 0, 4)
	for _, name := range []string{"retry-base", "retry-max"} {
		flag := root.PersistentFlags().Lookup(name)
		if flag == nil {
			t.Fatalf("root persistent flags have no --%s", name)
		}
		texts = append(texts, flag.Usage)

		schemaFlag, found := findSchemaGlobalFlag(document.GlobalFlags, name)
		if !found {
			t.Fatalf("schema global_flags missing %q", name)
		}
		texts = append(texts, schemaFlag.Description)
	}

	for _, text := range texts {
		lowered := strings.ToLower(text)
		if strings.Contains(lowered, "retry-base") && strings.Contains(lowered, "retry-max") {
			return
		}
	}
	t.Fatalf("retry delay documentation = %q, want it to name retry-base and retry-max", texts)
}

// assertGlobalLimitRejected checks the stable invalid-arguments contract for a
// rejected global limit and returns the decoded error document.
func assertGlobalLimitRejected(
	t *testing.T,
	stdout string,
	stderr string,
	err error,
	messageParts ...string,
) cliErrorJSON {
	t.Helper()

	if err == nil {
		t.Fatalf("execute with invalid global limit: error = nil, want invalid arguments")
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty stdout for invalid arguments", stdout)
	}
	if got := ExitCode(err); got != exitInvalidArgument {
		t.Fatalf("exit code = %d, want %d for invalid arguments", got, exitInvalidArgument)
	}

	document := decodeSingleJSONErrorDocument(t, stderr)
	if document.Type != "error" {
		t.Fatalf("type = %q, want error", document.Type)
	}
	if document.Error.Code != codeInvalidArguments {
		t.Fatalf("error.code = %q, want %s", document.Error.Code, codeInvalidArguments)
	}
	for _, part := range messageParts {
		if !strings.Contains(document.Error.Message, part) {
			t.Fatalf("error.message = %q, want it to contain %q", document.Error.Message, part)
		}
	}
	if len(document.Warnings) != 0 {
		t.Fatalf("warnings = %#v, want empty array", document.Warnings)
	}
	return document
}

// assertGlobalLimitDocumented requires one documentation text to state the
// bound and one accepted semantics wording.
func assertGlobalLimitDocumented(
	t *testing.T,
	label string,
	text string,
	expectation globalLimitDocExpectation,
) {
	t.Helper()

	lowered := strings.ToLower(text)
	if !strings.Contains(lowered, expectation.bound) {
		t.Fatalf("%s = %q, want it to document bound %q", label, text, expectation.bound)
	}
	for _, keyword := range expectation.keywords {
		if strings.Contains(lowered, keyword) {
			return
		}
	}
	t.Fatalf("%s = %q, want one of %q", label, text, expectation.keywords)
}

// executeWithRecordedDependencyFactory runs args against a root command without
// prebuilt dependencies and records the options handed to the dependency factory.
func executeWithRecordedDependencyFactory(
	t *testing.T,
	args ...string,
) (string, string, error, defaultDependencyOptions, bool) {
	t.Helper()

	var got defaultDependencyOptions
	factoryCalled := false
	previousFactory := defaultDependencyFactory
	defaultDependencyFactory = func(options defaultDependencyOptions) defaultDependencySet {
		factoryCalled = true
		got = options
		return defaultDependencySet{Dependencies: defaultTestDependencies()}
	}
	t.Cleanup(func() { defaultDependencyFactory = previousFactory })

	var stdout bytes.Buffer
	var stderr bytes.Buffer
	cmd := NewRootCommand(Dependencies{})
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs(args)

	err := cmd.Execute()
	return stdout.String(), stderr.String(), err, got, factoryCalled
}
