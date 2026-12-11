package tools

import "errors"

// Semantic runner and resolver errors.
var (
	ErrToolMissing = errors.New("tool_missing")
	ErrToolFailed  = errors.New("tool_failed")
)

// ErrMissingRequiredTools reports at least one required external tool is absent.
var ErrMissingRequiredTools = errors.New("missing required tools")
