package extract

import (
	"errors"
	"reflect"
	"strings"
	"testing"
)

func TestDecodeTrafilaturaOutputReturnsDecodedMap(t *testing.T) {
	raw := []byte(
		`{"text":"body","title":"Title","author":"Author","language":"en",` +
			`"count":3,"ok":true,"nested":{"key":"value"},"tags":["a","b"],"extra":null}`,
	)

	output, err := decodeTrafilaturaOutput(raw)
	if err != nil {
		t.Fatalf("decodeTrafilaturaOutput(valid) error = %v, want nil", err)
	}

	want := map[string]any{
		"text":     "body",
		"title":    "Title",
		"author":   "Author",
		"language": "en",
		"count":    float64(3),
		"ok":       true,
		"nested":   map[string]any{"key": "value"},
		"tags":     []any{"a", "b"},
		"extra":    nil,
	}
	if !reflect.DeepEqual(output, want) {
		t.Fatalf("decodeTrafilaturaOutput(valid) = %#v, want %#v", output, want)
	}
}

func TestDecodeTrafilaturaOutputAcceptsSurroundingWhitespace(t *testing.T) {
	output, err := decodeTrafilaturaOutput([]byte(" \n\t{\"text\":\"body\"}\r\n "))
	if err != nil {
		t.Fatalf("decodeTrafilaturaOutput(padded) error = %v, want nil", err)
	}
	if output["text"] != "body" {
		t.Fatalf("decodeTrafilaturaOutput(padded)[text] = %#v, want body", output["text"])
	}
}

func TestDecodeTrafilaturaOutputAcceptsEmptyObject(t *testing.T) {
	output, err := decodeTrafilaturaOutput([]byte(`{}`))
	if err != nil {
		t.Fatalf("decodeTrafilaturaOutput(empty object) error = %v, want nil", err)
	}
	if output == nil {
		t.Fatal("decodeTrafilaturaOutput(empty object) = nil, want non-nil empty map")
	}
	if len(output) != 0 {
		t.Fatalf("decodeTrafilaturaOutput(empty object) len = %d, want 0", len(output))
	}
}

func TestDecodeTrafilaturaOutputRejectsEmptyStdout(t *testing.T) {
	inputs := map[string][]byte{
		"nil":              nil,
		"empty":            []byte(""),
		"spaces":           []byte("   "),
		"newlines and tab": []byte("\n\t\r\n "),
	}

	for name, raw := range inputs {
		t.Run(name, func(t *testing.T) {
			output, err := decodeTrafilaturaOutput(raw)
			if !errors.Is(err, ErrInvalidOutput) {
				t.Fatalf("decodeTrafilaturaOutput(%s) error = %v, want ErrInvalidOutput", name, err)
			}
			if !strings.Contains(err.Error(), "empty stdout") {
				t.Fatalf("decodeTrafilaturaOutput(%s) error = %v, want empty stdout context", name, err)
			}
			if output != nil {
				t.Fatalf("decodeTrafilaturaOutput(%s) output = %#v, want nil", name, output)
			}
		})
	}
}

func TestDecodeTrafilaturaOutputRejectsInvalidJSON(t *testing.T) {
	inputs := map[string][]byte{
		"truncated":     []byte(`{"text":`),
		"trailing":      []byte(`{"text":"body"} trailing`),
		"array":         []byte(`["body"]`),
		"string":        []byte(`"body"`),
		"number":        []byte(`42`),
		"missing value": []byte(`{"text":}`),
	}

	for name, raw := range inputs {
		t.Run(name, func(t *testing.T) {
			output, err := decodeTrafilaturaOutput(raw)
			if !errors.Is(err, ErrInvalidOutput) {
				t.Fatalf("decodeTrafilaturaOutput(%s) error = %v, want ErrInvalidOutput", name, err)
			}
			if !strings.Contains(err.Error(), "decode trafilatura output") {
				t.Fatalf("decodeTrafilaturaOutput(%s) error = %v, want decode context", name, err)
			}
			if output != nil {
				t.Fatalf("decodeTrafilaturaOutput(%s) output = %#v, want nil", name, output)
			}
		})
	}
}

func TestDecodeTrafilaturaOutputCoercesInvalidUTF8(t *testing.T) {
	output, err := decodeTrafilaturaOutput([]byte("{\"text\":\"\xff\"}"))
	if err != nil {
		t.Fatalf("decodeTrafilaturaOutput(invalid utf8) error = %v, want nil", err)
	}
	if output["text"] != "\uFFFD" {
		t.Fatalf("decodeTrafilaturaOutput(invalid utf8)[text] = %#v, want replacement rune", output["text"])
	}
}

func TestDecodeTrafilaturaOutputMapsNullToErrEmpty(t *testing.T) {
	for name, raw := range map[string][]byte{
		"null":        []byte(`null`),
		"padded null": []byte(" \nnull\t"),
	} {
		t.Run(name, func(t *testing.T) {
			output, err := decodeTrafilaturaOutput(raw)
			if !errors.Is(err, ErrEmpty) {
				t.Fatalf("decodeTrafilaturaOutput(%s) error = %v, want ErrEmpty", name, err)
			}
			if !strings.Contains(err.Error(), "trafilatura returned null") {
				t.Fatalf("decodeTrafilaturaOutput(%s) error = %v, want null context", name, err)
			}
			if output != nil {
				t.Fatalf("decodeTrafilaturaOutput(%s) output = %#v, want nil", name, output)
			}
		})
	}
}

func TestBuildTrafilaturaResultMapsTextTitleAndMetadata(t *testing.T) {
	output := map[string]any{
		"text":     "body text",
		"title":    "Page title",
		"author":   "Author",
		"language": "fr",
		"count":    float64(2),
		"extra":    nil,
	}

	result, err := buildTrafilaturaResult(output)
	if err != nil {
		t.Fatalf("buildTrafilaturaResult(valid) error = %v, want nil", err)
	}
	if result.Text != "body text" {
		t.Fatalf("result.Text = %q, want body text", result.Text)
	}
	if result.Title != "Page title" {
		t.Fatalf("result.Title = %q, want Page title", result.Title)
	}
	if result.Links != nil {
		t.Fatalf("result.Links = %#v, want nil", result.Links)
	}
	wantMetadata := map[string]any{
		"author":   "Author",
		"language": "fr",
		"count":    float64(2),
		"extra":    nil,
	}
	if !reflect.DeepEqual(result.Metadata, wantMetadata) {
		t.Fatalf("result.Metadata = %#v, want %#v", result.Metadata, wantMetadata)
	}
}

func TestBuildTrafilaturaResultTreatsTitleAsOptional(t *testing.T) {
	cases := map[string]map[string]any{
		"missing title":    {"text": "body"},
		"non-string title": {"text": "body", "title": float64(7)},
		"null title":       {"text": "body", "title": nil},
		"empty title":      {"text": "body", "title": ""},
	}

	for name, output := range cases {
		t.Run(name, func(t *testing.T) {
			result, err := buildTrafilaturaResult(output)
			if err != nil {
				t.Fatalf("buildTrafilaturaResult(%s) error = %v, want nil", name, err)
			}
			if result.Text != "body" {
				t.Fatalf("result.Text = %q, want body", result.Text)
			}
			if result.Title != "" {
				t.Fatalf("result.Title = %q, want empty", result.Title)
			}
			if _, exists := result.Metadata["title"]; exists {
				t.Fatalf("result.Metadata contains title = %#v, want excluded", result.Metadata["title"])
			}
			if _, exists := result.Metadata["text"]; exists {
				t.Fatalf("result.Metadata contains text = %#v, want excluded", result.Metadata["text"])
			}
			if len(result.Metadata) != 0 {
				t.Fatalf("result.Metadata = %#v, want empty", result.Metadata)
			}
		})
	}
}

func TestBuildTrafilaturaResultCopiesMetadataMap(t *testing.T) {
	output := map[string]any{
		"text":   "body",
		"author": "Author",
	}

	result, err := buildTrafilaturaResult(output)
	if err != nil {
		t.Fatalf("buildTrafilaturaResult(copy) error = %v, want nil", err)
	}

	result.Metadata["author"] = "Changed"
	if output["author"] != "Author" {
		t.Fatalf("output[author] = %#v, want unchanged Author", output["author"])
	}
	output["injected"] = "later"
	if _, exists := result.Metadata["injected"]; exists {
		t.Fatalf("result.Metadata contains injected key = %#v, want isolated map", result.Metadata["injected"])
	}
}

func TestBuildTrafilaturaResultRejectsMissingText(t *testing.T) {
	cases := map[string]map[string]any{
		"nil output":    nil,
		"empty map":     {},
		"title only":    {"title": "Page title"},
		"metadata only": {"author": "Author"},
	}

	for name, output := range cases {
		t.Run(name, func(t *testing.T) {
			result, err := buildTrafilaturaResult(output)
			if !errors.Is(err, ErrEmpty) {
				t.Fatalf("buildTrafilaturaResult(%s) error = %v, want ErrEmpty", name, err)
			}
			if !strings.Contains(err.Error(), "missing text") {
				t.Fatalf("buildTrafilaturaResult(%s) error = %v, want missing text context", name, err)
			}
			if !reflect.DeepEqual(result, Result{}) {
				t.Fatalf("buildTrafilaturaResult(%s) result = %#v, want zero Result", name, result)
			}
		})
	}
}

func TestBuildTrafilaturaResultRejectsNonStringText(t *testing.T) {
	cases := map[string]map[string]any{
		"number": {"text": float64(1)},
		"bool":   {"text": true},
		"null":   {"text": nil},
		"object": {"text": map[string]any{"value": "body"}},
		"array":  {"text": []any{"body"}},
	}

	for name, output := range cases {
		t.Run(name, func(t *testing.T) {
			result, err := buildTrafilaturaResult(output)
			if !errors.Is(err, ErrInvalidOutput) {
				t.Fatalf("buildTrafilaturaResult(%s) error = %v, want ErrInvalidOutput", name, err)
			}
			if !strings.Contains(err.Error(), "text is not a string") {
				t.Fatalf("buildTrafilaturaResult(%s) error = %v, want non-string text context", name, err)
			}
			if !reflect.DeepEqual(result, Result{}) {
				t.Fatalf("buildTrafilaturaResult(%s) result = %#v, want zero Result", name, result)
			}
		})
	}
}

func TestBuildTrafilaturaResultRejectsBlankText(t *testing.T) {
	for name, text := range map[string]string{
		"empty":    "",
		"spaces":   "   ",
		"newlines": "\n\t\r\n",
	} {
		t.Run(name, func(t *testing.T) {
			result, err := buildTrafilaturaResult(map[string]any{"text": text})
			if !errors.Is(err, ErrEmpty) {
				t.Fatalf("buildTrafilaturaResult(%s) error = %v, want ErrEmpty", name, err)
			}
			if !strings.Contains(err.Error(), "empty text") {
				t.Fatalf("buildTrafilaturaResult(%s) error = %v, want empty text context", name, err)
			}
			if !reflect.DeepEqual(result, Result{}) {
				t.Fatalf("buildTrafilaturaResult(%s) result = %#v, want zero Result", name, result)
			}
		})
	}
}

func TestBuildTrafilaturaResultPreservesPaddedText(t *testing.T) {
	output := map[string]any{"text": "  body  "}

	result, err := buildTrafilaturaResult(output)
	if err != nil {
		t.Fatalf("buildTrafilaturaResult(padded text) error = %v, want nil", err)
	}
	if result.Text != "  body  " {
		t.Fatalf("result.Text = %q, want preserved padding", result.Text)
	}
}

func TestTrafilaturaOutputPipelineCharacterizesContract(t *testing.T) {
	output, err := decodeTrafilaturaOutput([]byte(
		`{"text":"body","title":"Title","author":"Author",` +
			`"source":"https://example.test"}`,
	))
	if err != nil {
		t.Fatalf("decodeTrafilaturaOutput(pipeline) error = %v, want nil", err)
	}

	result, err := buildTrafilaturaResult(output)
	if err != nil {
		t.Fatalf("buildTrafilaturaResult(pipeline) error = %v, want nil", err)
	}
	if result.Text != "body" || result.Title != "Title" {
		t.Fatalf("result = %#v, want text body and title Title", result)
	}
	wantMetadata := map[string]any{
		"author": "Author",
		"source": "https://example.test",
	}
	if !reflect.DeepEqual(result.Metadata, wantMetadata) {
		t.Fatalf("result.Metadata = %#v, want %#v", result.Metadata, wantMetadata)
	}
}
