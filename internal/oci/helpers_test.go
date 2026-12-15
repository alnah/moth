package oci

import (
	"context"
	"errors"
	"fmt"
	"testing"

	"github.com/alnah/skixx/internal/tools"
)

const podmanInfoJSON = `{
	"version": {"Version": "5.2.0"},
	"host": {
		"security": {"rootless": true},
		"cgroupVersion": "v2",
		"networkBackend": "netavark"
	}
}`

const dockerInfoJSON = `{
	"ServerVersion": "27.0.0",
	"CgroupVersion": "2",
	"SecurityOptions": ["name=rootless"],
	"Plugins": {"Network": ["bridge"]}
}`

type fakeRunner struct {
	calls   []tools.Command
	handler func(tools.Command) (tools.Result, error)
}

func (runner *fakeRunner) Run(ctx context.Context, command tools.Command) (tools.Result, error) {
	if err := ctx.Err(); err != nil {
		return tools.Result{}, err
	}
	runner.calls = append(runner.calls, command)
	if runner.handler != nil {
		return runner.handler(command)
	}
	return tools.Result{}, nil
}

func (runner *fakeRunner) lastArgs() []string {
	if len(runner.calls) == 0 {
		return nil
	}
	return runner.calls[len(runner.calls)-1].Args
}

func infoHandler(info string) func(tools.Command) (tools.Result, error) {
	return func(command tools.Command) (tools.Result, error) {
		if len(command.Args) < 2 || command.Args[0] != "info" {
			return tools.Result{}, fmt.Errorf("unexpected command: %v", command.Args)
		}
		return tools.Result{Stdout: []byte(info)}, nil
	}
}

func fakeLookPath(paths map[string]string, err error) func(string) (string, error) {
	return func(name string) (string, error) {
		if err != nil {
			return "", err
		}
		path, ok := paths[name]
		if !ok {
			return "", errors.New("not found")
		}
		return path, nil
	}
}

func newTestRuntime(t *testing.T, backend Backend, runner *fakeRunner, info Info) *cliRuntime {
	t.Helper()
	return newCLIRuntime(backend, "/usr/bin/"+string(backend), runner, info)
}

func testContainerSpec() ContainerSpec {
	return ContainerSpec{
		Name:      "skixx-browser-default",
		Image:     "skixx/browser:test",
		Command:   []string{"--headless"},
		Env:       map[string]string{"B": "2", "A": "1"},
		Labels:    map[string]string{"skixx.managed": "true", "skixx.scope": "local"},
		User:      "1000:1000",
		UserNS:    "keep-id",
		ReadOnly:  true,
		PidsLimit: 512,
		CapDrop:   []string{"ALL"},
		SecurityOpts: []string{
			"no-new-privileges",
			"seccomp=/etc/skixx/seccomp.json",
		},
		Init:     true,
		ShmSize:  1024,
		Networks: []string{"skixx-internal"},
		Publish:  []PortBinding{{HostIP: "127.0.0.1", HostPort: 0, ContainerPort: 9222, Protocol: "tcp"}},
		Mounts:   []Mount{{Type: "volume", Source: "skixx-profile", Destination: "/home/skixx", ReadOnly: false}},
		Tmpfs:    []Tmpfs{{Destination: "/tmp", Size: 4096}},
	}
}
