package tools

import "errors"

// Semantic runner and resolver errors.
var (
	ErrToolMissing = errors.New("tool_missing")
	ErrToolFailed  = errors.New("tool_failed")
)

// ErrMissingRequiredTools marks a doctor report with at least one required
// external tool absent. DoctorReport.Err wraps it, so errors.Is matches.
var ErrMissingRequiredTools = errors.New("missing required tools")
