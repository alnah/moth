package cli

import "testing"

func TestEgressPolicyFromEnvironment(t *testing.T) {
	t.Setenv("SKIXX_EGRESS_ALLOW_HOSTS", "example.org, API.example.org")
	t.Setenv("SKIXX_EGRESS_ALLOW_PORTS", "443,8080,99999")
	policy := egressPolicyFromEnvironment()
	if len(policy.AllowHosts) != 2 || policy.AllowHosts[0] != "example.org" || policy.AllowHosts[1] != "API.example.org" {
		t.Fatalf("AllowHosts = %#v", policy.AllowHosts)
	}
	if len(policy.AllowPorts) != 2 || policy.AllowPorts[0] != 443 || policy.AllowPorts[1] != 8080 {
		t.Fatalf("AllowPorts = %#v", policy.AllowPorts)
	}
}

func TestEgressProxyCommandIsInternalAndFlagless(t *testing.T) {
	root := NewRootCommand(defaultTestDependencies())
	command := findChildCommand(t, root, "egress-proxy")
	if !command.Hidden {
		t.Fatal("egress-proxy command is visible")
	}
	if command.Flags().HasFlags() {
		t.Fatalf("egress-proxy exposes flags: %#v", command.Flags())
	}
}
