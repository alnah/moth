package supervisor

import (
	"testing"

	"github.com/alnah/moth/internal/browser"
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
