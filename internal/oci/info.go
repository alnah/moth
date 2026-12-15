package oci

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/alnah/skixx/internal/tools"
)

func probeInfo(ctx context.Context, backend Backend, path string, runner tools.Runner) (Info, error) {
	result, err := runCLI(ctx, runner, backend, path, "info", "--format", "json")
	if err != nil {
		return Info{}, err
	}
	info, err := parseInfo(backend, result.Stdout)
	if err != nil {
		return Info{}, err
	}
	return info, nil
}

func parseInfo(backend Backend, data []byte) (Info, error) {
	var raw map[string]any
	if err := json.Unmarshal(data, &raw); err != nil {
		return Info{}, fmt.Errorf("%w: decode info: %w", ErrInvalidOutput, err)
	}
	if raw == nil {
		return Info{}, fmt.Errorf("%w: info must be a JSON object", ErrInvalidOutput)
	}

	info := Info{Backend: backend}
	switch backend {
	case BackendPodman:
		info.Version = firstString(nestedString(raw, "version", "Version"), nestedString(raw, "version", "version"))
		info.Rootless = nestedBool(raw, "host", "security", "rootless")
		info.CgroupVersion = normalizeCgroupVersion(firstString(
			nestedString(raw, "host", "cgroupVersion"),
			nestedString(raw, "host", "cgroupVersionV2"),
		))
		info.NetworkBackend = nestedString(raw, "host", "networkBackend")
	case BackendDocker:
		info.Version = firstString(stringValue(raw["ServerVersion"]), stringValue(raw["Version"]))
		info.Rootless = boolValue(raw["Rootless"]) || securityOptionRootless(raw["SecurityOptions"])
		info.CgroupVersion = normalizeCgroupVersion(firstString(
			stringValue(raw["CgroupVersion"]),
			stringValue(raw["CgroupDriver"]),
		))
		info.NetworkBackend = firstNetworkPlugin(raw["Plugins"])
	default:
		return Info{}, fmt.Errorf("%w: %q", ErrBackendUnsupported, backend)
	}
	return info, nil
}

func nestedString(root map[string]any, path ...string) string {
	current := any(root)
	for _, key := range path {
		object, ok := current.(map[string]any)
		if !ok {
			return ""
		}
		current = object[key]
	}
	return stringValue(current)
}

func nestedBool(root map[string]any, path ...string) bool {
	current := any(root)
	for _, key := range path {
		object, ok := current.(map[string]any)
		if !ok {
			return false
		}
		current = object[key]
	}
	return boolValue(current)
}

func stringValue(value any) string {
	text, _ := value.(string)
	return strings.TrimSpace(text)
}

func boolValue(value any) bool {
	flag, _ := value.(bool)
	return flag
}

func normalizeCgroupVersion(version string) string {
	switch strings.ToLower(strings.TrimSpace(version)) {
	case "2", "v2":
		return "v2"
	case "1", "v1":
		return "v1"
	default:
		return strings.TrimSpace(version)
	}
}

func securityOptionRootless(value any) bool {
	options, ok := value.([]any)
	if !ok {
		return false
	}
	for _, option := range options {
		text := strings.ToLower(stringValue(option))
		if strings.Contains(text, "rootless") {
			return true
		}
	}
	return false
}

func firstNetworkPlugin(value any) string {
	plugins, ok := value.(map[string]any)
	if !ok {
		return ""
	}
	networks, ok := plugins["Network"].([]any)
	if !ok || len(networks) == 0 {
		return ""
	}
	return stringValue(networks[0])
}

func firstString(values ...string) string {
	for _, value := range values {
		if value != "" {
			return value
		}
	}
	return ""
}
