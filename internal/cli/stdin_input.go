package cli

import (
	"errors"
	"fmt"
	"io"
	"math"
	"os"

	"github.com/spf13/cobra"
)

// stdinArgument is the positional placeholder that asks a local input command
// to read its payload from standard input.
const stdinArgument = "-"

// stdinBufferPattern names the owner-only temporary file that holds one stdin
// payload, so a leftover shows up as a recognisable path.
const stdinBufferPattern = "moth-stdin-*"

// localInput is one resolved local file path plus the cleanup that removes the
// buffer created for stdin. Cleanup is a no-op for a caller-supplied path.
type localInput struct {
	Path    string
	cleanup func() error
}

// Cleanup removes the stdin buffer. It is safe on a caller-supplied path and
// safe to call repeatedly.
func (input localInput) Cleanup() error {
	if input.cleanup == nil {
		return nil
	}
	return input.cleanup()
}

// resolveLocalInput maps one local input argument onto a readable file path.
//
// A regular path is returned unchanged. The "-" placeholder streams standard
// input into one owner-only temporary file bounded by maxBytes, so services keep
// reading regular files. Empty stdin is an invalid argument naming stdin; a
// payload over maxBytes is a file_too_large error. Callers must always run
// Cleanup, on success and on failure.
func resolveLocalInput(cmd *cobra.Command, path string, maxBytes int64) (localInput, error) {
	if path != stdinArgument {
		return localInput{Path: path}, nil
	}
	return bufferStdin(cmd.InOrStdin(), maxBytes)
}

// withLocalInput resolves path, runs run on the resolved path, and always
// removes the stdin buffer. A run failure stays primary while a cleanup failure
// is joined to it.
func withLocalInput(
	cmd *cobra.Command,
	path string,
	maxBytes int64,
	run func(inputPath string) error,
) error {
	input, err := resolveLocalInput(cmd, path, maxBytes)
	if err != nil {
		return err
	}
	runErr := run(input.Path)
	return errors.Join(runErr, input.Cleanup())
}

// bufferStdin copies stdin into one owner-only temporary file and rejects empty
// or oversized payloads. It removes the file itself when it fails, so no buffer
// survives a rejected payload.
func bufferStdin(stdin io.Reader, maxBytes int64) (localInput, error) {
	file, err := os.CreateTemp("", stdinBufferPattern)
	if err != nil {
		return localInput{}, fmt.Errorf("create stdin buffer: %w", err)
	}
	bufferPath := file.Name()
	cleanup := func() error { return os.Remove(bufferPath) }
	input := localInput{Path: bufferPath, cleanup: cleanup}

	written, copyErr := io.Copy(file, io.LimitReader(stdin, stdinReadLimit(maxBytes)))
	closeErr := file.Close()
	switch {
	case copyErr != nil:
		return localInput{}, errors.Join(fmt.Errorf("read stdin: %w", copyErr), input.Cleanup())
	case closeErr != nil:
		return localInput{}, errors.Join(fmt.Errorf("close stdin buffer: %w", closeErr), input.Cleanup())
	case written == 0:
		return localInput{}, errors.Join(
			newInvalidArgumentsError(errors.New(`stdin is empty: pipe content into "-"`)),
			input.Cleanup(),
		)
	case written > maxBytes:
		return localInput{}, errors.Join(
			newFileTooLargeError(fmt.Errorf("stdin payload over %d bytes", maxBytes)),
			input.Cleanup(),
		)
	}

	return input, nil
}

// stdinReadLimit returns the copy bound that reveals one byte over maxBytes
// without overflowing the counter at the extreme max-bytes value.
func stdinReadLimit(maxBytes int64) int64 {
	limit := maxBytes + 1
	if limit <= 0 {
		return math.MaxInt64
	}
	return limit
}

// newFileTooLargeError reports one local input over the positive max-bytes
// bound with the stable file_too_large code.
func newFileTooLargeError(cause error) error {
	return newCommandError(codeFileTooLarge, cause.Error(), cause, "write command error")
}
