package browser

import (
	"context"
	"errors"
	"sync"
	"time"

	"github.com/alnah/moth/internal/oci"
)

type fakeOCIRuntime struct {
	mu sync.Mutex

	info           oci.Info
	infoErr        error
	ensureErr      error
	createErr      error
	startErr       error
	inspectErr     error
	stopErr        error
	removeErr      error
	networkSpecs   []oci.NetworkSpec
	containerSpecs []oci.ContainerSpec
	containers     []oci.Container
	started        []string
	stopped        []string
	removed        []string
	inspected      []string
	networks       []string
	containerState oci.ContainerState
}

func (runtime *fakeOCIRuntime) Info(context.Context) (oci.Info, error) {
	return runtime.info, runtime.infoErr
}

func (runtime *fakeOCIRuntime) EnsureNetwork(_ context.Context, spec oci.NetworkSpec) (oci.Network, error) {
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	runtime.networkSpecs = append(runtime.networkSpecs, spec)
	if runtime.ensureErr != nil {
		return oci.Network{}, runtime.ensureErr
	}
	return oci.Network{ID: "network-id", Name: spec.Name}, nil
}

func (runtime *fakeOCIRuntime) RemoveNetwork(_ context.Context, name string) error {
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	runtime.networks = append(runtime.networks, name)
	return nil
}

func (runtime *fakeOCIRuntime) ListContainers(context.Context, oci.LabelSelector) ([]oci.ContainerState, error) {
	return nil, nil
}

func (runtime *fakeOCIRuntime) CreateContainer(_ context.Context, spec oci.ContainerSpec) (oci.Container, error) {
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	runtime.containerSpecs = append(runtime.containerSpecs, spec)
	if runtime.createErr != nil {
		return oci.Container{}, runtime.createErr
	}
	container := oci.Container{ID: "container-id", Name: spec.Name}
	runtime.containers = append(runtime.containers, container)
	return container, nil
}

func (runtime *fakeOCIRuntime) StartContainer(_ context.Context, id string) error {
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	runtime.started = append(runtime.started, id)
	return runtime.startErr
}

func (runtime *fakeOCIRuntime) InspectContainer(_ context.Context, id string) (oci.ContainerState, error) {
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	runtime.inspected = append(runtime.inspected, id)
	return runtime.containerState, runtime.inspectErr
}

func (runtime *fakeOCIRuntime) StopContainer(_ context.Context, id string, _ time.Duration) error {
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	runtime.stopped = append(runtime.stopped, id)
	return runtime.stopErr
}

func (runtime *fakeOCIRuntime) RemoveContainer(_ context.Context, id string) error {
	runtime.mu.Lock()
	defer runtime.mu.Unlock()
	runtime.removed = append(runtime.removed, id)
	return runtime.removeErr
}

var _ oci.Runtime = (*fakeOCIRuntime)(nil)

var errFakeRuntime = errors.New("fake runtime error")
