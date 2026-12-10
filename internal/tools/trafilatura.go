package tools

import (
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
)

const (
	trafilaturaPythonEnv = "MOTH_TRAFILATURA_PYTHON"
	trafilaturaProbe     = `import trafilatura
print(trafilatura.__version__)`
)

// ResolveTrafilaturaPython finds the Python interpreter used by Trafilatura.
func ResolveTrafilaturaPython(ctx context.Context, options ResolveOptions) (ResolvedTool, error) {
	if err := ctx.Err(); err != nil {
		return ResolvedTool{}, fmt.Errorf("resolve trafilatura python: %w", err)
	}

	explicitPath := strings.TrimSpace(options.ExplicitPath)
	source := SourceExplicitPath
	if explicitPath == "" {
		explicitPath = strings.TrimSpace(os.Getenv(trafilaturaPythonEnv))
		source = SourceEnvPath
	}
	if explicitPath != "" {
		if !isExistingExecutable(explicitPath) {
			return ResolvedTool{}, fmt.Errorf(
				"resolve trafilatura python %q: %w",
				explicitPath,
				ErrToolMissing,
			)
		}
		return resolvedTool(ToolTrafilatura, explicitPath, source), nil
	}

	for _, candidate := range trafilaturaVenvCandidates() {
		if err := ctx.Err(); err != nil {
			return ResolvedTool{}, fmt.Errorf("resolve trafilatura python: %w", err)
		}
		if isExistingExecutable(candidate) {
			return resolvedTool(ToolTrafilatura, candidate, SourceMothVenv), nil
		}
	}

	for _, name := range []string{"python3", "python"} {
		if err := ctx.Err(); err != nil {
			return ResolvedTool{}, fmt.Errorf("resolve trafilatura python: %w", err)
		}
		path, err := exec.LookPath(name)
		if err == nil {
			return resolvedTool(ToolTrafilatura, path, SourcePATH), nil
		}
	}

	return ResolvedTool{}, fmt.Errorf("resolve trafilatura python: %w", ErrToolMissing)
}

// ProbeTrafilatura returns the Trafilatura version installed for pythonPath.
func ProbeTrafilatura(ctx context.Context, pythonPath string, runner Runner) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", fmt.Errorf("probe trafilatura: %w", err)
	}
	if runner == nil {
		runner = LocalRunner{}
	}

	result, err := runner.Run(ctx, Command{
		Tool:             ToolTrafilatura,
		Path:             pythonPath,
		Args:             []string{"-I", "-c", trafilaturaProbe},
		StdoutLimitBytes: toolProbeOutputLimitBytes,
		StderrLimitBytes: toolProbeOutputLimitBytes,
	})
	if err != nil {
		return "", fmt.Errorf("probe trafilatura: %w", err)
	}

	output := strings.TrimSpace(string(result.Stdout))
	if output == "" {
		return "", fmt.Errorf("probe trafilatura: %w", ErrToolFailed)
	}
	version := sanitizedVersionLine(strings.Split(output, "\n")[0])
	if version == "" {
		return "", fmt.Errorf("probe trafilatura: %w", ErrToolFailed)
	}
	return version, nil
}

func checkTrafilatura(ctx context.Context, runner Runner, platform Platform) ToolStatus {
	resolved, err := ResolveTrafilaturaPython(ctx, ResolveOptions{})
	if err != nil {
		return missingStatus(ToolTrafilatura, installHints(ToolTrafilatura, platform, nil))
	}

	version, err := ProbeTrafilatura(ctx, resolved.Path, runner)
	if err != nil {
		return missingStatus(ToolTrafilatura, installHints(ToolTrafilatura, platform, nil))
	}

	status := okStatus(resolved)
	status.Version = version
	return status
}

func trafilaturaVenvCandidates() []string {
	if runtime.GOOS == "windows" {
		root := os.Getenv("LOCALAPPDATA")
		if root == "" {
			return nil
		}
		return []string{filepath.Join(root, "moth", "venv", "Scripts", "python.exe")}
	}

	if dataHome := os.Getenv("XDG_DATA_HOME"); dataHome != "" {
		return []string{filepath.Join(dataHome, "moth", "venv", "bin", "python")}
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return nil
	}
	return []string{filepath.Join(home, ".local", "share", "moth", "venv", "bin", "python")}
}
