package podcast

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strings"

	"github.com/alnah/moth/internal/limits"
)

// podcastDocumentBodyMax bounds one Podcast Index document read into memory.
const podcastDocumentBodyMax = limits.DefaultMaxBytes

// errPodcastIndexDecode marks response bodies that are not decodable Podcast
// Index documents. The error never carries raw body fragments.
var errPodcastIndexDecode = errors.New("invalid JSON document")

// podcastErrorDocument is the Podcast Index status envelope. It is read before
// strict decoding so a 200 error document becomes a business error.
type podcastErrorDocument struct {
	Status json.RawMessage `json:"status"`
	Error  string          `json:"error"`
}

// readPodcastDocument reads one bounded response body.
func readPodcastDocument(body io.Reader) ([]byte, error) {
	document, err := io.ReadAll(io.LimitReader(body, podcastDocumentBodyMax+1))
	if err != nil {
		return nil, err
	}
	if int64(len(document)) > podcastDocumentBodyMax {
		return nil, fmt.Errorf("body exceeds %d bytes", podcastDocumentBodyMax)
	}

	return document, nil
}

// providerFailure reports the provider message carried by body, if any. A
// status of "false" or a non-empty error field marks the document as failed.
func providerFailure(body []byte) (string, bool) {
	var document podcastErrorDocument
	if err := json.Unmarshal(body, &document); err != nil {
		return "", false
	}
	if message := strings.TrimSpace(document.Error); message != "" {
		return message, true
	}
	if strings.EqualFold(podcastStatusValue(document.Status), "false") {
		return "provider reported failure", true
	}

	return "", false
}

// podcastStatusValue normalizes a JSON status scalar, handling both the
// string and boolean forms.
func podcastStatusValue(raw json.RawMessage) string {
	return strings.Trim(strings.TrimSpace(string(raw)), `"`)
}

// decodePodcastDocument strictly decodes body into target. Failures report the
// decode sentinel without echoing the body.
func decodePodcastDocument(path string, body []byte, target any) error {
	if err := json.Unmarshal(body, target); err != nil {
		return fmt.Errorf("podcast index decode response for %s: %w", path, errPodcastIndexDecode)
	}

	return nil
}
