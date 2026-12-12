package httpdownload

import (
	"errors"
	"fmt"
	"io"
)

// copyBounded streams at most maxBytes to writer and rejects any extra byte.
// It writes at most maxBytes, so partial destinations stay bounded, and it
// reads the body through a single end-of-body read instead of probing twice.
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
