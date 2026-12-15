package cli

import (
	"bytes"
	"context"
	"errors"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/alnah/skixx/internal/audio"
	"github.com/alnah/skixx/internal/content"
	"github.com/alnah/skixx/internal/pdf2txt"
	"github.com/alnah/skixx/internal/webfetch"
)

// observedInput captures one service input path and the bytes behind it at
// call time, so tests can prove stdin was buffered to a private file.
type observedInput struct {
	path    string
	exists  bool
	mode    os.FileMode
	payload []byte
}

// observeInput snapshots path while the service still owns it.
func observeInput(path string) observedInput {
	observation := observedInput{path: path}
	info, err := os.Stat(path)
	if err == nil {
		observation.exists = true
		observation.mode = info.Mode().Perm()
	}
	payload, err := os.ReadFile(path) //nolint:gosec // Test reads the path the service reported under the temporary root.
	if err == nil {
		observation.payload = payload
	}
	return observation
}

// executeWithStdin runs one command with an explicit stdin so tests never
// inherit the real terminal and can detect whether stdin was consumed.
func executeWithStdin(harness *commandHarness, stdin io.Reader, args ...string) (string, string, error) {
	var stdout bytes.Buffer
	var stderr bytes.Buffer

	cmd := NewRootCommand(harness.deps)
	cmd.SetIn(stdin)
	cmd.SetOut(&stdout)
	cmd.SetErr(&stderr)
	cmd.SetArgs(args)

	err := cmd.Execute()
	return stdout.String(), stderr.String(), err
}

// countingStdin counts reads so tests can prove a command never touched stdin.
type countingStdin struct {
	data  []byte
	reads int
}

func (stdin *countingStdin) Read(buffer []byte) (int, error) {
	stdin.reads++
	if len(stdin.data) == 0 {
		return 0, io.EOF
	}
	n := copy(buffer, stdin.data)
	stdin.data = stdin.data[n:]
	return n, nil
}

// usePrivateTempDir points the process temporary root at one empty test
// directory, so a leftover stdin buffer shows up as a residual entry.
func usePrivateTempDir(t *testing.T) string {
	t.Helper()

	dir := t.TempDir()
	t.Setenv("TMPDIR", dir)
	t.Setenv("TEMP", dir)
	t.Setenv("TMP", dir)
	return dir
}

// assertDirectoryEmpty fails when a temporary buffer survived the command.
func assertDirectoryEmpty(t *testing.T, dir string) {
	t.Helper()

	entries, err := os.ReadDir(dir)
	if err != nil {
		t.Fatalf("read temporary directory %q: %v", dir, err)
	}
	if len(entries) != 0 {
		names := make([]string, 0, len(entries))
		for _, entry := range entries {
			names = append(names, entry.Name())
		}
		t.Fatalf("temporary directory %q holds %v, want no residual file", dir, names)
	}
}

// assertPrivateStdinTemporaryFile checks the service read payload from one
// absolute owner-only temporary file that the command removed before returning.
func assertPrivateStdinTemporaryFile(t *testing.T, input observedInput, payload []byte) {
	t.Helper()

	if input.path == "-" {
		t.Fatalf("service input path = %q, want stdin buffered to a temporary file", input.path)
	}
	if !input.exists {
		t.Fatalf("service input path %q does not exist, want readable temporary file", input.path)
	}
	if !filepath.IsAbs(input.path) {
		t.Fatalf("service input path = %q, want an absolute temporary path", input.path)
	}
	if runtime.GOOS != "windows" && input.mode != 0o600 {
		t.Fatalf("temporary input mode = %o, want 600", input.mode)
	}
	if !bytes.Equal(input.payload, payload) {
		t.Fatalf("temporary input payload = %q, want %q", input.payload, payload)
	}
	assertPathRemoved(t, input.path)
}

// assertStdinInvalidArguments checks empty stdin stays a local caller mistake
// whose message names stdin.
func assertStdinInvalidArguments(t *testing.T, stdout, stderr string, err error) {
	t.Helper()

	if err == nil {
		t.Fatal("execute command error = nil, want invalid arguments error for empty stdin")
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty stdout for rejected stdin", stdout)
	}
	if code := ExitCode(err); code != exitInvalidArgument {
		t.Fatalf("ExitCode(%v) = %d, want %d", err, code, exitInvalidArgument)
	}
	document := decodeSingleJSONErrorDocument(t, stderr)
	if document.Error.Code != codeInvalidArguments {
		t.Fatalf("error.code = %q, want %q", document.Error.Code, codeInvalidArguments)
	}
	if !strings.Contains(strings.ToLower(document.Error.Message), "stdin") {
		t.Fatalf("error.message = %q, want it to name stdin", document.Error.Message)
	}
}

// stdinPDF2Text records every input the PDF service receives.
type stdinPDF2Text struct {
	inputs []observedInput
	err    error
}

func (fake *stdinPDF2Text) Extract(
	_ context.Context,
	inputPDF string,
	_ pdf2txt.Options,
) (content.Item, error) {
	fake.inputs = append(fake.inputs, observeInput(inputPDF))
	return content.Item{Kind: content.KindPDF, Text: "pdf text", Warnings: []content.Warning{}}, fake.err
}

// stdinAudioService records every source path the audio preparer receives.
type stdinAudioService struct {
	inputs []observedInput
}

func (fake *stdinAudioService) Prepare(_ context.Context, sourcePath string) (audio.Prepared, error) {
	fake.inputs = append(fake.inputs, observeInput(sourcePath))
	return audio.Prepared{Path: sourcePath, Cleanup: func() error { return nil }}, nil
}

// countingWebFetch counts fetch calls so tests can prove a rejected input never
// reached the network path.
type countingWebFetch struct {
	calls int
}

func (fake *countingWebFetch) Fetch(_ context.Context, _ webfetch.Request) (content.Pack, error) {
	fake.calls++
	return samplePack(content.KindPage), nil
}

func TestPDFExtractTextReadsStdinFromDash(t *testing.T) {
	tempDir := usePrivateTempDir(t)
	payload := []byte("%PDF-1.7\nstdin document\n")
	harness := newCommandHarness()
	service := &stdinPDF2Text{}
	harness.deps.PDF2Text = service

	stdout, stderr, err := executeWithStdin(harness, bytes.NewReader(payload), "pdf", "extract-text", "-")
	if err != nil {
		t.Fatalf("execute pdf extract-text -: %v\nstderr: %s", err, stderr)
	}
	if stderr != "" {
		t.Fatalf("stderr = %q, want empty stderr", stderr)
	}
	if !strings.Contains(stdout, `"type":"content_pack"`) {
		t.Fatalf("stdout = %q, want one content pack document", stdout)
	}
	if len(service.inputs) != 1 {
		t.Fatalf("PDF service inputs = %#v, want exactly one stdin extraction", service.inputs)
	}
	assertPrivateStdinTemporaryFile(t, service.inputs[0], payload)
	assertDirectoryEmpty(t, tempDir)
}

func TestPDFExtractTextAcceptsStdinAtMaxBytes(t *testing.T) {
	usePrivateTempDir(t)
	payload := []byte("%PDF-1.7")
	harness := newCommandHarness()
	service := &stdinPDF2Text{}
	harness.deps.PDF2Text = service

	_, stderr, err := executeWithStdin(
		harness,
		bytes.NewReader(payload),
		"pdf", "extract-text", "-",
		"--max-bytes", "8",
	)
	if err != nil {
		t.Fatalf("execute pdf extract-text - at the max-bytes bound: %v\nstderr: %s", err, stderr)
	}
	if len(service.inputs) != 1 {
		t.Fatalf("PDF service inputs = %#v, want one extraction", service.inputs)
	}
	assertPrivateStdinTemporaryFile(t, service.inputs[0], payload)
}

func TestPDFExtractTextRejectsEmptyStdin(t *testing.T) {
	harness := newCommandHarness()
	service := &stdinPDF2Text{}
	harness.deps.PDF2Text = service

	stdout, stderr, err := executeWithStdin(harness, bytes.NewReader(nil), "pdf", "extract-text", "-")
	assertStdinInvalidArguments(t, stdout, stderr, err)
	if len(service.inputs) != 0 {
		t.Fatalf("PDF service inputs = %#v, want no extraction for empty stdin", service.inputs)
	}
}

func TestPDFExtractTextRejectsStdinOverMaxBytes(t *testing.T) {
	tempDir := usePrivateTempDir(t)
	harness := newCommandHarness()
	service := &stdinPDF2Text{}
	harness.deps.PDF2Text = service

	stdout, stderr, err := executeWithStdin(
		harness,
		bytes.NewReader(bytes.Repeat([]byte("x"), 32)),
		"pdf", "extract-text", "-",
		"--max-bytes", "8",
	)
	if err == nil {
		t.Fatal("execute pdf extract-text - error = nil, want file_too_large error")
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty stdout for oversized stdin", stdout)
	}
	document := decodeSingleJSONErrorDocument(t, stderr)
	if document.Error.Code != codeFileTooLarge {
		t.Fatalf("error.code = %q, want %q", document.Error.Code, codeFileTooLarge)
	}
	if len(service.inputs) != 0 {
		t.Fatalf("PDF service inputs = %#v, want no extraction for oversized stdin", service.inputs)
	}
	assertDirectoryEmpty(t, tempDir)
}

func TestPDFExtractTextRemovesStdinTemporaryFileAfterServiceError(t *testing.T) {
	usePrivateTempDir(t)
	serviceErr := errors.New("pdf service failed")
	harness := newCommandHarness()
	service := &stdinPDF2Text{err: serviceErr}
	harness.deps.PDF2Text = service

	_, stderr, err := executeWithStdin(
		harness,
		bytes.NewReader([]byte("%PDF-1.7\nstdin document\n")),
		"pdf", "extract-text", "-",
	)
	if err == nil {
		t.Fatal("execute pdf extract-text - error = nil, want service error")
	}
	if !errors.Is(err, serviceErr) {
		t.Fatalf("error = %v, want the service failure", err)
	}
	if stderr == "" {
		t.Fatal("stderr = empty, want stable JSON error")
	}
	if len(service.inputs) != 1 {
		t.Fatalf("PDF service inputs = %#v, want one stdin extraction", service.inputs)
	}
	assertPrivateStdinTemporaryFile(t, service.inputs[0], []byte("%PDF-1.7\nstdin document\n"))
}

func TestAudioTranscribeReadsStdinFromDash(t *testing.T) {
	tempDir := usePrivateTempDir(t)
	payload := []byte("ID3 stdin audio")
	harness := newCommandHarness()
	service := &stdinAudioService{}
	harness.deps.Audio = service

	stdout, stderr, err := executeWithStdin(harness, bytes.NewReader(payload), "audio", "transcribe", "-")
	if err != nil {
		t.Fatalf("execute audio transcribe -: %v\nstderr: %s", err, stderr)
	}
	if stderr != "" {
		t.Fatalf("stderr = %q, want empty stderr", stderr)
	}
	if !strings.Contains(stdout, `"type":"content_pack"`) {
		t.Fatalf("stdout = %q, want one content pack document", stdout)
	}
	if len(service.inputs) != 1 {
		t.Fatalf("audio preparer inputs = %#v, want exactly one stdin source", service.inputs)
	}
	assertPrivateStdinTemporaryFile(t, service.inputs[0], payload)
	if got := harness.transcription.request.FilePath; got != service.inputs[0].path {
		t.Fatalf("transcription file path = %q, want the stdin temporary path %q", got, service.inputs[0].path)
	}
	assertDirectoryEmpty(t, tempDir)
}

func TestAudioTranscribeRejectsEmptyStdin(t *testing.T) {
	harness := newCommandHarness()
	service := &stdinAudioService{}
	harness.deps.Audio = service

	stdout, stderr, err := executeWithStdin(harness, bytes.NewReader(nil), "audio", "transcribe", "-")
	assertStdinInvalidArguments(t, stdout, stderr, err)
	if len(service.inputs) != 0 {
		t.Fatalf("audio preparer inputs = %#v, want no prepare for empty stdin", service.inputs)
	}
	if harness.transcription.calls != 0 {
		t.Fatalf("Transcribe calls = %d, want 0 for empty stdin", harness.transcription.calls)
	}
}

func TestAudioTranscribeRejectsStdinOverMaxBytes(t *testing.T) {
	tempDir := usePrivateTempDir(t)
	harness := newCommandHarness()
	service := &stdinAudioService{}
	harness.deps.Audio = service

	stdout, stderr, err := executeWithStdin(
		harness,
		bytes.NewReader(bytes.Repeat([]byte("x"), 32)),
		"audio", "transcribe", "-",
		"--max-bytes", "8",
	)
	if err == nil {
		t.Fatal("execute audio transcribe - error = nil, want file_too_large error")
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty stdout for oversized stdin", stdout)
	}
	document := decodeSingleJSONErrorDocument(t, stderr)
	if document.Error.Code != codeFileTooLarge {
		t.Fatalf("error.code = %q, want %q", document.Error.Code, codeFileTooLarge)
	}
	if len(service.inputs) != 0 {
		t.Fatalf("audio preparer inputs = %#v, want no prepare for oversized stdin", service.inputs)
	}
	if harness.transcription.calls != 0 {
		t.Fatalf("Transcribe calls = %d, want 0 for oversized stdin", harness.transcription.calls)
	}
	assertDirectoryEmpty(t, tempDir)
}

func TestWebFetchRejectsDashInsteadOfReadingStdin(t *testing.T) {
	harness := newCommandHarness()
	fetch := &countingWebFetch{}
	harness.deps.WebFetch = fetch
	stdin := &countingStdin{data: []byte("<html>stdin</html>")}

	stdout, stderr, err := executeWithStdin(harness, stdin, "web", "fetch", "-")
	if err == nil {
		t.Fatal("execute web fetch - error = nil, want invalid arguments error")
	}
	if stdout != "" {
		t.Fatalf("stdout = %q, want empty stdout for rejected URL", stdout)
	}
	if code := ExitCode(err); code != exitInvalidArgument {
		t.Fatalf("ExitCode(%v) = %d, want %d", err, code, exitInvalidArgument)
	}
	document := decodeSingleJSONErrorDocument(t, stderr)
	if document.Error.Code != codeInvalidArguments {
		t.Fatalf("error.code = %q, want %q", document.Error.Code, codeInvalidArguments)
	}
	message := strings.ToLower(document.Error.Message)
	if !strings.Contains(message, "url") {
		t.Fatalf("error.message = %q, want it to name the invalid URL", document.Error.Message)
	}
	if fetch.calls != 0 {
		t.Fatalf("web fetch calls = %d, want 0 for the dash placeholder", fetch.calls)
	}
	if stdin.reads != 0 {
		t.Fatalf("stdin reads = %d, want 0: web fetch - is a URL, not stdin", stdin.reads)
	}
}

func TestPodcastAudioRejectsDashArguments(t *testing.T) {
	tests := []struct {
		name string
		args []string
	}{
		{name: "feed URL", args: []string{"-", "episode-17"}},
		{name: "episode GUID", args: []string{"https://feed.test/rss", "-"}},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			harness := newCommandHarness()
			outputPath := filepath.Join(t.TempDir(), "episode.mp3")
			args := append([]string{"podcast", "audio"}, tt.args...)
			args = append(args, "--output-file", outputPath)

			stdout, stderr, err := harness.execute(args...)
			if err == nil {
				t.Fatal("execute podcast audio error = nil, want invalid arguments error")
			}
			if stdout != "" {
				t.Fatalf("stdout = %q, want empty stdout for rejected arguments", stdout)
			}
			if code := ExitCode(err); code != exitInvalidArgument {
				t.Fatalf("ExitCode(%v) = %d, want %d", err, code, exitInvalidArgument)
			}
			document := decodeSingleJSONErrorDocument(t, stderr)
			if document.Error.Code != codeInvalidArguments {
				t.Fatalf("error.code = %q, want %q", document.Error.Code, codeInvalidArguments)
			}
			if harness.podcastAudio.toFileCalls != 0 {
				t.Fatalf(
					"DownloadEpisodeAudioToFile calls = %d, want 0 for the dash placeholder",
					harness.podcastAudio.toFileCalls,
				)
			}
			if harness.podcastAudio.calls != 0 {
				t.Fatalf("DownloadEpisodeAudio calls = %d, want 0 for the dash placeholder", harness.podcastAudio.calls)
			}
			if _, statErr := os.Stat(outputPath); !errors.Is(statErr, os.ErrNotExist) {
				t.Fatalf("stat output %q: %v, want no artifact for rejected arguments", outputPath, statErr)
			}
		})
	}
}
