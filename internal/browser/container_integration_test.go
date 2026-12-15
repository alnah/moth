//go:build oci

package browser

import (
	"context"
	"os"
	"runtime"
	"testing"
	"time"

	"github.com/alnah/skixx/internal/oci"
)

func TestDockerRuntimeNetworkOptional(t *testing.T) {
	if os.Getenv("SKIXX_OCI_DOCKER") != "1" {
		t.Skip("set SKIXX_OCI_DOCKER=1 to run real Docker network smoke test")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	containerRuntime, _, err := oci.Select(ctx, oci.Config{
		Backend:  oci.BackendDocker,
		Platform: runtime.GOOS,
	})
	if err != nil {
		t.Skipf("Docker unavailable: %v", err)
	}
	name := "skixx-test-network-" + ProfileHash("integration")[:12]
	if _, err := containerRuntime.EnsureNetwork(ctx, oci.NetworkSpec{
		Name: name, Internal: true, Labels: map[string]string{"skixx.managed": "true"},
	}); err != nil {
		t.Fatalf("EnsureNetwork() error = %v", err)
	}
	if err := containerRuntime.RemoveNetwork(ctx, name); err != nil {
		t.Fatalf("RemoveNetwork() error = %v", err)
	}
}
