package cli

import (
	"encoding/json"
	"strings"
	"testing"
)

// observedDefaultTruncatedBytes is the truncation point reported by the
// default 64 KiB budget for the fixed test page. A raised budget must return
// more text than this.
const observedDefaultTruncatedBytes = 65229

// TestWebFetchHelpPublishesTextBudgetLimitsSection requires fetch help to
// expose the text budget under a Limits section, with its default, its flag,
// and its config key. The schema must publish the same flag.
func TestWebFetchHelpPublishesTextBudgetLimitsSection(t *testing.T) {
	stdout, stderr, err := executeRootCommand("web", "fetch", "--help")
	if err != nil {
		t.Fatalf("execute web fetch help: %v\nstderr: %s", err, stderr)
	}

	help := strings.ToLower(stdout)
	limits := readmeWindowAround(help, "limits:", 1200)
	if limits == "" {
		t.Fatalf("web fetch help has no Limits section:\n%s", stdout)
	}
	for _, want := range []string{"--max-text-bytes", "limits.max_text_bytes"} {
		if !strings.Contains(limits, want) {
			t.Errorf("web fetch Limits section does not document %q:\n%s", want, stdout)
		}
	}
	if !containsAny(limits, "65536", "64 kib", "64kib") {
		t.Errorf("web fetch Limits section does not document the default text budget:\n%s", stdout)
	}

	_, document := contractSchemaForRoot(t)
	var fetch *contractSchemaCommand
	for index := range document.Commands {
		if document.Commands[index].ID == "web.fetch" {
			fetch = &document.Commands[index]
			break
		}
	}
	if fetch == nil {
		t.Fatal("schema has no web.fetch command")
	}
	var flag *contractSchemaFlag
	for index := range fetch.Flags {
		if fetch.Flags[index].Name == "max-text-bytes" {
			flag = &fetch.Flags[index]
			break
		}
	}
	if flag == nil {
		t.Fatalf("schema web.fetch flags = %+v, want max-text-bytes", fetch.Flags)
	}
	if flag.Type != "int" {
		t.Fatalf("schema max-text-bytes type = %q, want int", flag.Type)
	}
}

// TestConfigMaxTextBytesControlsFetchBudget requires limits.max_text_bytes to
// replace the default text ceiling without a flag, and an explicit
// --max-text-bytes to win over the config value.
func TestConfigMaxTextBytesControlsFetchBudget(t *testing.T) {
	tests := []struct {
		name            string
		config          string
		args            []string
		wantBudget      int
		wantTruncated   bool
		wantAboveCutoff bool
	}{
		{
			name:            "config raises the budget",
			config:          `{"limits": {"max_text_bytes": 200000}}`,
			wantBudget:      200000,
			wantTruncated:   false,
			wantAboveCutoff: true,
		},
		{
			name:          "config lowers the budget",
			config:        `{"limits": {"max_text_bytes": 1000}}`,
			wantBudget:    1000,
			wantTruncated: true,
		},
		{
			name:            "flag raises the config budget",
			config:          `{"limits": {"max_text_bytes": 1000}}`,
			args:            []string{"--max-text-bytes", "200000"},
			wantBudget:      200000,
			wantTruncated:   false,
			wantAboveCutoff: true,
		},
		{
			name:          "flag lowers the config budget",
			config:        `{"limits": {"max_text_bytes": 200000}}`,
			args:          []string{"--max-text-bytes", "1000"},
			wantBudget:    1000,
			wantTruncated: true,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			harness := newMaxTextBytesHarness(t)
			configPath := writeCLIConfigFile(t, tt.config)
			args := append(
				[]string{"--config", configPath, "web", "fetch", "https://example.test/long"},
				tt.args...,
			)

			stdout, stderr, err := harness.execute(args...)
			if err != nil {
				t.Fatalf("execute web fetch error = %v, want success\nstderr: %s", err, stderr)
			}

			var document textBudgetPack
			if err := json.Unmarshal([]byte(stdout), &document); err != nil {
				t.Fatalf("decode content pack %q: %v", stdout, err)
			}
			if len(document.Items) != 1 {
				t.Fatalf("items len = %d, want 1", len(document.Items))
			}

			item := document.Items[0]
			if item.Metadata.TextBudgetBytes != tt.wantBudget {
				t.Fatalf(
					"metadata.text_budget_bytes = %d, want %d",
					item.Metadata.TextBudgetBytes,
					tt.wantBudget,
				)
			}
			if item.Truncated != tt.wantTruncated {
				t.Fatalf("item truncated = %t, want %t", item.Truncated, tt.wantTruncated)
			}
			if len(item.Text) > tt.wantBudget {
				t.Fatalf("item text bytes = %d, want at most %d", len(item.Text), tt.wantBudget)
			}
			if tt.wantAboveCutoff && len(item.Text) <= observedDefaultTruncatedBytes {
				t.Fatalf(
					"item text bytes = %d, want more than the %d-byte default cut",
					len(item.Text),
					observedDefaultTruncatedBytes,
				)
			}
		})
	}
}

// TestConfigMaxTextBytesPublishesMetadata requires a config budget to reach
// item metadata: the effective ceiling always, and the cut offset only when
// text was truncated.
func TestConfigMaxTextBytesPublishesMetadata(t *testing.T) {
	tests := []struct {
		name          string
		config        string
		wantBudget    int
		wantTruncated bool
	}{
		{
			name:          "lowered budget truncates",
			config:        `{"limits": {"max_text_bytes": 1000}}`,
			wantBudget:    1000,
			wantTruncated: true,
		},
		{
			name:          "raised budget keeps text intact",
			config:        `{"limits": {"max_text_bytes": 200000}}`,
			wantBudget:    200000,
			wantTruncated: false,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			harness := newMaxTextBytesHarness(t)
			configPath := writeCLIConfigFile(t, tt.config)

			stdout, stderr, err := harness.execute(
				"--config", configPath,
				"web", "fetch", "https://example.test/long",
			)
			if err != nil {
				t.Fatalf("execute web fetch error = %v, want success\nstderr: %s", err, stderr)
			}

			var document textBudgetPack
			if err := json.Unmarshal([]byte(stdout), &document); err != nil {
				t.Fatalf("decode content pack %q: %v", stdout, err)
			}
			if len(document.Items) != 1 {
				t.Fatalf("items len = %d, want 1", len(document.Items))
			}

			item := document.Items[0]
			if item.Metadata.TextBudgetBytes != tt.wantBudget {
				t.Fatalf(
					"metadata.text_budget_bytes = %d, want %d",
					item.Metadata.TextBudgetBytes,
					tt.wantBudget,
				)
			}
			if !tt.wantTruncated {
				if item.Metadata.TextTruncatedAt != 0 {
					t.Fatalf(
						"metadata.text_truncated_at = %d, want omitted without truncation",
						item.Metadata.TextTruncatedAt,
					)
				}
				return
			}
			if item.Metadata.TextTruncatedAt == 0 {
				t.Fatal("metadata.text_truncated_at = 0, want the cut offset")
			}
			if item.Metadata.TextTruncatedAt != len(item.Text) {
				t.Fatalf(
					"metadata.text_truncated_at = %d, want kept text byte length %d",
					item.Metadata.TextTruncatedAt,
					len(item.Text),
				)
			}
		})
	}
}

// TestConfigMaxTextBytesRejectsNonPositive requires zero and negative config
// budgets to fail as invalid arguments before any fetch.
func TestConfigMaxTextBytesRejectsNonPositive(t *testing.T) {
	for _, value := range []string{"0", "-1"} {
		t.Run(value, func(t *testing.T) {
			configPath := writeCLIConfigFile(
				t,
				`{"limits": {"max_text_bytes": `+value+`}}`,
			)
			harness := newMaxTextBytesHarness(t)

			stdout, stderr, err := harness.execute(
				"--config", configPath,
				"web", "fetch", "https://example.test/long",
			)
			if err == nil {
				t.Fatal("execute web fetch error = nil, want invalid arguments")
			}
			if stdout != "" {
				t.Fatalf("stdout = %q, want empty stdout for invalid arguments", stdout)
			}

			document := decodeSingleJSONErrorDocument(t, stderr)
			if document.Error.Code != "invalid_arguments" {
				t.Fatalf("error.code = %q, want invalid_arguments", document.Error.Code)
			}
			if !containsAny(document.Error.Message, "limits.max_text_bytes", "max-text-bytes") {
				t.Fatalf("error.message = %q, want it to name the text budget", document.Error.Message)
			}
			if !strings.Contains(document.Error.Message, "greater than 0") {
				t.Fatalf("error.message = %q, want it to state the positive bound", document.Error.Message)
			}
		})
	}
}

// TestHelpConfigDocumentsMaxTextBytes requires the config help topic to list
// the text budget key and its positive bound.
func TestHelpConfigDocumentsMaxTextBytes(t *testing.T) {
	stdout, stderr, err := executeRootCommand("help", "config")
	if err != nil {
		t.Fatalf("execute help config: %v\nstderr: %s", err, stderr)
	}

	lowered := strings.ToLower(stdout)
	section := readmeWindowAround(lowered, "limits.max_text_bytes", 400)
	if section == "" {
		t.Fatalf("help config does not document limits.max_text_bytes:\n%s", stdout)
	}
	if !containsAny(section, "greater than 0", "positive") {
		t.Errorf("help config does not state the positive bound of limits.max_text_bytes:\n%s", stdout)
	}
}

// TestReadmeDocumentsConfigTextBudget requires the README to document the
// config key next to the flag, with its default and positive bound.
func TestReadmeDocumentsConfigTextBudget(t *testing.T) {
	readme := readReadmeLowercase(t)

	section := readmeWindowAround(readme, "limits.max_text_bytes", 800)
	if section == "" {
		t.Fatal("README does not document limits.max_text_bytes")
	}
	if !containsAny(section, "config", "configuration") {
		t.Error("README does not present limits.max_text_bytes as a config key")
	}
	if !containsAny(section, "65536", "64 kib", "64kib") {
		t.Error("README does not state the default text budget")
	}
	if !containsAny(section, "greater than 0", "positive") {
		t.Error("README does not state the positive bound of the text budget")
	}
}
