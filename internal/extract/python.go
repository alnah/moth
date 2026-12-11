package extract

import (
	"context"
	"errors"
	"os"
	"os/exec"
)

var pythonEnvironmentAllowlist = []string{
	"PATH",
	"HOME",
	"TMPDIR",
	"TEMP",
	"TMP",
	// Windows needs these to locate system libraries and subprocesses.
	"SYSTEMROOT",
	"WINDIR",
}

func newPythonCommand(ctx context.Context, pythonPath string, script string) *exec.Cmd {
	//nolint:gosec // PythonPath is an explicit executable path, never a shell string.
	command := exec.CommandContext(ctx, pythonPath, "-I", "-c", script)
	command.Env = pythonEnvironment()
	return command
}

func pythonEnvironment() []string {
	environment := make([]string, 0, len(pythonEnvironmentAllowlist)+2)
	for _, name := range pythonEnvironmentAllowlist {
		if value, ok := os.LookupEnv(name); ok {
			environment = append(environment, name+"="+value)
		}
	}

	return append(environment,
		"PYTHONIOENCODING=utf-8",
		"PYTHONWARNINGS=ignore",
	)
}

func isMissingPythonError(err error) bool {
	if err == nil {
		return false
	}
	return errors.Is(err, exec.ErrNotFound) || errors.Is(err, os.ErrNotExist)
}
