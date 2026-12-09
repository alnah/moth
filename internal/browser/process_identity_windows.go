//go:build windows

package browser

import (
	"fmt"
	"time"

	"golang.org/x/sys/windows"
)

func defaultInspectProcess(pid int) (ProcessIdentity, error) {
	if pid <= 0 || uint64(pid) > uint64(^uint32(0)) {
		return ProcessIdentity{}, fmt.Errorf("%w: invalid pid", ErrBrowserIdentityUnavailable)
	}
	handle, err := windows.OpenProcess(windows.PROCESS_QUERY_LIMITED_INFORMATION, false, uint32(pid))
	if err != nil {
		return ProcessIdentity{}, fmt.Errorf("%w: open pid %d: %w", ErrBrowserIdentityUnavailable, pid, err)
	}
	defer func() { _ = windows.CloseHandle(handle) }()

	var creation, exit, kernel, user windows.Filetime
	if err := windows.GetProcessTimes(handle, &creation, &exit, &kernel, &user); err != nil {
		return ProcessIdentity{}, fmt.Errorf("%w: process times pid %d: %w", ErrBrowserIdentityUnavailable, pid, err)
	}

	buffer := make([]uint16, 1024)
	size := uint32(len(buffer))
	if err := windows.QueryFullProcessImageName(handle, 0, &buffer[0], &size); err != nil {
		return ProcessIdentity{}, fmt.Errorf("%w: process image pid %d: %w", ErrBrowserIdentityUnavailable, pid, err)
	}
	return ProcessIdentity{
		StartedAt:  time.Unix(0, creation.Nanoseconds()).UTC(),
		Executable: windows.UTF16ToString(buffer[:size]),
	}, nil
}
