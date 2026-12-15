package oci

import (
	"context"
	"fmt"
	"os/exec"
	"runtime"
	"strings"

	"github.com/alnah/skixx/internal/tools"
)

// Select resolves a backend, probes it, and returns a CLI adapter.
//
// Linux auto is deliberately Podman-only. It never falls back to Docker or a
// rootful Podman. Docker on Linux must be requested explicitly and remains the
// caller's responsibility to verify its isolation properties.
func Select(ctx context.Context, config Config) (Runtime, Info, error) {
	if err := ctx.Err(); err != nil {
		return nil, Info{}, err
	}
	platform := strings.TrimSpace(config.Platform)
	if platform == "" {
		platform = runtime.GOOS
	}
	backend := config.Backend
	if backend == "" {
		backend = BackendAuto
	}
	selected, err := selectBackend(backend, platform)
	if err != nil {
		return nil, Info{}, err
	}

	runner := config.Runner
	if runner == nil {
		runner = tools.LocalRunner{}
	}
	path, err := resolvePath(config, selected)
	if err != nil {
		return nil, Info{}, err
	}
	info, err := probeInfo(ctx, selected, path, runner)
	if err != nil {
		return nil, Info{}, err
	}
	if selected == BackendPodman {
		if !info.Rootless {
			return nil, Info{}, fmt.Errorf("%w: podman must be rootless on Linux", ErrNotRootless)
		}
		if info.CgroupVersion != "v2" {
			return nil, Info{}, fmt.Errorf("%w: podman requires cgroups v2", ErrCgroupV1)
		}
	}

	cliRuntime := newCLIRuntime(selected, path, runner, info)
	cliRuntime.platform = platform
	return cliRuntime, info, nil
}

func selectBackend(backend Backend, platform string) (Backend, error) {
	switch backend {
	case BackendAuto:
		switch platform {
		case "linux":
			return BackendPodman, nil
		case "darwin", "windows":
			return BackendDocker, nil
		default:
			return "", fmt.Errorf("%w: platform %q", ErrBackendUnsupported, platform)
		}
	case BackendPodman:
		if platform != "linux" {
			return "", fmt.Errorf("%w: podman is Linux-only", ErrBackendUnsupported)
		}
		return BackendPodman, nil
	case BackendDocker:
		switch platform {
		case "linux", "darwin", "windows":
			return BackendDocker, nil
		default:
			return "", fmt.Errorf("%w: platform %q", ErrBackendUnsupported, platform)
		}
	default:
		return "", fmt.Errorf("%w: %q", ErrBackendUnsupported, backend)
	}
}

func resolvePath(config Config, backend Backend) (string, error) {
	switch backend {
	case BackendPodman:
		if config.PodmanPath != "" {
			return config.PodmanPath, nil
		}
		return lookupPath(config.LookPath, "podman")
	case BackendDocker:
		if config.DockerPath != "" {
			return config.DockerPath, nil
		}
		return lookupPath(config.LookPath, "docker")
	default:
		return "", fmt.Errorf("%w: %q", ErrBackendUnsupported, backend)
	}
}

func lookupPath(lookPath func(string) (string, error), name string) (string, error) {
	if lookPath == nil {
		lookPath = exec.LookPath
	}
	path, err := lookPath(name)
	if err != nil {
		return "", fmt.Errorf("%w: %s: %w", ErrBackendUnavailable, name, err)
	}
	if strings.TrimSpace(path) == "" {
		return "", fmt.Errorf("%w: %s: empty path", ErrBackendUnavailable, name)
	}
	return path, nil
}
