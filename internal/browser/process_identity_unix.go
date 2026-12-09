//go:build !windows

package browser

import (
	"context"
	"fmt"
	"os/exec"
	"strconv"
	"strings"
	"time"
)

func defaultInspectProcess(pid int) (ProcessIdentity, error) {
	if pid <= 0 {
		return ProcessIdentity{}, fmt.Errorf("%w: invalid pid", ErrBrowserIdentityUnavailable)
	}
	//nolint:gosec // The pid is validated and converted to decimal.
	output, err := exec.CommandContext(context.Background(),
		"ps",
		"-o", "lstart=",
		"-o", "comm=",
		"-p", strconv.Itoa(pid),
	).Output()
	if err != nil {
		return ProcessIdentity{}, fmt.Errorf("%w: inspect pid %d: %w", ErrBrowserIdentityUnavailable, pid, err)
	}
	fields := strings.Fields(string(output))
	if len(fields) < 6 {
		return ProcessIdentity{}, fmt.Errorf("%w: malformed ps output for pid %d", ErrBrowserIdentityUnavailable, pid)
	}
	startedAt, err := time.ParseInLocation("Mon Jan _2 15:04:05 2006", strings.Join(fields[:5], " "), time.Local)
	if err != nil {
		return ProcessIdentity{}, fmt.Errorf("%w: parse process start: %w", ErrBrowserIdentityUnavailable, err)
	}
	return ProcessIdentity{
		StartedAt:  startedAt,
		Executable: strings.Join(fields[5:], " "),
	}, nil
}
