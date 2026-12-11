package tools

import "errors"

// Semantic runner and resolver errors.
var (
	ErrToolMissing = errors.New("tool_missing")
	ErrToolFailed  = errors.New("tool_failed")
)

// ErrMissingRequiredTools is a legacy sentinel for a report with at least one
// required external tool absent. tools check no longer returns it, because a
// missing tool is a report result with ok false; ExitCode still maps it to the
// negative-result status for callers that classify such errors themselves.
var ErrMissingRequiredTools = errors.New("missing required tools")
