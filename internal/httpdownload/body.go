package httpdownload

import (
	"errors"
	"fmt"
	"io"
)

// copyBounded streams at most maxBytes into writer and rejects a larger body
// with ErrFileTooLarge.
// It reads at most maxBytes+1 bytes from reader, so a body of exactly maxBytes
// succeeds through one end-of-body read, and writer or reader failures are
// returned unchanged.
func copyBounded(writer io.Writer, reader io.Reader, maxBytes int64) error {
	written, err := io.CopyN(writer, reader, maxBytes)
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}
	if written < maxBytes {
		return nil
	}

	extra := make([]byte, 1)
	read, err := reader.Read(extra)
	if read > 0 {
		return fmt.Errorf("download body over %d bytes: %w", maxBytes, ErrFileTooLarge)
	}
	if err != nil && !errors.Is(err, io.EOF) {
		return err
	}

	return nil
}
