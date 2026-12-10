package httpdownload

import (
	"errors"
	"fmt"
	"io"
)

// copyBounded streams at most maxBytes to writer and rejects any extra byte.
// It never writes beyond the limit, so partial destinations stay bounded.
func copyBounded(writer io.Writer, reader io.Reader, maxBytes int64) error {
	if _, err := io.Copy(writer, io.LimitReader(reader, maxBytes)); err != nil {
		return err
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
