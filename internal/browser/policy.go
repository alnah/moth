package browser

import (
	"context"
	"net/url"
	"strings"

	"github.com/alnah/skixx/internal/audit"
)

// Mode is the browser capability policy mode.
type Mode string

const (
	// ModeReadOnly allows navigation and read-only inspection; mutating actions are denied.
	ModeReadOnly Mode = "readonly"
	// ModeInteractive allows mutating HTTP methods, input, and downloads.
	ModeInteractive Mode = "interactive"
	// ModeApproval requires approval for configured hosts and critical actions.
	ModeApproval Mode = "approval"
)

// Action is one browser capability subject to policy.
type Action string

const (
	// ActionOpen opens a page.
	ActionOpen Action = "open"
	// ActionClick clicks an element.
	ActionClick Action = "click"
	// ActionInput types text into an element.
	ActionInput Action = "input"
	// ActionDownload captures a download.
	ActionDownload Action = "download"
	// ActionConnect connects to an external browser.
	ActionConnect Action = "connect"
	// ActionScreenshot captures a screenshot.
	ActionScreenshot Action = "screenshot"
	// ActionPDF captures a PDF.
	ActionPDF Action = "pdf"
)

// ClickTarget describes the policy-relevant shape of a click target.
type ClickTarget struct {
	Tag      string
	Href     string
	Type     string
	InForm   bool
	Download bool
}

// ApprovalRequest is the policy approval prompt contract.
type ApprovalRequest = audit.ApprovalRequest

// Approver decides whether an action may proceed.
type Approver = audit.Approver

type approvalContextKey struct{}

// WithApproval marks an authenticated approval decision in a request context.
func WithApproval(ctx context.Context) context.Context {
	return context.WithValue(ctx, approvalContextKey{}, true)
}

// ApprovalGranted reports whether the context carries an authenticated approval.
func ApprovalGranted(ctx context.Context) bool {
	approved, _ := ctx.Value(approvalContextKey{}).(bool)
	return approved
}

// Decision is the result of one policy evaluation.
type Decision struct {
	Allowed          bool
	ApprovalRequired bool
	Reason           string
}

// RequestPolicy enforces one browser mode.
//
// The zero value denies everything. Use one of the constructors.
type RequestPolicy struct {
	Mode            Mode
	Methods         map[string]struct{}
	AllowWebSockets bool
	AllowDownloads  bool
	ApprovalHosts   []string
	CriticalActions map[Action]struct{}
}

// ReadOnlyRequestPolicy returns the default safe policy: GET, HEAD, and OPTIONS
// requests plus open, screenshot, and PDF actions; click, input, download, and
// WebSocket capabilities are denied.
func ReadOnlyRequestPolicy() RequestPolicy {
	return RequestPolicy{
		Mode:            ModeReadOnly,
		Methods:         methodSet("GET", "HEAD", "OPTIONS"),
		AllowWebSockets: false,
		AllowDownloads:  false,
		CriticalActions: map[Action]struct{}{},
	}
}

// InteractiveRequestPolicy allows local mutation and downloads without approval.
func InteractiveRequestPolicy() RequestPolicy {
	return RequestPolicy{
		Mode:            ModeInteractive,
		Methods:         methodSet("GET", "HEAD", "OPTIONS", "POST", "PUT", "PATCH", "DELETE"),
		AllowWebSockets: true,
		AllowDownloads:  true,
		CriticalActions: map[Action]struct{}{},
	}
}

// ApprovalRequestPolicy requires approval for configured hosts and critical actions.
func ApprovalRequestPolicy() RequestPolicy {
	return RequestPolicy{
		Mode:            ModeApproval,
		Methods:         methodSet("GET", "HEAD", "OPTIONS", "POST", "PUT", "PATCH", "DELETE"),
		AllowWebSockets: true,
		AllowDownloads:  true,
		CriticalActions: map[Action]struct{}{},
	}
}

// WithApprovalHosts returns a policy with normalized approval hosts.
func (policy RequestPolicy) WithApprovalHosts(hosts ...string) RequestPolicy {
	policy.ApprovalHosts = append([]string(nil), hosts...)
	return policy
}

// WithCriticalActions returns a policy with the given critical actions.
func (policy RequestPolicy) WithCriticalActions(actions ...Action) RequestPolicy {
	policy.CriticalActions = make(map[Action]struct{}, len(actions))
	for _, action := range actions {
		policy.CriticalActions[action] = struct{}{}
	}
	return policy
}

// AllowedMethod evaluates an HTTP method.
func (policy RequestPolicy) AllowedMethod(method string) Decision {
	if policy.Mode == "" {
		return denied("policy_mode_missing")
	}
	method = strings.ToUpper(strings.TrimSpace(method))
	if _, ok := policy.Methods[method]; !ok {
		return denied("method_not_allowed")
	}
	return allowed("method_allowed")
}

// AllowWebSocket evaluates WebSocket capability.
func (policy RequestPolicy) AllowWebSocket() Decision {
	switch policy.Mode {
	case ModeReadOnly:
		return denied("websocket_readonly")
	case ModeInteractive:
		if !policy.AllowWebSockets {
			return denied("websocket_disabled")
		}
		return allowed("websocket_allowed")
	case ModeApproval:
		if !policy.AllowWebSockets {
			return denied("websocket_disabled")
		}
		return allowedWithApproval("websocket_requires_approval")
	default:
		return denied("policy_mode_missing")
	}
}

// AllowClick evaluates a click target.
//
// ModeReadOnly allows HTTP(S) links and local UI controls; submits, downloads,
// and other targets are denied.
func (policy RequestPolicy) AllowClick(target ClickTarget) Decision {
	if policy.Mode == "" {
		return denied("policy_mode_missing")
	}
	submit := isSubmitTarget(target)
	link := isHTTPLink(target)
	localUI := isLocalUI(target)
	if policy.Mode == ModeReadOnly {
		if target.Download {
			return denied("download_readonly")
		}
		if submit {
			return denied("submit_readonly")
		}
		if link || localUI {
			return allowed("click_local_ui")
		}
		return denied("click_target_not_safe")
	}
	if target.Download && !policy.AllowDownloads {
		return denied("download_disabled")
	}
	if policy.Mode == ModeApproval && (submit || target.Download || policy.approvalHost(linkHost(target))) {
		return allowedWithApproval("click_requires_approval")
	}
	return allowed("click_allowed")
}

// AllowAction evaluates an action, optionally for a destination host.
//
// ModeReadOnly allows open, screenshot, and PDF, and denies click, input, and
// download. ActionConnect is always human-only; approval may be required.
func (policy RequestPolicy) AllowAction(action Action, host string) Decision {
	if policy.Mode == "" {
		return denied("policy_mode_missing")
	}
	if action == ActionConnect {
		if policy.Mode == ModeApproval && (policy.criticalAction(action) || policy.approvalHost(host)) {
			return allowedWithApproval("connect_requires_approval")
		}
		return denied("connect_human_only")
	}
	if policy.Mode == ModeReadOnly {
		return readonlyActionDecision(action)
	}
	if action == ActionDownload && !policy.AllowDownloads {
		return denied("download_disabled")
	}
	if policy.Mode == ModeApproval {
		switch action {
		case ActionOpen, ActionClick, ActionInput, ActionDownload, ActionScreenshot, ActionPDF:
			if policy.approvalHost(host) || policy.criticalAction(action) {
				return allowedWithApproval("action_requires_approval")
			}
		default:
			return denied("action_not_allowed")
		}
	}
	switch action {
	case ActionOpen, ActionClick, ActionInput, ActionDownload, ActionScreenshot, ActionPDF:
		return allowed("action_allowed")
	default:
		return denied("action_not_allowed")
	}
}

// Decide is an alias for AllowAction.
func (policy RequestPolicy) Decide(action Action, host string) Decision {
	return policy.AllowAction(action, host)
}

// readonlyActionDecision evaluates one action under ModeReadOnly.
//
// Denial reasons follow the <capability>_readonly convention.
func readonlyActionDecision(action Action) Decision {
	switch action {
	case ActionOpen, ActionScreenshot, ActionPDF:
		return allowed("readonly_action_allowed")
	case ActionClick:
		return denied("click_readonly")
	case ActionInput:
		return denied("input_readonly")
	case ActionDownload:
		return denied("download_readonly")
	default:
		return denied("action_not_allowed")
	}
}

func methodSet(methods ...string) map[string]struct{} {
	set := make(map[string]struct{}, len(methods))
	for _, method := range methods {
		set[method] = struct{}{}
	}
	return set
}

func isSubmitTarget(target ClickTarget) bool {
	tag := strings.ToLower(strings.TrimSpace(target.Tag))
	typeName := strings.ToLower(strings.TrimSpace(target.Type))
	switch tag {
	case "button":
		return typeName == "submit" || (typeName == "" && target.InForm)
	case "input":
		return typeName == "submit" || typeName == "image"
	default:
		return false
	}
}

func isHTTPLink(target ClickTarget) bool {
	if strings.ToLower(strings.TrimSpace(target.Tag)) != "a" || target.Download {
		return false
	}
	parsed, err := url.Parse(strings.TrimSpace(target.Href))
	if err != nil {
		return false
	}
	return parsed.Scheme == "http" || parsed.Scheme == "https"
}

func isLocalUI(target ClickTarget) bool {
	tag := strings.ToLower(strings.TrimSpace(target.Tag))
	if tag == "button" {
		return !isSubmitTarget(target)
	}
	if tag == "input" {
		switch strings.ToLower(strings.TrimSpace(target.Type)) {
		case "button", "checkbox", "radio":
			return true
		default:
			return false
		}
	}
	return target.Tag == "" && target.Href == ""
}

func linkHost(target ClickTarget) string {
	parsed, err := url.Parse(strings.TrimSpace(target.Href))
	if err != nil {
		return ""
	}
	return parsed.Hostname()
}

func (policy RequestPolicy) approvalHost(host string) bool {
	host = normalizePolicyHost(host)
	if host == "" {
		return false
	}
	for _, allowed := range policy.ApprovalHosts {
		if normalizePolicyHost(allowed) == host {
			return true
		}
	}
	return false
}

func (policy RequestPolicy) criticalAction(action Action) bool {
	_, ok := policy.CriticalActions[action]
	return ok
}

func normalizePolicyHost(host string) string {
	return strings.TrimSuffix(strings.ToLower(strings.TrimSpace(host)), ".")
}

func allowed(reason string) Decision {
	return Decision{Allowed: true, Reason: reason}
}

func allowedWithApproval(reason string) Decision {
	return Decision{Allowed: true, ApprovalRequired: true, Reason: reason}
}

func denied(reason string) Decision {
	return Decision{Allowed: false, Reason: reason}
}
