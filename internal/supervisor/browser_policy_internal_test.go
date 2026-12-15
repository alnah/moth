package supervisor

import (
	"testing"

	"github.com/alnah/skixx/internal/browser"
)

func TestRequestPolicyForConfig(t *testing.T) {
	defaults := requestPolicyForConfig("", nil, nil)
	if defaults.Mode != browser.ModeReadOnly ||
		!defaults.AllowedMethod("GET").Allowed || defaults.AllowedMethod("POST").Allowed {
		t.Fatalf("default policy = %#v", defaults)
	}
	interactive := requestPolicyForConfig("interactive", nil, nil)
	if interactive.Mode != browser.ModeInteractive || !interactive.AllowedMethod("POST").Allowed {
		t.Fatalf("interactive policy = %#v", interactive)
	}
	approval := requestPolicyForConfig("approval", []string{"example.org"}, nil)
	if approval.Mode != browser.ModeApproval {
		t.Fatalf("approval policy mode = %q", approval.Mode)
	}
	if decision := approval.AllowAction(browser.ActionInput, "other.test"); decision.ApprovalRequired {
		t.Fatalf("approval input other host = %#v", decision)
	}
	if decision := approval.AllowAction(browser.ActionInput, "example.org"); !decision.ApprovalRequired {
		t.Fatalf("approval input host = %#v", decision)
	}
	critical := requestPolicyForConfig("approval", nil, []string{"input"})
	if decision := critical.AllowAction(browser.ActionInput, "other.test"); !decision.ApprovalRequired {
		t.Fatalf("critical input = %#v", decision)
	}
}

func TestProxyEnvironmentForConfig(t *testing.T) {
	env := proxyEnvironmentForConfig([]string{"example.org", "api.example.org"}, []int{443, 8443})
	if env["SKIXX_EGRESS_ALLOW_HOSTS"] != "example.org,api.example.org" {
		t.Fatalf("allow hosts env = %q", env["SKIXX_EGRESS_ALLOW_HOSTS"])
	}
	if env["SKIXX_EGRESS_ALLOW_PORTS"] != "443,8443" {
		t.Fatalf("allow ports env = %q", env["SKIXX_EGRESS_ALLOW_PORTS"])
	}
	if proxyEnvironmentForConfig(nil, nil) != nil {
		t.Fatal("empty proxy env should be nil")
	}
}
