//nolint:lll // Table-driven policy assertions keep subjects and decisions explicit.
package browser

import (
	"strings"
	"testing"
)

func TestReadOnlyRequestPolicyMethods(t *testing.T) {
	policy := ReadOnlyRequestPolicy()
	for _, method := range []string{"GET", "HEAD", "OPTIONS", "get", " Head "} {
		if decision := policy.AllowedMethod(method); !decision.Allowed || decision.ApprovalRequired {
			t.Fatalf("AllowedMethod(%q) = %#v, want allowed", method, decision)
		}
	}
	for _, method := range []string{"POST", "PUT", "PATCH", "DELETE", "TRACE", ""} {
		if decision := policy.AllowedMethod(method); decision.Allowed {
			t.Fatalf("AllowedMethod(%q) = %#v, want denied", method, decision)
		}
	}
	if decision := (RequestPolicy{}).AllowedMethod("GET"); decision.Allowed {
		t.Fatalf("zero policy = %#v, want denied", decision)
	}
}

func TestInteractiveAndApprovalMethods(t *testing.T) {
	interactive := InteractiveRequestPolicy()
	for _, method := range []string{"GET", "POST", "PUT", "PATCH", "DELETE"} {
		decision := interactive.AllowedMethod(method)
		if !decision.Allowed || decision.ApprovalRequired {
			t.Fatalf("interactive AllowedMethod(%q) = %#v", method, decision)
		}
	}
	approval := ApprovalRequestPolicy()
	for _, method := range []string{"POST", "PUT", "PATCH", "DELETE"} {
		decision := approval.AllowedMethod(method)
		if !decision.Allowed || decision.ApprovalRequired {
			t.Fatalf("approval AllowedMethod(%q) = %#v, want allowed without host decision", method, decision)
		}
	}
	if decision := approval.AllowedMethod("GET"); !decision.Allowed || decision.ApprovalRequired {
		t.Fatalf("approval GET = %#v", decision)
	}
}

func TestRequestPolicyWebSockets(t *testing.T) {
	if decision := ReadOnlyRequestPolicy().AllowWebSocket(); decision.Allowed {
		t.Fatalf("readonly websocket = %#v", decision)
	}
	if decision := InteractiveRequestPolicy().AllowWebSocket(); !decision.Allowed || decision.ApprovalRequired {
		t.Fatalf("interactive websocket = %#v", decision)
	}
	if decision := ApprovalRequestPolicy().AllowWebSocket(); !decision.Allowed || !decision.ApprovalRequired {
		t.Fatalf("approval websocket = %#v", decision)
	}
	disabled := InteractiveRequestPolicy()
	disabled.AllowWebSockets = false
	if decision := disabled.AllowWebSocket(); decision.Allowed {
		t.Fatalf("disabled websocket = %#v", decision)
	}
}

func TestReadOnlyClickPolicy(t *testing.T) {
	policy := ReadOnlyRequestPolicy()
	tests := []struct {
		name    string
		target  ClickTarget
		allowed bool
	}{
		{name: "http link", target: ClickTarget{Tag: "a", Href: "https://example.test/page"}, allowed: true},
		{name: "local button", target: ClickTarget{Tag: "button", Type: "button"}, allowed: true},
		{name: "local checkbox", target: ClickTarget{Tag: "input", Type: "checkbox"}, allowed: true},
		{name: "submit button", target: ClickTarget{Tag: "button", Type: "submit", InForm: true}, allowed: false},
		{name: "implicit submit", target: ClickTarget{Tag: "button", InForm: true}, allowed: false},
		{name: "input submit", target: ClickTarget{Tag: "input", Type: "submit"}, allowed: false},
		{name: "download link", target: ClickTarget{Tag: "a", Href: "https://example.test/file", Download: true}, allowed: false},
		{name: "javascript link", target: ClickTarget{Tag: "a", Href: "javascript:alert(1)"}, allowed: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := policy.AllowClick(tt.target); got.Allowed != tt.allowed {
				t.Fatalf("AllowClick() = %#v, want allowed=%v", got, tt.allowed)
			}
		})
	}
}

func TestInteractiveAndApprovalClickPolicy(t *testing.T) {
	interactive := InteractiveRequestPolicy()
	submit := ClickTarget{Tag: "button", Type: "submit", InForm: true}
	if decision := interactive.AllowClick(submit); !decision.Allowed || decision.ApprovalRequired {
		t.Fatalf("interactive submit = %#v", decision)
	}
	download := ClickTarget{Tag: "a", Href: "https://example.test/file", Download: true}
	if decision := interactive.AllowClick(download); !decision.Allowed || decision.ApprovalRequired {
		t.Fatalf("interactive download = %#v", decision)
	}
	interactive.AllowDownloads = false
	if decision := interactive.AllowClick(download); decision.Allowed {
		t.Fatalf("interactive disabled download = %#v", decision)
	}

	approval := ApprovalRequestPolicy().WithApprovalHosts("Example.ORG.")
	if decision := approval.AllowClick(ClickTarget{Tag: "a", Href: "https://example.org/account"}); !decision.Allowed || !decision.ApprovalRequired {
		t.Fatalf("approval host link = %#v", decision)
	}
	if decision := approval.AllowClick(ClickTarget{Tag: "a", Href: "https://other.test/page"}); !decision.Allowed || decision.ApprovalRequired {
		t.Fatalf("non-approval link = %#v", decision)
	}
	if decision := approval.AllowClick(submit); !decision.Allowed || !decision.ApprovalRequired {
		t.Fatalf("approval submit = %#v", decision)
	}
}

func TestRequestPolicyActions(t *testing.T) {
	tests := []struct {
		name     string
		policy   RequestPolicy
		action   Action
		host     string
		allowed  bool
		approval bool
	}{
		{name: "readonly open", policy: ReadOnlyRequestPolicy(), action: ActionOpen, allowed: true},
		{name: "readonly screenshot", policy: ReadOnlyRequestPolicy(), action: ActionScreenshot, allowed: true},
		{name: "readonly pdf", policy: ReadOnlyRequestPolicy(), action: ActionPDF, allowed: true},
		{name: "readonly click", policy: ReadOnlyRequestPolicy(), action: ActionClick, allowed: false},
		{name: "readonly input", policy: ReadOnlyRequestPolicy(), action: ActionInput, allowed: false},
		{name: "readonly download", policy: ReadOnlyRequestPolicy(), action: ActionDownload, allowed: false},
		{name: "readonly connect", policy: ReadOnlyRequestPolicy(), action: ActionConnect, allowed: false},
		{name: "interactive input", policy: InteractiveRequestPolicy(), action: ActionInput, allowed: true},
		{name: "interactive download", policy: InteractiveRequestPolicy(), action: ActionDownload, allowed: true},
		{name: "interactive connect", policy: InteractiveRequestPolicy(), action: ActionConnect, allowed: false},
		{name: "approval input", policy: ApprovalRequestPolicy(), action: ActionInput, allowed: true},
		{name: "approval download", policy: ApprovalRequestPolicy(), action: ActionDownload, allowed: true},
		{name: "approval critical input", policy: ApprovalRequestPolicy().WithCriticalActions(ActionInput), action: ActionInput, allowed: true, approval: true},
		{name: "approval critical download", policy: ApprovalRequestPolicy().WithCriticalActions(ActionDownload), action: ActionDownload, allowed: true, approval: true},
		{name: "approval host input", policy: ApprovalRequestPolicy().WithApprovalHosts("example.org"), action: ActionInput, host: "example.org", allowed: true, approval: true},
		{name: "approval host open", policy: ApprovalRequestPolicy().WithApprovalHosts("example.org"), action: ActionOpen, host: "example.org", allowed: true, approval: true},
		{name: "approval critical pdf", policy: ApprovalRequestPolicy().WithCriticalActions(ActionPDF), action: ActionPDF, allowed: true, approval: true},
		{name: "approval other open", policy: ApprovalRequestPolicy().WithApprovalHosts("example.org"), action: ActionOpen, host: "other.test", allowed: true},
		{name: "unknown action", policy: InteractiveRequestPolicy(), action: Action("teleport"), allowed: false},
		{name: "zero policy", policy: RequestPolicy{}, action: ActionOpen, allowed: false},
		{name: "interactive connect denied", policy: InteractiveRequestPolicy(), action: ActionConnect, allowed: false},
		{name: "approval connect denied", policy: ApprovalRequestPolicy(), action: ActionConnect, allowed: false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			decision := tt.policy.Decide(tt.action, tt.host)
			if decision.Allowed != tt.allowed || decision.ApprovalRequired != tt.approval {
				t.Fatalf("Decide() = %#v, want allowed=%v approval=%v", decision, tt.allowed, tt.approval)
			}
			if decision.Reason == "" {
				t.Fatal("Decision.Reason is empty")
			}
		})
	}
}

func TestReadOnlyActionClickDenied(t *testing.T) {
	policy := ReadOnlyRequestPolicy()
	for _, host := range []string{"", "example.test"} {
		t.Run("host="+host, func(t *testing.T) {
			decision := policy.AllowAction(ActionClick, host)
			if decision.Allowed || decision.ApprovalRequired {
				t.Fatalf("readonly AllowAction(click, %q) = %#v, want denied", host, decision)
			}
			if !strings.Contains(strings.ToLower(decision.Reason), "readonly") {
				t.Fatalf("readonly AllowAction(click, %q) reason = %q, want explicit readonly reason", host, decision.Reason)
			}
		})
	}
}

func TestReadOnlyClickActionRefusesHTTPLinkDestination(t *testing.T) {
	policy := ReadOnlyRequestPolicy()
	if decision := policy.AllowAction(ActionClick, "example.test"); decision.Allowed {
		t.Fatalf("readonly AllowAction(click, http link host) = %#v, want denied", decision)
	}
}

func TestInteractiveAndApprovalActionClickUnchanged(t *testing.T) {
	if decision := InteractiveRequestPolicy().AllowAction(ActionClick, "example.test"); !decision.Allowed || decision.ApprovalRequired {
		t.Fatalf("interactive AllowAction(click) = %#v, want allowed without approval", decision)
	}
	if decision := ApprovalRequestPolicy().AllowAction(ActionClick, "other.test"); !decision.Allowed || decision.ApprovalRequired {
		t.Fatalf("approval AllowAction(click, other host) = %#v, want allowed without approval", decision)
	}
	hostApproval := ApprovalRequestPolicy().WithApprovalHosts("example.org")
	if decision := hostApproval.AllowAction(ActionClick, "example.org"); !decision.Allowed || !decision.ApprovalRequired {
		t.Fatalf("approval AllowAction(click, approval host) = %#v, want approval", decision)
	}
	critical := ApprovalRequestPolicy().WithCriticalActions(ActionClick)
	if decision := critical.AllowAction(ActionClick, "other.test"); !decision.Allowed || !decision.ApprovalRequired {
		t.Fatalf("approval AllowAction(click, critical action) = %#v, want approval", decision)
	}
}

func TestRequestPolicyDisabledDownload(t *testing.T) {
	policy := InteractiveRequestPolicy()
	policy.AllowDownloads = false
	if decision := policy.AllowAction(ActionDownload, ""); decision.Allowed {
		t.Fatalf("disabled download = %#v", decision)
	}
}

func TestRequestPolicyRemainingBranches(t *testing.T) {
	if decision := (RequestPolicy{}).AllowWebSocket(); decision.Allowed {
		t.Fatalf("zero websocket = %#v", decision)
	}
	if decision := (RequestPolicy{}).AllowClick(ClickTarget{}); decision.Allowed {
		t.Fatalf("zero click = %#v", decision)
	}
	if decision := (RequestPolicy{}).AllowAction(ActionOpen, ""); decision.Allowed {
		t.Fatalf("zero action = %#v", decision)
	}
	approval := ApprovalRequestPolicy().WithCriticalActions(ActionConnect)
	if decision := approval.AllowAction(ActionConnect, "example.test"); !decision.Allowed || !decision.ApprovalRequired {
		t.Fatalf("critical connect = %#v", decision)
	}
	if decision := ApprovalRequestPolicy().AllowAction(ActionConnect, ""); decision.Allowed {
		t.Fatalf("non-critical connect = %#v", decision)
	}
	disabled := ApprovalRequestPolicy()
	disabled.AllowDownloads = false
	if decision := disabled.AllowAction(ActionDownload, ""); decision.Allowed {
		t.Fatalf("approval disabled download = %#v", decision)
	}
	if decision := ReadOnlyRequestPolicy().AllowClick(ClickTarget{Tag: "a", Href: "http://[::1"}); decision.Allowed {
		t.Fatalf("invalid link = %#v", decision)
	}
	if decision := ReadOnlyRequestPolicy().AllowClick(ClickTarget{Tag: "div"}); decision.Allowed {
		t.Fatalf("unknown click = %#v", decision)
	}
}
