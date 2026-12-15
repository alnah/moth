package supervisor

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/url"
	"strings"
	"time"

	"github.com/alnah/skixx/internal/audit"
	"github.com/alnah/skixx/internal/browser"
)

type auditSubject struct {
	action    string
	policy    browser.Action
	hasPolicy bool
	scope     string
	profile   string
	session   string
	pageID    string
	host      string
	url       string
}

var sensitiveAuditMethods = map[string]struct{}{
	MethodBrowserStart: {}, MethodBrowserOpen: {}, MethodBrowserClick: {},
	MethodBrowserInput: {}, MethodBrowserDownload: {}, MethodBrowserConnect: {},
	MethodBrowserScreenshot: {}, MethodBrowserPDF: {}, MethodBrowserMetadata: {},
}

func (server *Server) preAudit(
	ctx context.Context,
	metadata requestMetadata,
	call Call,
) (context.Context, error) {
	if _, sensitive := sensitiveAuditMethods[call.Method]; !sensitive {
		return ctx, nil
	}
	subject := auditSubjectFor(call)
	decision := server.auditPolicyDecision(subject)
	if !decision.Allowed {
		if server.audit != nil {
			if recordErr := server.recordAudit(ctx, metadata, call, subject, audit.Event{
				Result: "denied", Reason: decision.Reason, Decision: "deny",
			}); recordErr != nil {
				return ctx, fmt.Errorf("%w: %w", audit.ErrUnavailable, recordErr)
			}
		}
		return ctx, fmt.Errorf("%w: %s", browser.ErrPolicyDenied, decision.Reason)
	}
	if decision.ApprovalRequired {
		now := server.clock()
		expiry, valid := approvalTokenExpiry(server.token, call, now)
		if !valid || !server.consumeApproval(call.ApprovalToken, expiry, now) {
			if server.audit != nil {
				if recordErr := server.recordAudit(ctx, metadata, call, subject, audit.Event{
					Result: "approval_required", Reason: decision.Reason, Decision: "approval_required",
				}); recordErr != nil {
					return ctx, fmt.Errorf("%w: %w", audit.ErrUnavailable, recordErr)
				}
			}
			return ctx, fmt.Errorf("%w: %s", browser.ErrApprovalRequired, decision.Reason)
		}
		if server.audit != nil {
			if recordErr := server.recordAudit(ctx, metadata, call, subject, audit.Event{
				Result: "approved", Reason: decision.Reason, Decision: "approved",
			}); recordErr != nil {
				return ctx, fmt.Errorf("%w: %w", audit.ErrUnavailable, recordErr)
			}
		}
		return browser.WithApproval(ctx), nil
	}
	if server.audit != nil {
		event := audit.Event{Result: "intent", Reason: decision.Reason, Decision: "allow"}
		if err := server.recordAudit(ctx, metadata, call, subject, event); err != nil {
			return ctx, fmt.Errorf("%w: %w", audit.ErrUnavailable, err)
		}
	}
	return ctx, nil
}
func (server *Server) consumeApproval(token string, expiry time.Time, now time.Time) bool {
	server.approvalMu.Lock()
	defer server.approvalMu.Unlock()
	for value, until := range server.approvalSeen {
		if !until.After(now) {
			delete(server.approvalSeen, value)
		}
	}
	if _, used := server.approvalSeen[token]; used {
		return false
	}
	server.approvalSeen[token] = expiry
	return true
}

func (server *Server) postAudit(
	ctx context.Context,
	metadata requestMetadata,
	call Call,
	started time.Time,
	runErr error,
) {
	if server.audit == nil {
		return
	}
	subject := auditSubjectFor(call)
	decision := server.auditPolicyDecision(subject)
	event := audit.Event{
		Result:     "ok",
		Decision:   "allow",
		DurationMS: time.Since(started).Milliseconds(),
		Reason:     decision.Reason,
	}
	if decision.ApprovalRequired {
		if browser.ApprovalGranted(ctx) {
			event.Decision = "approved"
		} else {
			event.Decision = "approval_required"
		}
	}
	if runErr != nil {
		event.Result = "error"
		event.Decision = "deny"
		event.Reason = auditErrorReason(runErr)
	}
	if err := server.recordAudit(ctx, metadata, call, subject, event); err != nil {
		server.logger.Warn("browser audit write failed", "method", call.Method)
	}
}

func (server *Server) recordAudit(
	ctx context.Context,
	metadata requestMetadata,
	call Call,
	subject auditSubject,
	event audit.Event,
) error {
	event.Time = server.clock().UTC()
	event.Action = subject.action
	event.Method = call.Method
	event.Scope = subject.scope
	event.Profile = subject.profile
	event.Session = subject.session
	event.PageID = subject.pageID
	event.Host = subject.host
	event.URL = subject.url
	event.Mode = string(server.policy.Mode)
	event = event.Sanitized()
	// Scope/profile metadata can come from request headers when params omit them.
	if event.Scope == "" {
		event.Scope = "auto"
	}
	_ = metadata
	return server.audit.Record(ctx, event)
}

func (server *Server) auditPolicyDecision(subject auditSubject) browser.Decision {
	if !subject.hasPolicy || server.policy.Mode == "" {
		return browser.Decision{Allowed: true, Reason: "policy_not_configured"}
	}
	return server.policy.AllowAction(subject.policy, subject.host)
}

func auditErrorReason(err error) string {
	switch {
	case errors.Is(err, browser.ErrPolicyDenied):
		return "policy_denied"
	case errors.Is(err, browser.ErrApprovalRequired):
		return "approval_required"
	case errors.Is(err, audit.ErrUnavailable):
		return "audit_unavailable"
	default:
		return "method_failed"
	}
}

//nolint:gocyclo // Explicit method-to-audit-subject mapping keeps wire fields visible.
func auditSubjectFor(call Call) auditSubject {
	subject := auditSubject{action: call.Method}
	switch call.Method {
	case MethodBrowserStart:
		var params BrowserStartParams
		_ = json.Unmarshal(call.Params, &params)
		subject.action, subject.scope, subject.profile = "start", params.Scope, params.Profile
	case MethodBrowserStop:
		var params BrowserStopParams
		_ = json.Unmarshal(call.Params, &params)
		subject.action, subject.scope, subject.profile = "stop", params.Scope, params.Profile
	case MethodBrowserStatus:
		var params BrowserStatusParams
		_ = json.Unmarshal(call.Params, &params)
		subject.action, subject.scope, subject.profile = "status", params.Scope, params.Profile
	case MethodBrowserPrune:
		var params BrowserMaintenanceParams
		_ = json.Unmarshal(call.Params, &params)
		subject.action, subject.profile = "prune", params.Profile
	case MethodBrowserReap:
		var params BrowserMaintenanceParams
		_ = json.Unmarshal(call.Params, &params)
		subject.action, subject.profile = "reap", params.Profile
	case MethodBrowserOpen:
		var params BrowserOpenParams
		_ = json.Unmarshal(call.Params, &params)
		subject.action, subject.profile, subject.url = "open", params.ProfileName, params.URL
		subject.host = hostFromURLForAudit(params.URL)
		subject.policy, subject.hasPolicy = browser.ActionOpen, true
	case MethodBrowserPages:
		var params BrowserSessionParams
		_ = json.Unmarshal(call.Params, &params)
		subject.action, subject.profile = "pages", params.ProfileName
	case MethodBrowserSwitch:
		var params BrowserSelectionParams
		_ = json.Unmarshal(call.Params, &params)
		subject.action, subject.profile, subject.pageID = "switch", params.ProfileName, params.PageID
	case MethodBrowserClosePage:
		var params BrowserSelectionParams
		_ = json.Unmarshal(call.Params, &params)
		subject.action, subject.profile, subject.pageID = "close_page", params.ProfileName, params.PageID
	case MethodBrowserClick:
		var params BrowserInteractionParams
		_ = json.Unmarshal(call.Params, &params)
		subject.action, subject.profile, subject.host = "click", params.ProfileName, params.Host
		subject.policy, subject.hasPolicy = browser.ActionClick, true
	case MethodBrowserInput:
		var params BrowserInputParams
		_ = json.Unmarshal(call.Params, &params)
		subject.action, subject.profile, subject.host = "input", params.ProfileName, params.Host
		subject.policy, subject.hasPolicy = browser.ActionInput, true
	case MethodBrowserWait:
		var params BrowserWaitParams
		_ = json.Unmarshal(call.Params, &params)
		subject.action, subject.profile, subject.pageID = "wait", params.ProfileName, params.PageID
	case MethodBrowserAccessibility:
		var params BrowserAccessibilityParams
		_ = json.Unmarshal(call.Params, &params)
		subject.action, subject.profile, subject.pageID = "accessibility", params.ProfileName, params.PageID
	case MethodBrowserChallenge:
		var params BrowserChallengeParams
		_ = json.Unmarshal(call.Params, &params)
		subject.action, subject.profile, subject.pageID = "challenge", params.ProfileName, params.PageID
	case MethodBrowserDownload:
		var params BrowserDownloadParams
		_ = json.Unmarshal(call.Params, &params)
		subject.action, subject.profile, subject.host = "download", params.ProfileName, params.Host
		subject.policy, subject.hasPolicy = browser.ActionDownload, true
	case MethodBrowserScreenshot:
		var params BrowserScreenshotParams
		_ = json.Unmarshal(call.Params, &params)
		subject.action, subject.url = "screenshot", params.URL
		subject.host = hostFromURLForAudit(params.URL)
		subject.policy, subject.hasPolicy = browser.ActionScreenshot, true
	case MethodBrowserPDF:
		var params BrowserPDFParams
		_ = json.Unmarshal(call.Params, &params)
		subject.action, subject.url = "pdf", params.URL
		subject.host = hostFromURLForAudit(params.URL)
		subject.policy, subject.hasPolicy = browser.ActionPDF, true
	case MethodBrowserMetadata:
		var params BrowserMetadataParams
		_ = json.Unmarshal(call.Params, &params)
		subject.action, subject.url = "metadata", params.URL
		subject.host = hostFromURLForAudit(params.URL)
	case MethodBrowserConnect:
		var params BrowserConnectParams
		_ = json.Unmarshal(call.Params, &params)
		subject.action, subject.scope = "connect", params.Scope
		subject.host = hostFromHostPortForAudit(params.HostPort)
		subject.policy, subject.hasPolicy = browser.ActionConnect, true
	}
	return subject
}

func hostFromURLForAudit(raw string) string {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	return parsed.Hostname()
}

func hostFromHostPortForAudit(raw string) string {
	host, _, err := net.SplitHostPort(strings.TrimSpace(raw))
	if err != nil {
		return strings.Trim(strings.TrimSpace(raw), "[]")
	}
	return strings.Trim(host, "[]")
}
