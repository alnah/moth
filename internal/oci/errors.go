package oci

import "errors"

// Stable OCI runtime errors.
var (
	ErrBackendUnavailable = errors.New("oci backend unavailable")
	ErrBackendUnsupported = errors.New("oci backend unsupported")
	ErrNotRootless        = errors.New("oci backend is not rootless")
	ErrCgroupV1           = errors.New("oci cgroup v1 is unsupported")
	ErrCommandFailed      = errors.New("oci command failed")
	ErrInvalidSpec        = errors.New("oci invalid spec")
	ErrInvalidOutput      = errors.New("oci invalid output")
	ErrNetworkConflict    = errors.New("oci network conflict")
	ErrMountUnavailable   = errors.New("oci mount source unavailable")
)
