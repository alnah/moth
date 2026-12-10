package oci

import (
	"fmt"
	"net/netip"
	goruntime "runtime"
	"sort"
	"strconv"
	"strings"
)

func validateNetworkSpec(spec NetworkSpec) error {
	if strings.TrimSpace(spec.Name) == "" {
		return fmt.Errorf("%w: network name is empty", ErrInvalidSpec)
	}
	if hasControlOrSpace(spec.Name) {
		return fmt.Errorf("%w: network name contains invalid characters", ErrInvalidSpec)
	}
	return validateLabels(spec.Labels)
}

func buildNetworkCreateArgs(spec NetworkSpec) []string {
	args := []string{"network", "create"}
	if spec.Internal {
		args = append(args, "--internal")
	}
	for _, key := range sortedKeys(spec.Labels) {
		args = append(args, "--label", key+"="+spec.Labels[key])
	}
	args = append(args, spec.Name)
	return args
}

func matchLabels(want map[string]string, got map[string]string) error {
	for key, value := range want {
		if got[key] != value {
			return fmt.Errorf("%w: label %q", ErrNetworkConflict, key)
		}
	}
	return nil
}

func (runtime *cliRuntime) buildCreateArgs(spec ContainerSpec) ([]string, error) {
	if err := validateContainerSpec(spec); err != nil {
		return nil, err
	}
	args := []string{"create", "--name", spec.Name}
	args = runtime.appendCreateSecurityArgs(args, spec)
	args = appendCreateLabelsAndEnv(args, spec)
	args = runtime.appendCreateAttachments(args, spec)
	args = append(args, spec.Image)
	args = append(args, spec.Command...)
	return args, nil
}

func (runtime *cliRuntime) appendCreateSecurityArgs(args []string, spec ContainerSpec) []string {
	if spec.ReadOnly {
		args = append(args, "--read-only")
	}
	if spec.ReadOnly && !spec.ReadOnlyTmpfs && runtime.backend == BackendPodman {
		args = append(args, "--read-only-tmpfs=false")
	}
	if spec.PidsLimit > 0 {
		args = append(args, "--pids-limit", strconv.FormatInt(spec.PidsLimit, 10))
	}
	for _, capability := range spec.CapDrop {
		args = append(args, "--cap-drop", capability)
	}
	for _, capability := range spec.CapAdd {
		args = append(args, "--cap-add", capability)
	}
	for _, option := range spec.SecurityOpts {
		args = append(args, "--security-opt", option)
	}
	if spec.UserNS != "" && runtime.backend == BackendPodman {
		args = append(args, "--userns", spec.UserNS)
	}
	if spec.Init {
		args = append(args, "--init")
	}
	if spec.ShmSize > 0 {
		args = append(args, "--shm-size", strconv.FormatInt(spec.ShmSize, 10))
	}
	if runtime.shouldSetUser(spec) {
		args = append(args, "--user", spec.User)
	}
	return args
}

func (runtime *cliRuntime) shouldSetUser(spec ContainerSpec) bool {
	if spec.User == "" {
		return false
	}
	keepID := runtime.backend == BackendPodman && strings.HasPrefix(spec.UserNS, "keep-id")
	return !keepID
}

func appendCreateLabelsAndEnv(args []string, spec ContainerSpec) []string {
	for _, key := range sortedKeys(spec.Labels) {
		args = append(args, "--label", key+"="+spec.Labels[key])
	}
	for _, key := range sortedKeys(spec.Env) {
		args = append(args, "--env", key+"="+spec.Env[key])
	}
	return args
}

func (runtime *cliRuntime) appendCreateAttachments(args []string, spec ContainerSpec) []string {
	for index, network := range spec.Networks {
		args = append(args, "--network", network)
		if index == 0 {
			for _, alias := range spec.NetworkAliases {
				args = append(args, "--network-alias", alias)
			}
		}
	}
	for _, binding := range spec.Publish {
		args = append(args, "--publish", formatPortBinding(binding))
	}
	for _, mount := range spec.Mounts {
		if runtime.usesDockerVolumeMount(mount) {
			args = append(args, "-v", formatDockerVolumeMount(mount))
			continue
		}
		args = append(args, "--mount", runtime.formatMount(mount))
	}
	for _, tmpfs := range spec.Tmpfs {
		args = append(args, "--tmpfs", formatTmpfs(tmpfs))
	}
	return args
}

func (runtime *cliRuntime) formatMount(mount Mount) string {
	formatted := formatMount(mount)
	if runtime.backend == BackendPodman && mount.Type == "bind" {
		formatted += ",relabel=private"
	}
	return formatted
}

func (runtime *cliRuntime) usesDockerVolumeMount(mount Mount) bool {
	platform := runtime.platform
	if platform == "" {
		platform = goruntime.GOOS
	}
	return runtime.backend == BackendDocker && mount.Type == "bind" && platform != "windows"
}

func formatDockerVolumeMount(mount Mount) string {
	mode := ""
	if mount.ReadOnly {
		mode = ":ro"
	}
	return mount.Source + ":" + mount.Destination + mode
}

func validateContainerSpec(spec ContainerSpec) error {
	if err := validateContainerIdentity(spec); err != nil {
		return err
	}
	if err := validateEnv(spec.Env); err != nil {
		return err
	}
	if err := validateLabels(spec.Labels); err != nil {
		return err
	}
	if err := validateContainerLimits(spec); err != nil {
		return err
	}
	if err := validateNetworks(spec.Networks); err != nil {
		return err
	}
	if err := validateNetworkAliases(spec.NetworkAliases); err != nil {
		return err
	}
	if err := validateContainerAttachments(spec); err != nil {
		return err
	}
	for _, arg := range spec.Command {
		if strings.IndexByte(arg, 0) >= 0 {
			return fmt.Errorf("%w: command contains NUL", ErrInvalidSpec)
		}
	}
	return nil
}

func validateContainerIdentity(spec ContainerSpec) error {
	if strings.TrimSpace(spec.Name) == "" {
		return fmt.Errorf("%w: container name is empty", ErrInvalidSpec)
	}
	if strings.TrimSpace(spec.Image) == "" {
		return fmt.Errorf("%w: image is empty", ErrInvalidSpec)
	}
	if hasControlOrSpace(spec.Name) || hasControlOrSpace(spec.Image) {
		return fmt.Errorf("%w: name or image contains invalid characters", ErrInvalidSpec)
	}
	return nil
}

func validateContainerLimits(spec ContainerSpec) error {
	if spec.PidsLimit < 0 || spec.ShmSize < 0 {
		return fmt.Errorf("%w: resource limits must be non-negative", ErrInvalidSpec)
	}
	for _, capability := range spec.CapAdd {
		if capability != "SYS_CHROOT" {
			return fmt.Errorf("%w: capability %q is not allowed", ErrInvalidSpec, capability)
		}
	}
	if err := validateSecurityOptions(spec.SecurityOpts); err != nil {
		return err
	}
	if spec.UserNS == "host" {
		return fmt.Errorf("%w: host user namespace is forbidden", ErrInvalidSpec)
	}
	return nil
}

func validateContainerAttachments(spec ContainerSpec) error {
	for _, binding := range spec.Publish {
		if err := validatePortBinding(binding); err != nil {
			return err
		}
	}
	for _, mount := range spec.Mounts {
		if err := validateMount(mount); err != nil {
			return err
		}
	}
	for _, tmpfs := range spec.Tmpfs {
		if err := validateTmpfs(tmpfs); err != nil {
			return err
		}
	}
	return nil
}

func validateEnv(env map[string]string) error {
	for key, value := range env {
		if strings.TrimSpace(key) == "" || strings.Contains(key, "=") || strings.ContainsAny(key+value, "\x00\r\n") {
			return fmt.Errorf("%w: invalid environment entry %q", ErrInvalidSpec, key)
		}
	}
	return nil
}

func validateLabels(labels map[string]string) error {
	for key, value := range labels {
		if strings.TrimSpace(key) == "" || strings.ContainsAny(key+value, "\x00\r\n") {
			return fmt.Errorf("%w: invalid label %q", ErrInvalidSpec, key)
		}
	}
	return nil
}

func validateSecurityOptions(options []string) error {
	for _, option := range options {
		lower := strings.ToLower(option)
		if strings.Contains(lower, "unconfined") || strings.Contains(lower, "label=disable") {
			return fmt.Errorf("%w: insecure security option %q", ErrInvalidSpec, option)
		}
	}
	return nil
}

func validateNetworks(networks []string) error {
	for _, network := range networks {
		name := strings.TrimSpace(network)
		if name == "" || strings.EqualFold(name, "host") || strings.HasPrefix(strings.ToLower(name), "container:") {
			return fmt.Errorf("%w: invalid network %q", ErrInvalidSpec, network)
		}
	}
	return nil
}

// validatePortBinding requires loopback publication. HostPort 0 asks the
// runtime to choose a high ephemeral port.
func validateNetworkAliases(aliases []string) error {
	for _, alias := range aliases {
		alias = strings.TrimSpace(alias)
		if alias == "" || hasControlOrSpace(alias) || strings.Contains(alias, "/") {
			return fmt.Errorf("%w: invalid network alias %q", ErrInvalidSpec, alias)
		}
	}
	return nil
}

func validatePortBinding(binding PortBinding) error {
	hostIP := binding.HostIP
	if hostIP == "" {
		hostIP = "127.0.0.1"
	}
	addr, err := netip.ParseAddr(hostIP)
	if err != nil || !addr.IsLoopback() {
		return fmt.Errorf("%w: published host IP %q must be loopback", ErrInvalidSpec, hostIP)
	}
	if binding.HostPort < 0 || binding.HostPort > 65535 {
		return fmt.Errorf("%w: host port %d out of range", ErrInvalidSpec, binding.HostPort)
	}
	if binding.ContainerPort < 1 || binding.ContainerPort > 65535 {
		return fmt.Errorf("%w: container port %d out of range", ErrInvalidSpec, binding.ContainerPort)
	}
	protocol := strings.ToLower(binding.Protocol)
	if protocol == "" {
		protocol = "tcp"
	}
	if protocol != "tcp" && protocol != "udp" {
		return fmt.Errorf("%w: protocol %q is not supported", ErrInvalidSpec, binding.Protocol)
	}
	return nil
}

func validateMount(mount Mount) error {
	if mount.Type != "bind" && mount.Type != "volume" {
		return fmt.Errorf("%w: mount type %q is not supported", ErrInvalidSpec, mount.Type)
	}
	if strings.TrimSpace(mount.Source) == "" || strings.TrimSpace(mount.Destination) == "" {
		return fmt.Errorf("%w: mount source and destination are required", ErrInvalidSpec)
	}
	lowerSource := strings.ToLower(mount.Source)
	if strings.Contains(lowerSource, "docker.sock") || strings.Contains(lowerSource, "podman.sock") {
		return fmt.Errorf("%w: runtime socket mounts are forbidden", ErrInvalidSpec)
	}
	if strings.Contains(mount.Source+mount.Destination, ",") {
		return fmt.Errorf("%w: mount paths must not contain commas", ErrInvalidSpec)
	}
	return nil
}

func validateTmpfs(tmpfs Tmpfs) error {
	if !strings.HasPrefix(tmpfs.Destination, "/") || tmpfs.Size <= 0 || strings.Contains(tmpfs.Destination, ",") {
		return fmt.Errorf("%w: tmpfs %q needs an absolute destination and positive size", ErrInvalidSpec, tmpfs.Destination)
	}
	return nil
}

func formatPortBinding(binding PortBinding) string {
	hostIP := binding.HostIP
	if hostIP == "" {
		hostIP = "127.0.0.1"
	}
	if strings.Contains(hostIP, ":") {
		hostIP = "[" + strings.Trim(hostIP, "[]") + "]"
	}
	protocol := strings.ToLower(binding.Protocol)
	if protocol == "" {
		protocol = "tcp"
	}
	hostPort := ""
	if binding.HostPort > 0 {
		hostPort = strconv.Itoa(binding.HostPort)
	}
	return fmt.Sprintf("%s:%s:%d/%s", hostIP, hostPort, binding.ContainerPort, protocol)
}

func formatMount(mount Mount) string {
	parts := []string{
		"type=" + mount.Type,
		"source=" + mount.Source,
		"destination=" + mount.Destination,
	}
	if mount.ReadOnly {
		parts = append(parts, "readonly")
	}
	return strings.Join(parts, ",")
}

func formatTmpfs(tmpfs Tmpfs) string {
	return fmt.Sprintf("%s:rw,size=%d", tmpfs.Destination, tmpfs.Size)
}

func sortedKeys(values map[string]string) []string {
	keys := make([]string, 0, len(values))
	for key := range values {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func hasControlOrSpace(value string) bool {
	return strings.IndexByte(value, 0) >= 0 || strings.ContainsAny(value, " \t\r\n")
}
