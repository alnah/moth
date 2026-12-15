package tools_test

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"

	"github.com/alnah/skixx/internal/content"
	"github.com/alnah/skixx/internal/tools"
)

const trafilaturaVenvSource tools.ToolSource = "skixx_venv"

func TestResolveTrafilaturaPythonPrefersExplicitPath(t *testing.T) {
	explicitPath := fakeExecutablePath(t, filepath.Join(t.TempDir(), "explicit"), "python3")
	t.Setenv("SKIXX_TRAFILATURA_PYTHON", explicitPath)

	venvPython := createTrafilaturaVenv(t)
	pathDir := t.TempDir()
	fakeExecutablePath(t, pathDir, "python3")
	t.Setenv("PATH", pathDir)

	resolved, err := tools.ResolveTrafilaturaPython(context.Background(), tools.ResolveOptions{
		ExplicitPath: explicitPath,
	})
	if err != nil {
		t.Fatalf("resolve explicit trafilatura python: %v", err)
	}
	if resolved.Name != tools.ToolTrafilatura {
		t.Fatalf("resolved name = %q, want %q", resolved.Name, tools.ToolTrafilatura)
	}
	if filepath.Clean(resolved.Path) != filepath.Clean(explicitPath) {
		t.Fatalf(
			"resolved path = %q, want explicit path %q over venv %q",
			resolved.Path,
			explicitPath,
			venvPython,
		)
	}
}

func TestResolveTrafilaturaPythonUsesSkixxVenv(t *testing.T) {
	t.Setenv("SKIXX_TRAFILATURA_PYTHON", "")
	venvPython := createTrafilaturaVenv(t)

	pathDir := t.TempDir()
	fakeExecutablePath(t, pathDir, "python3")
	t.Setenv("PATH", pathDir)

	resolved, err := tools.ResolveTrafilaturaPython(context.Background(), tools.ResolveOptions{})
	if err != nil {
		t.Fatalf("resolve trafilatura python from venv: %v", err)
	}
	if filepath.Clean(resolved.Path) != filepath.Clean(venvPython) {
		t.Fatalf("resolved path = %q, want Skixx venv Python %q", resolved.Path, venvPython)
	}
	if resolved.Source != trafilaturaVenvSource {
		t.Fatalf("resolved source = %q, want %q", resolved.Source, trafilaturaVenvSource)
	}
}

func TestResolveTrafilaturaPythonUsesPython3ThenPythonFromPATH(t *testing.T) {
	t.Setenv("SKIXX_TRAFILATURA_PYTHON", "")
	setTrafilaturaDataHome(t)

	tests := []struct {
		name     string
		fileName string
	}{
		{name: "python3", fileName: "python3"},
		{name: "python", fileName: "python"},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			pathDir := t.TempDir()
			pythonPath := fakeExecutablePath(t, pathDir, test.fileName)
			t.Setenv("PATH", pathDir)

			resolved, err := tools.ResolveTrafilaturaPython(context.Background(), tools.ResolveOptions{})
			if err != nil {
				t.Fatalf("resolve trafilatura python from PATH: %v", err)
			}
			if filepath.Clean(resolved.Path) != filepath.Clean(pythonPath) {
				t.Fatalf("resolved path = %q, want PATH Python %q", resolved.Path, pythonPath)
			}
			if resolved.Source != tools.SourcePATH {
				t.Fatalf("resolved source = %q, want %q", resolved.Source, tools.SourcePATH)
			}
		})
	}
}

func TestResolveTrafilaturaPythonRejectsInvalidExplicitPath(t *testing.T) {
	t.Run("missing", func(t *testing.T) {
		missingPath := filepath.Join(t.TempDir(), executableFileName("missing-python"))
		createTrafilaturaVenv(t)
		pathDir := t.TempDir()
		fakeExecutablePath(t, pathDir, "python3")
		t.Setenv("SKIXX_TRAFILATURA_PYTHON", missingPath)
		t.Setenv("PATH", pathDir)

		_, err := tools.ResolveTrafilaturaPython(context.Background(), tools.ResolveOptions{
			ExplicitPath: missingPath,
		})
		if !errors.Is(err, tools.ErrToolMissing) {
			t.Fatalf("resolve missing explicit python error = %v, want ErrToolMissing", err)
		}
	})

	t.Run("non executable", func(t *testing.T) {
		if runtime.GOOS == "windows" {
			t.Skip("Windows executable checks do not use Unix mode bits")
		}

		path := filepath.Join(t.TempDir(), "python3")
		if err := os.WriteFile(path, []byte("not executable\n"), 0o600); err != nil {
			t.Fatalf("write non-executable python: %v", err)
		}
		createTrafilaturaVenv(t)
		t.Setenv("SKIXX_TRAFILATURA_PYTHON", path)

		_, err := tools.ResolveTrafilaturaPython(context.Background(), tools.ResolveOptions{
			ExplicitPath: path,
		})
		if !errors.Is(err, tools.ErrToolMissing) {
			t.Fatalf("resolve non-executable python error = %v, want ErrToolMissing", err)
		}
	})
}

func TestProbeTrafilaturaRunsIsolatedPythonAndReturnsVersion(t *testing.T) {
	pythonPath := fakeExecutablePath(t, t.TempDir(), "python3")
	runner := &fakeTrafilaturaProbeRunner{
		result: tools.Result{Stdout: []byte("2.4.0\n"), ExitCode: 0},
	}

	version, err := tools.ProbeTrafilatura(context.Background(), pythonPath, runner)
	if err != nil {
		t.Fatalf("probe trafilatura: %v", err)
	}
	if version != "2.4.0" {
		t.Fatalf("trafilatura version = %q, want 2.4.0", version)
	}
	if len(runner.commands) != 1 {
		t.Fatalf("probe commands = %d, want 1", len(runner.commands))
	}

	command := runner.commands[0]
	if filepath.Clean(command.Path) != filepath.Clean(pythonPath) {
		t.Fatalf("probe path = %q, want %q", command.Path, pythonPath)
	}
	if len(command.Args) < 3 {
		t.Fatalf("probe args = %#v, want -I -c script", command.Args)
	}
	if command.Args[0] != "-I" || command.Args[1] != "-c" {
		t.Fatalf("probe args = %#v, want isolated -I -c invocation", command.Args)
	}
	if !strings.Contains(command.Args[2], "trafilatura") ||
		!strings.Contains(command.Args[2], "__version__") {
		t.Fatalf("probe script = %q, want trafilatura version probe", command.Args[2])
	}
	if command.StdoutLimitBytes <= 0 || command.StderrLimitBytes <= 0 {
		t.Fatalf(
			"probe limits = stdout:%d stderr:%d, want positive limits",
			command.StdoutLimitBytes,
			command.StderrLimitBytes,
		)
	}
}

func TestProbeTrafilaturaRejectsMissingModule(t *testing.T) {
	pythonPath := fakeExecutablePath(t, t.TempDir(), "python3")
	runner := &fakeTrafilaturaProbeRunner{
		result: tools.Result{
			Stderr:   []byte("ModuleNotFoundError: No module named 'trafilatura'\n"),
			ExitCode: 1,
		},
		err: tools.ErrToolFailed,
	}

	_, err := tools.ProbeTrafilatura(context.Background(), pythonPath, runner)
	if !errors.Is(err, tools.ErrToolFailed) {
		t.Fatalf("probe missing module error = %v, want ErrToolFailed", err)
	}
}

func TestDoctorReportsTrafilaturaStatus(t *testing.T) {
	tests := []struct {
		name            string
		createPython    bool
		moduleAvailable bool
		wantStatus      tools.ToolState
	}{
		{
			name:            "ok",
			createPython:    true,
			moduleAvailable: true,
			wantStatus:      tools.StatusOK,
		},
		{
			name:            "module missing",
			createPython:    true,
			moduleAvailable: false,
			wantStatus:      tools.StatusMissing,
		},
		{
			name:            "path invalid",
			createPython:    false,
			moduleAvailable: true,
			wantStatus:      tools.StatusMissing,
		},
	}

	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			toolsDir := t.TempDir()
			installFakeRequiredTools(t, toolsDir)
			browserPath := fakeExecutablePath(t, filepath.Join(t.TempDir(), "browser"), "chromium")
			pythonPath := filepath.Join(t.TempDir(), executableFileName("python3"))
			if test.createPython {
				fakeExecutablePath(t, filepath.Dir(pythonPath), filepath.Base(pythonPath))
			}

			t.Setenv("PATH", isolatedPATH(t))
			t.Setenv("ROD_BROWSER_BIN", browserPath)
			t.Setenv("SKIXX_TRAFILATURA_PYTHON", pythonPath)
			setTrafilaturaDataHome(t)

			report, err := tools.Doctor(context.Background(), tools.DoctorOptions{
				ToolsDir:                   toolsDir,
				RequiredTesseractLanguages: []string{"eng"},
				Runner: &fakeTrafilaturaDoctorRunner{
					moduleAvailable: test.moduleAvailable,
				},
			})
			if err != nil {
				t.Fatalf("run doctor: %v", err)
			}

			status := findToolStatus(t, report, tools.ToolTrafilatura)
			if status.Status != test.wantStatus {
				t.Fatalf("trafilatura status = %q, want %q", status.Status, test.wantStatus)
			}

			if test.wantStatus == tools.StatusOK {
				if filepath.Clean(status.Path) != filepath.Clean(pythonPath) {
					t.Fatalf("trafilatura path = %q, want %q", status.Path, pythonPath)
				}
				if status.Version != "2.4.0" {
					t.Fatalf("trafilatura version = %q, want 2.4.0", status.Version)
				}
				if len(status.InstallHints) != 0 {
					t.Fatalf("trafilatura install hints = %#v, want none", status.InstallHints)
				}
				return
			}

			if status.Version != "" {
				t.Fatalf("trafilatura version = %q, want empty for missing status", status.Version)
			}
			if !hasWarning(status.Warnings, content.WarningToolMissing) {
				t.Fatalf("trafilatura warnings = %#v, want tool_missing", status.Warnings)
			}
			hints := strings.ToLower(strings.Join(status.InstallHints, "\n"))
			for _, token := range []string{"uv", "venv", "pip"} {
				if !strings.Contains(hints, token) {
					t.Fatalf("trafilatura install hints = %q, want token %q", hints, token)
				}
			}
		})
	}
}

func createTrafilaturaVenv(t *testing.T) string {
	t.Helper()

	dataHome := setTrafilaturaDataHome(t)
	pythonPath := trafilaturaVenvPythonPath(dataHome)
	fakeExecutablePath(t, filepath.Dir(pythonPath), filepath.Base(pythonPath))
	return pythonPath
}

func setTrafilaturaDataHome(t *testing.T) string {
	t.Helper()

	dataHome := t.TempDir()
	if runtime.GOOS == "windows" {
		t.Setenv("LOCALAPPDATA", dataHome)
		t.Setenv("XDG_DATA_HOME", "")
	} else {
		t.Setenv("XDG_DATA_HOME", dataHome)
	}
	return dataHome
}

func trafilaturaVenvPythonPath(dataHome string) string {
	if runtime.GOOS == "windows" {
		return filepath.Join(dataHome, "skixx", "venv", "Scripts", "python.exe")
	}
	return filepath.Join(dataHome, "skixx", "venv", "bin", "python")
}

type fakeTrafilaturaProbeRunner struct {
	commands []tools.Command
	result   tools.Result
	err      error
}

func (runner *fakeTrafilaturaProbeRunner) Run(
	ctx context.Context,
	command tools.Command,
) (tools.Result, error) {
	if err := ctx.Err(); err != nil {
		return tools.Result{ExitCode: -1}, err
	}
	runner.commands = append(runner.commands, command)
	return runner.result, runner.err
}

type fakeTrafilaturaDoctorRunner struct {
	moduleAvailable bool
}

func (runner *fakeTrafilaturaDoctorRunner) Run(
	ctx context.Context,
	command tools.Command,
) (tools.Result, error) {
	if err := ctx.Err(); err != nil {
		return tools.Result{ExitCode: -1}, err
	}
	if len(command.Args) >= 3 && command.Args[0] == "-I" && command.Args[1] == "-c" {
		if !runner.moduleAvailable {
			return tools.Result{
				Stderr:   []byte("ModuleNotFoundError: No module named 'trafilatura'\n"),
				ExitCode: 1,
			}, tools.ErrToolFailed
		}
		return tools.Result{Stdout: []byte("2.4.0\n"), ExitCode: 0}, nil
	}
	if len(command.Args) > 0 && command.Args[0] == "--list-langs" {
		return tools.Result{Stdout: []byte("List of available languages:\neng\n"), ExitCode: 0}, nil
	}
	return tools.Result{Stdout: []byte(fakeVersion(command.Path)), ExitCode: 0}, nil
}
