package oci

import (
	"context"
	"errors"
	"testing"

	"github.com/alnah/skixx/internal/tools"
)

func TestSelectBackendByPlatform(t *testing.T) {
	tests := []struct {
		name        string
		config      Config
		wantBackend Backend
		wantJSON    string
	}{
		{
			name: "linux auto selects podman",
			config: Config{
				Platform:   "linux",
				PodmanPath: "/usr/bin/podman",
			},
			wantBackend: BackendPodman,
			wantJSON:    podmanInfoJSON,
		},
		{
			name: "darwin auto selects docker",
			config: Config{
				Platform:   "darwin",
				DockerPath: "/usr/local/bin/docker",
			},
			wantBackend: BackendDocker,
			wantJSON:    dockerInfoJSON,
		},
		{
			name: "windows auto selects docker",
			config: Config{
				Platform:   "windows",
				DockerPath: "C:\\Program Files\\Docker\\docker.exe",
			},
			wantBackend: BackendDocker,
			wantJSON:    dockerInfoJSON,
		},
		{
			name: "linux explicit docker remains explicit",
			config: Config{
				Backend:    BackendDocker,
				Platform:   "linux",
				DockerPath: "/usr/bin/docker",
			},
			wantBackend: BackendDocker,
			wantJSON:    dockerInfoJSON,
		},
		{
			name: "empty backend means auto",
			config: Config{
				Platform:   "linux",
				PodmanPath: "/usr/bin/podman",
			},
			wantBackend: BackendPodman,
			wantJSON:    podmanInfoJSON,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runner := &fakeRunner{handler: infoHandler(tt.wantJSON)}
			tt.config.Runner = runner
			runtime, info, err := Select(context.Background(), tt.config)
			if err != nil {
				t.Fatalf("Select() error = %v, want nil", err)
			}
			if runtime == nil || info.Backend != tt.wantBackend {
				t.Fatalf("Select() = %#v, %#v, want backend %q", runtime, info, tt.wantBackend)
			}
			if len(runner.calls) != 1 || runner.calls[0].Path == "" {
				t.Fatalf("Select() runner calls = %#v, want one info probe", runner.calls)
			}
			if info.Version == "" {
				t.Fatalf("Select() info version empty, want parsed version")
			}
		})
	}
}

func TestSelectRejectsUnsafeOrUnavailableBackends(t *testing.T) {
	tests := []struct {
		name   string
		config Config
		runner *fakeRunner
		want   error
	}{
		{
			name: "podman outside linux",
			config: Config{
				Backend:    BackendPodman,
				Platform:   "darwin",
				PodmanPath: "/usr/bin/podman",
			},
			want: ErrBackendUnsupported,
		},
		{
			name: "unknown backend",
			config: Config{
				Backend:  "firecracker",
				Platform: "linux",
			},
			want: ErrBackendUnsupported,
		},
		{
			name: "unknown auto platform",
			config: Config{
				Platform: "freebsd",
			},
			want: ErrBackendUnsupported,
		},
		{
			name: "missing podman binary",
			config: Config{
				Platform: "linux",
				LookPath: fakeLookPath(nil, errors.New("missing")),
			},
			want: ErrBackendUnavailable,
		},
		{
			name: "missing docker binary",
			config: Config{
				Platform: "darwin",
				LookPath: fakeLookPath(nil, errors.New("missing")),
			},
			want: ErrBackendUnavailable,
		},
		{
			name: "rootful podman",
			config: Config{
				Platform:   "linux",
				PodmanPath: "/usr/bin/podman",
			},
			runner: &fakeRunner{handler: infoHandler(`{"host":{"security":{"rootless":false},"cgroupVersion":"v2"}}`)},
			want:   ErrNotRootless,
		},
		{
			name: "podman cgroup v1",
			config: Config{
				Platform:   "linux",
				PodmanPath: "/usr/bin/podman",
			},
			runner: &fakeRunner{handler: infoHandler(`{"host":{"security":{"rootless":true},"cgroupVersion":"v1"}}`)},
			want:   ErrCgroupV1,
		},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			runner := tt.runner
			if runner == nil {
				runner = &fakeRunner{}
			}
			tt.config.Runner = runner
			_, _, err := Select(context.Background(), tt.config)
			if !errors.Is(err, tt.want) {
				t.Fatalf("Select() error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestSelectNeverFallsBackFromPodmanToDocker(t *testing.T) {
	runner := &fakeRunner{}
	config := Config{
		Platform: "linux",
		LookPath: fakeLookPath(map[string]string{"docker": "/usr/bin/docker"}, nil),
		Runner:   runner,
	}

	_, _, err := Select(context.Background(), config)
	if !errors.Is(err, ErrBackendUnavailable) {
		t.Fatalf("Select() error = %v, want ErrBackendUnavailable", err)
	}
	if len(runner.calls) != 0 {
		t.Fatalf("Select() runner calls = %#v, want no docker fallback probe", runner.calls)
	}
}

func TestSelectHonorsContextAndLookPath(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	_, _, err := Select(ctx, Config{Platform: "linux", PodmanPath: "/usr/bin/podman"})
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("Select(canceled) error = %v, want context.Canceled", err)
	}

	runner := &fakeRunner{handler: infoHandler(podmanInfoJSON)}
	runtime, info, err := Select(context.Background(), Config{
		Backend:  BackendPodman,
		Platform: "linux",
		Runner:   runner,
		LookPath: fakeLookPath(map[string]string{"podman": "/fake/podman"}, nil),
	})
	if err != nil {
		t.Fatalf("Select(lookpath) error = %v", err)
	}
	if runtime == nil || info.Backend != BackendPodman || runner.calls[0].Path != "/fake/podman" {
		t.Fatalf("Select(lookpath) = %#v, %#v, %#v", runtime, info, runner.calls)
	}
}

func TestRuntimeInfoAndContext(t *testing.T) {
	runner := &fakeRunner{}
	runtime := newTestRuntime(t, BackendPodman, runner, Info{Backend: BackendPodman, Version: "5"})
	info, err := runtime.Info(context.Background())
	if err != nil || info.Version != "5" {
		t.Fatalf("Info() = %#v, %v", info, err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if _, err := runtime.Info(ctx); !errors.Is(err, context.Canceled) {
		t.Fatalf("Info(canceled) error = %v, want context.Canceled", err)
	}
	if len(runner.calls) != 0 {
		t.Fatalf("Info() command calls = %#v, want cached info", runner.calls)
	}
}

func TestParseInfoTolerantAndInvalid(t *testing.T) {
	info, err := parseInfo(BackendPodman, []byte(podmanInfoJSON))
	if err != nil || !info.Rootless || info.CgroupVersion != "v2" || info.NetworkBackend != "netavark" {
		t.Fatalf("parseInfo(podman) = %#v, %v", info, err)
	}
	info, err = parseInfo(BackendDocker, []byte(dockerInfoJSON))
	if err != nil || !info.Rootless || info.CgroupVersion != "v2" || info.Version == "" {
		t.Fatalf("parseInfo(docker) = %#v, %v", info, err)
	}
	info, err = parseInfo(BackendDocker, []byte(`{"ServerVersion":"x"}`))
	if err != nil || info.Rootless || info.Version != "x" {
		t.Fatalf("parseInfo(tolerant) = %#v, %v", info, err)
	}
	for _, data := range [][]byte{[]byte("{"), []byte("null"), []byte("[]")} {
		if _, err := parseInfo(BackendPodman, data); !errors.Is(err, ErrInvalidOutput) {
			t.Fatalf("parseInfo(%q) error = %v, want ErrInvalidOutput", data, err)
		}
	}
}

func TestRunCLIRejectsEmptyPathAndExitCode(t *testing.T) {
	_, err := runCLI(context.Background(), &fakeRunner{}, BackendPodman, "", "info")
	if !errors.Is(err, ErrBackendUnavailable) {
		t.Fatalf("runCLI(empty path) error = %v, want ErrBackendUnavailable", err)
	}
	runner := &fakeRunner{handler: func(tools.Command) (tools.Result, error) {
		return tools.Result{ExitCode: 2, Stderr: []byte("boom")}, nil
	}}
	_, err = runCLI(context.Background(), runner, BackendPodman, "/usr/bin/podman", "info")
	if !errors.Is(err, ErrCommandFailed) {
		t.Fatalf("runCLI(exit) error = %v, want ErrCommandFailed", err)
	}
}
