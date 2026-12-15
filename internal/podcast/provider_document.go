package podcast

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/alnah/skixx/internal/limits"
)

// Bounds for Podcast Index response bodies. documentBodyMax reuses the root
// download bound; statusBodyMax keeps only a short excerpt for error messages.
const (
	documentBodyMax = limits.DefaultMaxBytes
	statusBodyMax   = 4096
)

// errDocumentDecode marks response bodies that cannot be decoded into the
// requested Podcast Index response. Wrapping it keeps the JSON cause out of
// messages so raw body fragments never leak.
var errDocumentDecode = errors.New("invalid JSON document")

// errorDocument is the Podcast Index status envelope. It is read before the
// typed response so a 200 carrying an error becomes a provider error.
type errorDocument struct {
	Status json.RawMessage `json:"status"`
	Error  string          `json:"error"`
}

// readBounded reads at most maxBytes from body and reports whether more bytes
// were available. Read failures return the bytes read so far.
func readBounded(body io.Reader, maxBytes int64) ([]byte, bool, error) {
	document, err := io.ReadAll(io.LimitReader(body, maxBytes+1))
	if err != nil {
		return document, false, err
	}
	if int64(len(document)) > maxBytes {
		return document[:maxBytes], true, nil
	}

	return document, false, nil
}

// readDocument reads one Podcast Index document. Bodies over documentBodyMax
// fail instead of being silently truncated.
func readDocument(body io.Reader) ([]byte, error) {
	document, truncated, err := readBounded(body, documentBodyMax)
	if err != nil {
		return nil, err
	}
	if truncated {
		return nil, fmt.Errorf("body exceeds %d bytes", documentBodyMax)
	}

	return document, nil
}

// statusError reports one non-2xx Podcast Index response. The message keeps a
// bounded body excerpt, with every secret redacted.
func statusError(resp *http.Response, secrets ...string) error {
	body, _, _ := readBounded(resp.Body, statusBodyMax)
	excerpt := strings.TrimSpace(string(body))

	return fmt.Errorf("podcast index failed: status %d: %s", resp.StatusCode, scrubSecrets(excerpt, secrets...))
}

// providerFailure reports the provider message carried by body, if any. A
// non-empty error field or a status of "false" marks the document as failed.
func providerFailure(body []byte) (string, bool) {
	var document errorDocument
	if err := json.Unmarshal(body, &document); err != nil {
		return "", false
	}
	if message := strings.TrimSpace(document.Error); message != "" {
		return message, true
	}
	if strings.EqualFold(statusValue(document.Status), "false") {
		return "provider reported failure", true
	}

	return "", false
}

// statusValue strips JSON whitespace and quotes from a status scalar so both
// the string and boolean forms compare the same way.
func statusValue(raw json.RawMessage) string {
	return strings.Trim(strings.TrimSpace(string(raw)), `"`)
}

// decodeDocument decodes body into target. On failure it reports the decode
// sentinel and the endpoint, never the JSON cause or the raw body.
func decodeDocument(path string, body []byte, target any) error {
	if err := json.Unmarshal(body, target); err != nil {
		return fmt.Errorf("podcast index decode response for %s: %w", path, errDocumentDecode)
	}

	return nil
}
