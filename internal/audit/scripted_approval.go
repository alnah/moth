package audit

import "context"

// scriptedApprovalKey marks a context whose caller already gave explicit consent.
type scriptedApprovalKey struct{}

// WithScriptedApproval marks ctx as carrying explicit scripted consent.
// Commands set it from --yes so approvers accept the action without prompting.
func WithScriptedApproval(ctx context.Context) context.Context {
	return context.WithValue(ctx, scriptedApprovalKey{}, true)
}

// ScriptedApproval reports whether ctx carries explicit scripted consent.
// The marker is inherited by contexts derived from a marked context.
func ScriptedApproval(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	approved, _ := ctx.Value(scriptedApprovalKey{}).(bool)
	return approved
}
