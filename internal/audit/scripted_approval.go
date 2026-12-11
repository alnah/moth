package audit

import "context"

// scriptedApprovalKey marks a context that carries explicit scripted consent.
type scriptedApprovalKey struct{}

// WithScriptedApproval returns a child of ctx marked with explicit scripted
// consent. Commands set the marker from --yes so approvers accept the action
// without prompting. The marker records consent; it does not authenticate the
// caller.
func WithScriptedApproval(ctx context.Context) context.Context {
	return context.WithValue(ctx, scriptedApprovalKey{}, true)
}

// ScriptedApproval reports whether ctx carries explicit scripted consent.
// It returns false for a nil context or an unmarked one. Contexts derived from
// a marked context inherit the marker.
func ScriptedApproval(ctx context.Context) bool {
	if ctx == nil {
		return false
	}
	approved, ok := ctx.Value(scriptedApprovalKey{}).(bool)
	return ok && approved
}
