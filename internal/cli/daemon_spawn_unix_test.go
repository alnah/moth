//go:build !windows

package cli

import "testing"

func TestDaemonSpawnUsesSetsid(t *testing.T) {
	attributes := daemonSysProcAttr()
	if !attributes.Setsid {
		t.Fatal("daemonSysProcAttr().Setsid = false, want detached session")
	}
}
