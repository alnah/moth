package tools_test

import (
	"context"
	"os"
	"path/filepath"
	"slices"
	"sync"
	"testing"
	"time"

	"github.com/alnah/skixx/internal/tools"
)

const (
	// doctorProbeLatency models one version probe on the audited machine.
	doctorProbeLatency = 120 * time.Millisecond
	// doctorCheckCeiling is the accepted tools check duration from the audit.
	doctorCheckCeiling = 900 * time.Millisecond
)

// TestDoctorCheckMeetsLocalBudget requires tools check to stay inside the
// 900 ms audit ceiling while returning the same ordered report. The probe
// latency makes the sequential path exceed the ceiling deterministically.
func TestDoctorCheckMeetsLocalBudget(t *testing.T) {
	runner := &probeScheduleRunner{latency: doctorProbeLatency}
	options := newDoctorProbeFixture(t)
	options.Runner = runner

	started := time.Now()
	report, err := tools.Doctor(context.Background(), options)
	elapsed := time.Since(started)
	if err != nil {
		t.Fatalf("run doctor: %v", err)
	}
	if elapsed > doctorCheckCeiling {
		t.Fatalf("tools check took %s, want at most %s", elapsed, doctorCheckCeiling)
	}
	assertDoctorProbeReport(t, report)
}

// TestDoctorRunsVersionProbesConcurrently requires overlapping probes. A
// sequential doctor never exceeds one in-flight probe and fails the contract.
func TestDoctorRunsVersionProbesConcurrently(t *testing.T) {
	runner := &probeScheduleRunner{latency: 80 * time.Millisecond}
	options := newDoctorProbeFixture(t)
	options.Runner = runner

	if _, err := tools.Doctor(context.Background(), options); err != nil {
		t.Fatalf("run doctor: %v", err)
	}

	_, maxInFlight := runner.snapshot()
	if maxInFlight < 2 {
		t.Fatalf(
			"max concurrent probes = %d, want at least 2: doctor ran version probes sequentially",
			maxInFlight,
		)
	}
}

// TestDoctorCachesVersionProbePerBinary requires one version run per binary and
// argument set. Two tools resolving to the same executable must share the probe
// result, while a different argument set such as tesseract --list-langs must
// still run.
func TestDoctorCachesVersionProbePerBinary(t *testing.T) {
	sharedPath := writeProbeFixtureExecutable(t, t.TempDir(), "ffmpeg")
	runner := &probeScheduleRunner{}
	options := newDoctorProbeFixture(t)
	options.Runner = runner
	t.Setenv("FFMPEG_PATH", sharedPath)
	t.Setenv("FFPROBE_PATH", sharedPath)

	report, err := tools.Doctor(context.Background(), options)
	if err != nil {
		t.Fatalf("run doctor with a shared binary: %v", err)
	}

	commands, _ := runner.snapshot()
	versionRuns := 0
	for _, command := range commands {
		if command.Path == sharedPath && isVersionProbe(command) {
			versionRuns++
		}
	}
	if versionRuns != 1 {
		t.Fatalf(
			"shared binary version probe ran %d times, want 1: cache the probe per binary and arguments",
			versionRuns,
		)
	}
	if got := countProbeCommands(commands, tools.ToolTesseract, "--list-langs"); got != 1 {
		t.Fatalf("tesseract --list-langs ran %d times, want 1: distinct arguments are not a version cache hit", got)
	}

	ffmpeg := findToolStatus(t, report, tools.ToolFFmpeg)
	ffprobe := findToolStatus(t, report, tools.ToolFFprobe)
	if ffmpeg.Path != sharedPath || ffprobe.Path != sharedPath {
		t.Fatalf("resolved paths = %q and %q, want shared %q", ffmpeg.Path, ffprobe.Path, sharedPath)
	}
	if ffmpeg.Version == "" || ffmpeg.Version != ffprobe.Version {
		t.Fatalf("shared binary versions = %q and %q, want one cached version", ffmpeg.Version, ffprobe.Version)
	}
}

// BenchmarkDoctorCheck measures one complete check with the audited probe
// latency. The audit target is at most 900 ms per operation.
func BenchmarkDoctorCheck(b *testing.B) {
	runner := &probeScheduleRunner{latency: doctorProbeLatency}
	options := newDoctorProbeFixture(b)
	options.Runner = runner

	b.ReportAllocs()
	b.ResetTimer()
	for range b.N {
		if _, err := tools.Doctor(context.Background(), options); err != nil {
			b.Fatalf("run doctor: %v", err)
		}
	}
}

// probeScheduleRunner records commands and in-flight probes while simulating
// version probe latency. It is safe for the parallel doctor under test.
type probeScheduleRunner struct {
	latency time.Duration

	mu          sync.Mutex
	commands    []tools.Command
	inFlight    int
	maxInFlight int
}

func (runner *probeScheduleRunner) Run(ctx context.Context, command tools.Command) (tools.Result, error) {
	if err := ctx.Err(); err != nil {
		return tools.Result{ExitCode: -1}, err
	}

	runner.mu.Lock()
	runner.commands = append(runner.commands, command)
	runner.inFlight++
	runner.maxInFlight = max(runner.maxInFlight, runner.inFlight)
	runner.mu.Unlock()
	defer runner.probeDone()

	if runner.latency > 0 {
		timer := time.NewTimer(runner.latency)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return tools.Result{ExitCode: -1}, ctx.Err()
		case <-timer.C:
		}
	}

	if isListLanguagesProbe(command) {
		return tools.Result{
			Stdout:   []byte("List of available languages in fake tessdata (2):\neng\nfra\n"),
			ExitCode: 0,
		}, nil
	}
	return tools.Result{Stdout: []byte(fakeVersion(command.Path)), ExitCode: 0}, nil
}

func (runner *probeScheduleRunner) probeDone() {
	runner.mu.Lock()
	runner.inFlight--
	runner.mu.Unlock()
}

func (runner *probeScheduleRunner) snapshot() ([]tools.Command, int) {
	runner.mu.Lock()
	defer runner.mu.Unlock()

	return slices.Clone(runner.commands), runner.maxInFlight
}

// newDoctorProbeFixture installs fake executables and isolates discovery so a
// check runs exactly one probe per tool.
func newDoctorProbeFixture(tb testing.TB) tools.DoctorOptions {
	tb.Helper()

	toolsDir := tb.TempDir()
	for _, name := range []string{"yt-dlp", "ffmpeg", "ffprobe", "pdftotext", "ocrmypdf", "tesseract"} {
		writeProbeFixtureExecutable(tb, toolsDir, name)
	}
	browserPath := writeProbeFixtureExecutable(tb, tb.TempDir(), "chromium")
	pythonPath := writeProbeFixtureExecutable(tb, tb.TempDir(), "python3")

	tb.Setenv("PATH", tb.TempDir())
	tb.Setenv("ROD_BROWSER_BIN", browserPath)
	tb.Setenv("SKIXX_TRAFILATURA_PYTHON", pythonPath)

	return tools.DoctorOptions{
		ToolsDir:                   toolsDir,
		RequiredTesseractLanguages: []string{"eng", "fra"},
	}
}

func writeProbeFixtureExecutable(tb testing.TB, dir string, name string) string {
	tb.Helper()

	if err := os.MkdirAll(dir, 0o755); err != nil { //nolint:gosec // Test fixture directory must be searchable.
		tb.Fatalf("create fake executable dir: %v", err)
	}
	path := filepath.Join(dir, executableFileName(name))
	//nolint:gosec // Test fixture must be executable for resolution.
	if err := os.WriteFile(path, []byte("fake executable placeholder\n"), 0o755); err != nil {
		tb.Fatalf("write fake executable %s: %v", name, err)
	}
	return path
}

// assertDoctorProbeReport requires probe order and detected versions to stay
// stable when probes run in parallel.
func assertDoctorProbeReport(t *testing.T, report tools.DoctorReport) {
	t.Helper()

	want := []tools.ToolName{
		tools.ToolYTDLP,
		tools.ToolFFmpeg,
		tools.ToolFFprobe,
		tools.ToolPDFToText,
		tools.ToolOCRMyPDF,
		tools.ToolTesseract,
		tools.ToolTrafilatura,
		tools.ToolChromium,
	}
	got := make([]tools.ToolName, 0, len(report.Tools))
	for _, status := range report.Tools {
		got = append(got, status.Name)
		if status.Status != tools.StatusOK {
			t.Fatalf("%s status = %q, want ok", status.Name, status.Status)
		}
		if status.Version == "" {
			t.Fatalf("%s version is empty, want detected version", status.Name)
		}
	}
	if !slices.Equal(got, want) {
		t.Fatalf("report tools = %v, want stable probe order %v", got, want)
	}
}

func isVersionProbe(command tools.Command) bool {
	if command.Tool == tools.ToolTrafilatura {
		return true
	}
	if len(command.Args) == 0 {
		return false
	}
	return command.Args[0] == "--version" || command.Args[0] == "-v"
}

func isListLanguagesProbe(command tools.Command) bool {
	return len(command.Args) > 0 && command.Args[0] == "--list-langs"
}

func countProbeCommands(commands []tools.Command, tool tools.ToolName, arg string) int {
	count := 0
	for _, command := range commands {
		if command.Tool == tool && len(command.Args) > 0 && command.Args[0] == arg {
			count++
		}
	}
	return count
}
