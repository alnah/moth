package cli

import (
	"errors"
	"fmt"
	"io"
	"math"
	"os"
	"path/filepath"
	"slices"

	"github.com/spf13/cobra"
)

// stdinArgument is the positional placeholder that asks a local input command
// to read its payload from standard input.
const stdinArgument = "-"

// stdinBufferPattern names the temporary file that buffers one stdin payload.
// os.CreateTemp creates it owner-only, and the skixx-stdin prefix keeps a
// leftover recognisable.
const stdinBufferPattern = "skixx-stdin-*"

// errLocalInputUnavailable marks a local input that exists but is not a
// regular file, so commands reject it before any pipeline work. ExitCode maps
// it to a local failure.
var errLocalInputUnavailable = errors.New("local input unavailable")

// localInput is one resolved local file path plus the cleanup that removes the
// buffer created for stdin. Cleanup is a no-op for a caller-supplied path.
type localInput struct {
	Path    string
	cleanup func() error
}

// validate reports whether Path names an existing regular file. A stat failure
// returns the wrapped filesystem cause, so ExitCode keeps a missing or
// unreachable path local; any other non-regular path returns
// errLocalInputUnavailable. It does not open or read the file.
func (input localInput) validate() error {
	info, err := os.Stat(input.Path)
	if err != nil {
		return fmt.Errorf("local input %q: %w", input.Path, err)
	}
	if !info.Mode().IsRegular() {
		return fmt.Errorf("local input %q: %w", input.Path, errLocalInputUnavailable)
	}

	return nil
}

// Cleanup removes the stdin buffer. It is a no-op on a caller-supplied path.
func (input localInput) Cleanup() error {
	if input.cleanup == nil {
		return nil
	}
	return input.cleanup()
}

// resolveLocalInput maps one local input argument onto a usable file path.
//
// An absolute path is validated as an existing regular file before any pipeline
// work. A relative path is passed unchanged to the service adapter, which
// resolves it against the process working directory and must wrap filesystem
// causes so ExitCode keeps them local. The "-" placeholder copies standard
// input into one owner-only temporary file bounded by maxBytes, so services
// keep reading regular files. Empty stdin is an invalid argument naming stdin;
// a payload over maxBytes is a file_too_large error. Callers must always run
// Cleanup, on success and on failure.
func resolveLocalInput(cmd *cobra.Command, path string, maxBytes int64) (localInput, error) {
	if path != stdinArgument {
		input := localInput{Path: path}
		if filepath.IsAbs(path) {
			if err := input.validate(); err != nil {
				return localInput{}, err
			}
		}
		return input, nil
	}
	return bufferStdin(cmd.InOrStdin(), maxBytes)
}

// rejectStdinPlaceholder reports the "-" placeholder as an invalid argument for
// a command that reads no stdin. message names the operand that took the
// placeholder, so callers explain why stdin does not apply.
func rejectStdinPlaceholder(args []string, message string) error {
	if slices.Contains(args, stdinArgument) {
		return newInvalidArgumentsError(errors.New(message))
	}

	return nil
}

// withLocalInput resolves path, runs run on the resolved path, and always
// removes the stdin buffer. A resolution failure returns before run. A run
// failure stays primary while a cleanup failure is joined to it.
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
	input := localInput{
		Path:    bufferPath,
		cleanup: func() error { return os.Remove(bufferPath) },
	}

	payloadErr := copyStdinBounded(file, stdin, maxBytes)
	if closeErr := file.Close(); payloadErr == nil && closeErr != nil {
		payloadErr = fmt.Errorf("close stdin buffer: %w", closeErr)
	}
	if payloadErr != nil {
		return localInput{}, errors.Join(payloadErr, input.Cleanup())
	}

	return input, nil
}

// copyStdinBounded copies one stdin payload into dst, keeping at most one byte
// over maxBytes so an oversized payload stays detectable. It rejects an empty
// payload as an invalid argument and an oversized one as file_too_large.
func copyStdinBounded(dst io.Writer, stdin io.Reader, maxBytes int64) error {
	written, err := io.Copy(dst, io.LimitReader(stdin, stdinReadLimit(maxBytes)))
	if err != nil {
		return fmt.Errorf("read stdin: %w", err)
	}
	switch {
	case written == 0:
		return newInvalidArgumentsError(errors.New(`stdin is empty: pipe content into "-"`))
	case written > maxBytes:
		return newFileTooLargeError(fmt.Errorf("stdin payload over %d bytes", maxBytes))
	}

	return nil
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
