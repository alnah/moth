package oci

import (
	"bytes"
	"encoding/json"
	"fmt"
	"sort"
	"strconv"
	"strings"
	"time"
)

type networkRecord struct {
	id       string
	name     string
	labels   map[string]string
	internal *bool
}

func parseNetwork(data []byte) (networkRecord, error) {
	raw, err := decodeFirstObject(data)
	if err != nil {
		return networkRecord{}, err
	}
	record := networkRecord{
		id:     firstString(stringValue(raw["Id"]), stringValue(raw["ID"]), stringValue(raw["id"])),
		name:   firstString(stringValue(raw["Name"]), stringValue(raw["name"])),
		labels: labelsValue(firstMap(raw["Labels"], raw["labels"])),
	}
	if internal, ok := raw["Internal"].(bool); ok {
		record.internal = &internal
	} else if internal, ok := raw["internal"].(bool); ok {
		record.internal = &internal
	}
	return record, nil
}

func firstMap(values ...any) any {
	for _, value := range values {
		if value != nil {
			return value
		}
	}
	return nil
}

func parseContainerList(data []byte) ([]ContainerState, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return []ContainerState{}, nil
	}
	if trimmed[0] == '[' {
		var objects []json.RawMessage
		if err := json.Unmarshal(trimmed, &objects); err != nil {
			return nil, fmt.Errorf("%w: decode container list: %w", ErrInvalidOutput, err)
		}
		states := make([]ContainerState, 0, len(objects))
		for _, object := range objects {
			state, err := parseContainerState(object)
			if err != nil {
				return nil, err
			}
			states = append(states, state)
		}
		return states, nil
	}

	states := []ContainerState{}
	for line := range bytes.SplitSeq(trimmed, []byte("\n")) {
		line = bytes.TrimSpace(line)
		if len(line) == 0 {
			continue
		}
		state, err := parseContainerState(line)
		if err != nil {
			return nil, err
		}
		states = append(states, state)
	}
	return states, nil
}

func parseContainerState(data []byte) (ContainerState, error) {
	raw, err := decodeFirstObject(data)
	if err != nil {
		return ContainerState{}, err
	}
	state := ContainerState{
		ID:     firstString(stringValue(raw["Id"]), stringValue(raw["ID"]), stringValue(raw["id"])),
		Name:   containerName(raw),
		Labels: containerLabels(raw),
		Ports:  containerPorts(raw),
	}
	switch values := raw["State"].(type) {
	case map[string]any:
		state.Running = boolValue(values["Running"])
		status := strings.ToLower(stringValue(values["Status"]))
		state.Running = state.Running || status == "running"
		state.StartedAt = parseTime(stringValue(values["StartedAt"]))
	case string:
		state.Running = strings.EqualFold(strings.TrimSpace(values), "running")
	}
	return state, nil
}

func decodeFirstObject(data []byte) (map[string]any, error) {
	trimmed := bytes.TrimSpace(data)
	if len(trimmed) == 0 {
		return nil, fmt.Errorf("%w: empty JSON output", ErrInvalidOutput)
	}
	if trimmed[0] == '[' {
		var objects []json.RawMessage
		if err := json.Unmarshal(trimmed, &objects); err != nil {
			return nil, fmt.Errorf("%w: decode JSON array: %w", ErrInvalidOutput, err)
		}
		if len(objects) == 0 {
			return nil, fmt.Errorf("%w: empty JSON array", ErrInvalidOutput)
		}
		trimmed = bytes.TrimSpace(objects[0])
	}
	var raw map[string]any
	if err := json.Unmarshal(trimmed, &raw); err != nil {
		return nil, fmt.Errorf("%w: decode JSON object: %w", ErrInvalidOutput, err)
	}
	if raw == nil {
		return nil, fmt.Errorf("%w: JSON must be an object", ErrInvalidOutput)
	}
	return raw, nil
}

func containerName(raw map[string]any) string {
	if name := firstString(stringValue(raw["Name"]), stringValue(raw["name"])); name != "" {
		return strings.TrimPrefix(name, "/")
	}
	if names, ok := raw["Names"].([]any); ok && len(names) > 0 {
		return strings.TrimPrefix(stringValue(names[0]), "/")
	}
	return strings.TrimPrefix(stringValue(raw["Names"]), "/")
}

func containerLabels(raw map[string]any) map[string]string {
	labels := labelsValue(raw["Labels"])
	if config, ok := raw["Config"].(map[string]any); ok {
		if nested := labelsValue(config["Labels"]); len(nested) > 0 {
			labels = nested
		}
	}
	return labels
}

func labelsValue(value any) map[string]string {
	switch typed := value.(type) {
	case map[string]any:
		labels := make(map[string]string, len(typed))
		for key, item := range typed {
			labels[key] = stringValue(item)
		}
		return labels
	case string:
		labels := map[string]string{}
		for pair := range strings.SplitSeq(typed, ",") {
			key, item, ok := strings.Cut(pair, "=")
			if ok && key != "" {
				labels[key] = item
			}
		}
		return labels
	default:
		return map[string]string{}
	}
}

func containerPorts(raw map[string]any) []PortBinding {
	bindings := []PortBinding{}
	if hostConfig, ok := raw["HostConfig"].(map[string]any); ok {
		bindings = append(bindings, parsePortMap(hostConfig["PortBindings"])...)
	}
	if networkSettings, ok := raw["NetworkSettings"].(map[string]any); ok {
		bindings = append(bindings, parsePortMap(networkSettings["Ports"])...)
	}

	seen := map[string]bool{}
	unique := bindings[:0]
	for _, binding := range bindings {
		key := fmt.Sprintf("%d/%s/%s/%d", binding.ContainerPort, binding.Protocol, binding.HostIP, binding.HostPort)
		if seen[key] {
			continue
		}
		seen[key] = true
		unique = append(unique, binding)
	}
	sort.Slice(unique, func(i, j int) bool {
		if unique[i].ContainerPort != unique[j].ContainerPort {
			return unique[i].ContainerPort < unique[j].ContainerPort
		}
		if unique[i].Protocol != unique[j].Protocol {
			return unique[i].Protocol < unique[j].Protocol
		}
		if unique[i].HostIP != unique[j].HostIP {
			return unique[i].HostIP < unique[j].HostIP
		}
		return unique[i].HostPort < unique[j].HostPort
	})
	return unique
}

func parsePortMap(value any) []PortBinding {
	ports, ok := value.(map[string]any)
	if !ok {
		return nil
	}
	bindings := []PortBinding{}
	for key, rawBindings := range ports {
		portText, protocol, _ := strings.Cut(key, "/")
		containerPort, err := strconv.Atoi(portText)
		if err != nil {
			continue
		}
		if protocol == "" {
			protocol = "tcp"
		}
		items, ok := rawBindings.([]any)
		if !ok {
			continue
		}
		for _, item := range items {
			bindingMap, ok := item.(map[string]any)
			if !ok {
				continue
			}
			hostPort, _ := strconv.Atoi(stringValue(bindingMap["HostPort"]))
			bindings = append(bindings, PortBinding{
				HostIP:        firstString(stringValue(bindingMap["HostIp"]), stringValue(bindingMap["HostIP"])),
				HostPort:      hostPort,
				ContainerPort: containerPort,
				Protocol:      protocol,
			})
		}
	}
	return bindings
}

func parseTime(value string) time.Time {
	if value == "" {
		return time.Time{}
	}
	parsed, err := time.Parse(time.RFC3339Nano, value)
	if err != nil {
		return time.Time{}
	}
	return parsed
}
