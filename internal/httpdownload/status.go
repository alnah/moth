package httpdownload

import (
	"fmt"
	"net/http"
)

// statusTooLarge is the response status reporting a rejected payload size.
const statusTooLarge = http.StatusRequestEntityTooLarge

// statusError classifies a response status: nil for 2xx, ErrFileTooLarge for
// an oversized payload, and ErrHTTPStatus for any other non-2xx status. The
// rejected code is kept in the message for diagnostics.
func statusError(statusCode int) error {
	if statusCode >= http.StatusOK && statusCode < http.StatusMultipleChoices {
		return nil
	}

	err := ErrHTTPStatus
	if statusCode == statusTooLarge {
		err = ErrFileTooLarge
	}

	return fmt.Errorf("download HTTP status %d: %w", statusCode, err)
}
