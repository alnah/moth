package oci

import (
	"errors"
	"testing"
)

const invalidSpecPrefix = "oci invalid spec: "

func validValidationSpec() ContainerSpec {
	return ContainerSpec{
		Name:         "skixx-browser-default",
		Image:        "skixx/browser:test",
		Command:      []string{"--headless"},
		Env:          map[string]string{"A": "1"},
		Labels:       map[string]string{"skixx.managed": "true"},
		PidsLimit:    512,
		CapDrop:      []string{"ALL"},
		SecurityOpts: []string{"no-new-privileges"},
		ShmSize:      1024,
		Networks:     []string{"skixx-internal"},
		Publish:      []PortBinding{{HostIP: "127.0.0.1", ContainerPort: 9222, Protocol: "tcp"}},
		Mounts:       []Mount{{Type: "volume", Source: "skixx-profile", Destination: "/home/skixx"}},
		Tmpfs:        []Tmpfs{{Destination: "/tmp", Size: 4096}},
	}
}

func assertSpecError(t *testing.T, err error, want string) {
	t.Helper()
	if !errors.Is(err, ErrInvalidSpec) {
		t.Fatalf("error = %v, want ErrInvalidSpec", err)
	}
	if got := err.Error(); got != want {
		t.Fatalf("error = %q, want %q", got, want)
	}
}

func TestValidateNetworkSpecCharacterization(t *testing.T) {
	valid := []struct {
		name string
		spec NetworkSpec
	}{
		{name: "minimal", spec: NetworkSpec{Name: "skixx-net"}},
		{name: "labels", spec: NetworkSpec{Name: "skixx-net", Labels: map[string]string{"a": "b"}}},
		{name: "internal", spec: NetworkSpec{Name: "skixx-net", Internal: true}},
	}
	for _, tt := range valid {
		t.Run(tt.name, func(t *testing.T) {
			if err := validateNetworkSpec(tt.spec); err != nil {
				t.Fatalf("validateNetworkSpec() error = %v", err)
			}
		})
	}

	invalid := []struct {
		name string
		spec NetworkSpec
		want string
	}{
		{
			name: "empty name",
			spec: NetworkSpec{Name: ""},
			want: invalidSpecPrefix + "network name is empty",
		},
		{
			name: "whitespace name",
			spec: NetworkSpec{Name: "   "},
			want: invalidSpecPrefix + "network name is empty",
		},
		{
			name: "space in name",
			spec: NetworkSpec{Name: "bad name"},
			want: invalidSpecPrefix + "network name contains invalid characters",
		},
		{
			name: "control in name",
			spec: NetworkSpec{Name: "bad\x00name"},
			want: invalidSpecPrefix + "network name contains invalid characters",
		},
		{
			name: "newline in name",
			spec: NetworkSpec{Name: "bad\nname"},
			want: invalidSpecPrefix + "network name contains invalid characters",
		},
		{
			name: "invalid label",
			spec: NetworkSpec{Name: "skixx-net", Labels: map[string]string{"": "x"}},
			want: invalidSpecPrefix + `invalid label ""`,
		},
		{
			name: "name checked before labels",
			spec: NetworkSpec{Name: "", Labels: map[string]string{"": "x"}},
			want: invalidSpecPrefix + "network name is empty",
		},
	}
	for _, tt := range invalid {
		t.Run(tt.name, func(t *testing.T) {
			assertSpecError(t, validateNetworkSpec(tt.spec), tt.want)
		})
	}
}

func TestValidateContainerIdentityCharacterization(t *testing.T) {
	valid := []struct {
		name string
		spec ContainerSpec
	}{
		{name: "minimal", spec: ContainerSpec{Name: "c", Image: "img"}},
		{name: "image reference", spec: ContainerSpec{Name: "c", Image: "registry.local/ns/img:tag@sha256:abc"}},
		{name: "name punctuation", spec: ContainerSpec{Name: "skixx_browser.default-1", Image: "img"}},
	}
	for _, tt := range valid {
		t.Run(tt.name, func(t *testing.T) {
			if err := validateContainerIdentity(tt.spec); err != nil {
				t.Fatalf("validateContainerIdentity() error = %v", err)
			}
		})
	}

	invalid := []struct {
		name string
		spec ContainerSpec
		want string
	}{
		{
			name: "empty name",
			spec: ContainerSpec{Name: "", Image: "img"},
			want: invalidSpecPrefix + "container name is empty",
		},
		{
			name: "whitespace name",
			spec: ContainerSpec{Name: "  ", Image: "img"},
			want: invalidSpecPrefix + "container name is empty",
		},
		{
			name: "empty image",
			spec: ContainerSpec{Name: "c", Image: ""},
			want: invalidSpecPrefix + "image is empty",
		},
		{
			name: "whitespace image",
			spec: ContainerSpec{Name: "c", Image: " \t "},
			want: invalidSpecPrefix + "image is empty",
		},
		{
			name: "space in name",
			spec: ContainerSpec{Name: "bad name", Image: "img"},
			want: invalidSpecPrefix + "name or image contains invalid characters",
		},
		{
			name: "newline in image",
			spec: ContainerSpec{Name: "c", Image: "bad\nimage"},
			want: invalidSpecPrefix + "name or image contains invalid characters",
		},
		{
			name: "nul in name",
			spec: ContainerSpec{Name: "bad\x00name", Image: "img"},
			want: invalidSpecPrefix + "name or image contains invalid characters",
		},
		{
			name: "name empty before image empty",
			spec: ContainerSpec{Name: "", Image: ""},
			want: invalidSpecPrefix + "container name is empty",
		},
		{
			name: "image empty before invalid name",
			spec: ContainerSpec{Name: "bad name", Image: ""},
			want: invalidSpecPrefix + "image is empty",
		},
	}
	for _, tt := range invalid {
		t.Run(tt.name, func(t *testing.T) {
			assertSpecError(t, validateContainerIdentity(tt.spec), tt.want)
		})
	}
}

func TestValidateEnvCharacterization(t *testing.T) {
	valid := []struct {
		name string
		env  map[string]string
	}{
		{name: "nil", env: nil},
		{name: "empty", env: map[string]string{}},
		{name: "entry", env: map[string]string{"A": "1"}},
		{name: "empty value", env: map[string]string{"A": ""}},
		{name: "equals in value", env: map[string]string{"A": "a=b"}},
	}
	for _, tt := range valid {
		t.Run(tt.name, func(t *testing.T) {
			if err := validateEnv(tt.env); err != nil {
				t.Fatalf("validateEnv() error = %v", err)
			}
		})
	}

	invalid := []struct {
		name string
		env  map[string]string
		want string
	}{
		{
			name: "empty key",
			env:  map[string]string{"": "x"},
			want: invalidSpecPrefix + `invalid environment entry ""`,
		},
		{
			name: "whitespace key",
			env:  map[string]string{"  ": "x"},
			want: invalidSpecPrefix + `invalid environment entry "  "`,
		},
		{
			name: "equals in key",
			env:  map[string]string{"A=B": "x"},
			want: invalidSpecPrefix + `invalid environment entry "A=B"`,
		},
		{
			name: "nul in key",
			env:  map[string]string{"A\x00": "x"},
			want: invalidSpecPrefix + `invalid environment entry "A\x00"`,
		},
		{
			name: "carriage return in key",
			env:  map[string]string{"A\r": "x"},
			want: invalidSpecPrefix + `invalid environment entry "A\r"`,
		},
		{
			name: "newline in value",
			env:  map[string]string{"A": "x\ny"},
			want: invalidSpecPrefix + `invalid environment entry "A"`,
		},
		{
			name: "nul in value",
			env:  map[string]string{"A": "x\x00y"},
			want: invalidSpecPrefix + `invalid environment entry "A"`,
		},
	}
	for _, tt := range invalid {
		t.Run(tt.name, func(t *testing.T) {
			assertSpecError(t, validateEnv(tt.env), tt.want)
		})
	}
}

func TestValidateLabelsCharacterization(t *testing.T) {
	valid := []struct {
		name   string
		labels map[string]string
	}{
		{name: "nil", labels: nil},
		{name: "empty", labels: map[string]string{}},
		{name: "entry", labels: map[string]string{"a": "b"}},
		{name: "empty value", labels: map[string]string{"a": ""}},
		{name: "equals in key", labels: map[string]string{"a=b": "c"}},
	}
	for _, tt := range valid {
		t.Run(tt.name, func(t *testing.T) {
			if err := validateLabels(tt.labels); err != nil {
				t.Fatalf("validateLabels() error = %v", err)
			}
		})
	}

	invalid := []struct {
		name   string
		labels map[string]string
		want   string
	}{
		{
			name:   "empty key",
			labels: map[string]string{"": "x"},
			want:   invalidSpecPrefix + `invalid label ""`,
		},
		{
			name:   "whitespace key",
			labels: map[string]string{"  ": "x"},
			want:   invalidSpecPrefix + `invalid label "  "`,
		},
		{
			name:   "nul in key",
			labels: map[string]string{"a\x00": "x"},
			want:   invalidSpecPrefix + `invalid label "a\x00"`,
		},
		{
			name:   "carriage return in value",
			labels: map[string]string{"a": "x\ry"},
			want:   invalidSpecPrefix + `invalid label "a"`,
		},
		{
			name:   "newline in value",
			labels: map[string]string{"a": "x\ny"},
			want:   invalidSpecPrefix + `invalid label "a"`,
		},
		{
			name:   "nul in value",
			labels: map[string]string{"a": "x\x00y"},
			want:   invalidSpecPrefix + `invalid label "a"`,
		},
	}
	for _, tt := range invalid {
		t.Run(tt.name, func(t *testing.T) {
			assertSpecError(t, validateLabels(tt.labels), tt.want)
		})
	}
}

func TestValidateSecurityOptionsCharacterization(t *testing.T) {
	valid := []struct {
		name    string
		options []string
	}{
		{name: "nil", options: nil},
		{name: "no new privileges", options: []string{"no-new-privileges"}},
		{name: "seccomp profile", options: []string{"seccomp=/etc/skixx/seccomp.json"}},
		{name: "label colon", options: []string{"label:disable"}},
		{name: "unconfined substring absent", options: []string{"apparmor=default"}},
	}
	for _, tt := range valid {
		t.Run(tt.name, func(t *testing.T) {
			if err := validateSecurityOptions(tt.options); err != nil {
				t.Fatalf("validateSecurityOptions() error = %v", err)
			}
		})
	}

	invalid := []struct {
		name    string
		options []string
		want    string
	}{
		{
			name:    "seccomp unconfined",
			options: []string{"seccomp=unconfined"},
			want:    invalidSpecPrefix + `insecure security option "seccomp=unconfined"`,
		},
		{
			name:    "upper case unconfined",
			options: []string{"SECCOMP=UNCONFINED"},
			want:    invalidSpecPrefix + `insecure security option "SECCOMP=UNCONFINED"`,
		},
		{
			name:    "apparmor unconfined",
			options: []string{"apparmor=unconfined"},
			want:    invalidSpecPrefix + `insecure security option "apparmor=unconfined"`,
		},
		{
			name:    "label disable",
			options: []string{"label=disable"},
			want:    invalidSpecPrefix + `insecure security option "label=disable"`,
		},
		{
			name:    "mixed case label disable",
			options: []string{"LABEL=Disable"},
			want:    invalidSpecPrefix + `insecure security option "LABEL=Disable"`,
		},
		{
			name:    "second option invalid",
			options: []string{"no-new-privileges", "seccomp=unconfined"},
			want:    invalidSpecPrefix + `insecure security option "seccomp=unconfined"`,
		},
	}
	for _, tt := range invalid {
		t.Run(tt.name, func(t *testing.T) {
			assertSpecError(t, validateSecurityOptions(tt.options), tt.want)
		})
	}
}

func TestValidateNetworksCharacterization(t *testing.T) {
	valid := []struct {
		name     string
		networks []string
	}{
		{name: "nil", networks: nil},
		{name: "internal", networks: []string{"skixx-internal"}},
		{name: "host substring", networks: []string{"myhost"}},
		{name: "container substring", networks: []string{"mycontainer:abc"}},
		{name: "padded name", networks: []string{" bridge "}},
	}
	for _, tt := range valid {
		t.Run(tt.name, func(t *testing.T) {
			if err := validateNetworks(tt.networks); err != nil {
				t.Fatalf("validateNetworks() error = %v", err)
			}
		})
	}

	invalid := []struct {
		name     string
		networks []string
		want     string
	}{
		{
			name:     "empty",
			networks: []string{""},
			want:     invalidSpecPrefix + `invalid network ""`,
		},
		{
			name:     "whitespace",
			networks: []string{"  "},
			want:     invalidSpecPrefix + `invalid network "  "`,
		},
		{
			name:     "host",
			networks: []string{"host"},
			want:     invalidSpecPrefix + `invalid network "host"`,
		},
		{
			name:     "host upper case",
			networks: []string{"HOST"},
			want:     invalidSpecPrefix + `invalid network "HOST"`,
		},
		{
			name:     "padded host",
			networks: []string{" host "},
			want:     invalidSpecPrefix + `invalid network " host "`,
		},
		{
			name:     "container prefix",
			networks: []string{"container:abc"},
			want:     invalidSpecPrefix + `invalid network "container:abc"`,
		},
		{
			name:     "container prefix mixed case",
			networks: []string{"Container:abc"},
			want:     invalidSpecPrefix + `invalid network "Container:abc"`,
		},
		{
			name:     "container prefix empty id",
			networks: []string{"container:"},
			want:     invalidSpecPrefix + `invalid network "container:"`,
		},
		{
			name:     "second network invalid",
			networks: []string{"skixx-internal", "host"},
			want:     invalidSpecPrefix + `invalid network "host"`,
		},
	}
	for _, tt := range invalid {
		t.Run(tt.name, func(t *testing.T) {
			assertSpecError(t, validateNetworks(tt.networks), tt.want)
		})
	}
}

func TestValidateNetworkAliasesCharacterization(t *testing.T) {
	valid := []struct {
		name    string
		aliases []string
	}{
		{name: "nil", aliases: nil},
		{name: "simple", aliases: []string{"browser"}},
		{name: "punctuation", aliases: []string{"web-1.local"}},
		{name: "padded", aliases: []string{" browser "}},
		{name: "colon", aliases: []string{"a:b"}},
	}
	for _, tt := range valid {
		t.Run(tt.name, func(t *testing.T) {
			if err := validateNetworkAliases(tt.aliases); err != nil {
				t.Fatalf("validateNetworkAliases() error = %v", err)
			}
		})
	}

	invalid := []struct {
		name    string
		aliases []string
		want    string
	}{
		{
			name:    "empty",
			aliases: []string{""},
			want:    invalidSpecPrefix + `invalid network alias ""`,
		},
		{
			name:    "whitespace",
			aliases: []string{"  "},
			want:    invalidSpecPrefix + `invalid network alias ""`,
		},
		{
			name:    "space",
			aliases: []string{"bad alias"},
			want:    invalidSpecPrefix + `invalid network alias "bad alias"`,
		},
		{
			name:    "padded invalid",
			aliases: []string{" bad alias "},
			want:    invalidSpecPrefix + `invalid network alias "bad alias"`,
		},
		{
			name:    "tab",
			aliases: []string{"bad\talias"},
			want:    invalidSpecPrefix + `invalid network alias "bad\talias"`,
		},
		{
			name:    "nul",
			aliases: []string{"bad\x00alias"},
			want:    invalidSpecPrefix + `invalid network alias "bad\x00alias"`,
		},
		{
			name:    "slash",
			aliases: []string{"bad/alias"},
			want:    invalidSpecPrefix + `invalid network alias "bad/alias"`,
		},
		{
			name:    "second alias invalid",
			aliases: []string{"browser", "bad/alias"},
			want:    invalidSpecPrefix + `invalid network alias "bad/alias"`,
		},
	}
	for _, tt := range invalid {
		t.Run(tt.name, func(t *testing.T) {
			assertSpecError(t, validateNetworkAliases(tt.aliases), tt.want)
		})
	}
}

func TestValidateContainerLimitsCharacterization(t *testing.T) {
	valid := []struct {
		name string
		spec ContainerSpec
	}{
		{name: "zero limits", spec: ContainerSpec{}},
		{name: "positive limits", spec: ContainerSpec{PidsLimit: 1, ShmSize: 1}},
		{
			name: "sys chroot capability",
			spec: ContainerSpec{CapAdd: []string{"SYS_CHROOT"}},
		},
		{
			name: "user namespace keep id",
			spec: ContainerSpec{UserNS: "keep-id"},
		},
		{
			name: "user namespace case sensitive",
			spec: ContainerSpec{UserNS: "Host"},
		},
	}
	for _, tt := range valid {
		t.Run(tt.name, func(t *testing.T) {
			if err := validateContainerLimits(tt.spec); err != nil {
				t.Fatalf("validateContainerLimits() error = %v", err)
			}
		})
	}

	invalid := []struct {
		name string
		spec ContainerSpec
		want string
	}{
		{
			name: "negative pids",
			spec: ContainerSpec{PidsLimit: -1},
			want: invalidSpecPrefix + "resource limits must be non-negative",
		},
		{
			name: "negative shm",
			spec: ContainerSpec{ShmSize: -1},
			want: invalidSpecPrefix + "resource limits must be non-negative",
		},
		{
			name: "capability not allowed",
			spec: ContainerSpec{CapAdd: []string{"NET_ADMIN"}},
			want: invalidSpecPrefix + `capability "NET_ADMIN" is not allowed`,
		},
		{
			name: "capability case sensitive",
			spec: ContainerSpec{CapAdd: []string{"sys_chroot"}},
			want: invalidSpecPrefix + `capability "sys_chroot" is not allowed`,
		},
		{
			name: "empty capability",
			spec: ContainerSpec{CapAdd: []string{""}},
			want: invalidSpecPrefix + `capability "" is not allowed`,
		},
		{
			name: "second capability invalid",
			spec: ContainerSpec{CapAdd: []string{"SYS_CHROOT", "SYS_ADMIN"}},
			want: invalidSpecPrefix + `capability "SYS_ADMIN" is not allowed`,
		},
		{
			name: "insecure security option",
			spec: ContainerSpec{SecurityOpts: []string{"seccomp=unconfined"}},
			want: invalidSpecPrefix + `insecure security option "seccomp=unconfined"`,
		},
		{
			name: "host user namespace",
			spec: ContainerSpec{UserNS: "host"},
			want: invalidSpecPrefix + "host user namespace is forbidden",
		},
		{
			name: "limits before capability",
			spec: ContainerSpec{PidsLimit: -1, CapAdd: []string{"NET_ADMIN"}},
			want: invalidSpecPrefix + "resource limits must be non-negative",
		},
		{
			name: "capability before security option",
			spec: ContainerSpec{
				CapAdd:       []string{"NET_ADMIN"},
				SecurityOpts: []string{"seccomp=unconfined"},
			},
			want: invalidSpecPrefix + `capability "NET_ADMIN" is not allowed`,
		},
		{
			name: "security option before user namespace",
			spec: ContainerSpec{
				SecurityOpts: []string{"label=disable"},
				UserNS:       "host",
			},
			want: invalidSpecPrefix + `insecure security option "label=disable"`,
		},
	}
	for _, tt := range invalid {
		t.Run(tt.name, func(t *testing.T) {
			assertSpecError(t, validateContainerLimits(tt.spec), tt.want)
		})
	}
}

func TestValidatePortBindingCharacterization(t *testing.T) {
	valid := []struct {
		name    string
		binding PortBinding
	}{
		{
			name:    "default host ip",
			binding: PortBinding{ContainerPort: 80},
		},
		{
			name:    "ipv4 loopback",
			binding: PortBinding{HostIP: "127.0.0.1", ContainerPort: 80},
		},
		{
			name:    "ipv4 loopback range",
			binding: PortBinding{HostIP: "127.0.0.2", ContainerPort: 80},
		},
		{
			name:    "ipv6 loopback",
			binding: PortBinding{HostIP: "::1", ContainerPort: 80},
		},
		{
			name:    "host port zero",
			binding: PortBinding{HostIP: "127.0.0.1", HostPort: 0, ContainerPort: 1},
		},
		{
			name:    "host port minimum",
			binding: PortBinding{HostIP: "127.0.0.1", HostPort: 1, ContainerPort: 1},
		},
		{
			name:    "host port maximum",
			binding: PortBinding{HostIP: "127.0.0.1", HostPort: 65535, ContainerPort: 65535},
		},
		{
			name:    "protocol default",
			binding: PortBinding{HostIP: "127.0.0.1", ContainerPort: 80, Protocol: ""},
		},
		{
			name:    "protocol tcp",
			binding: PortBinding{HostIP: "127.0.0.1", ContainerPort: 80, Protocol: "tcp"},
		},
		{
			name:    "protocol upper case",
			binding: PortBinding{HostIP: "127.0.0.1", ContainerPort: 80, Protocol: "TCP"},
		},
		{
			name:    "protocol udp",
			binding: PortBinding{HostIP: "127.0.0.1", ContainerPort: 80, Protocol: "udp"},
		},
		{
			name:    "protocol mixed case",
			binding: PortBinding{HostIP: "127.0.0.1", ContainerPort: 80, Protocol: "Udp"},
		},
	}
	for _, tt := range valid {
		t.Run(tt.name, func(t *testing.T) {
			if err := validatePortBinding(tt.binding); err != nil {
				t.Fatalf("validatePortBinding() error = %v", err)
			}
		})
	}

	invalid := []struct {
		name    string
		binding PortBinding
		want    string
	}{
		{
			name:    "unspecified host ip",
			binding: PortBinding{HostIP: "0.0.0.0", ContainerPort: 80},
			want:    invalidSpecPrefix + `published host IP "0.0.0.0" must be loopback`,
		},
		{
			name:    "private host ip",
			binding: PortBinding{HostIP: "192.168.1.1", ContainerPort: 80},
			want:    invalidSpecPrefix + `published host IP "192.168.1.1" must be loopback`,
		},
		{
			name:    "ipv6 unspecified",
			binding: PortBinding{HostIP: "::", ContainerPort: 80},
			want:    invalidSpecPrefix + `published host IP "::" must be loopback`,
		},
		{
			name:    "hostname not ip",
			binding: PortBinding{HostIP: "localhost", ContainerPort: 80},
			want:    invalidSpecPrefix + `published host IP "localhost" must be loopback`,
		},
		{
			name:    "bracketed ipv6",
			binding: PortBinding{HostIP: "[::1]", ContainerPort: 80},
			want:    invalidSpecPrefix + `published host IP "[::1]" must be loopback`,
		},
		{
			name:    "host ip with space",
			binding: PortBinding{HostIP: "127.0.0.1 ", ContainerPort: 80},
			want:    invalidSpecPrefix + `published host IP "127.0.0.1 " must be loopback`,
		},
		{
			name:    "host port negative",
			binding: PortBinding{HostIP: "127.0.0.1", HostPort: -1, ContainerPort: 80},
			want:    invalidSpecPrefix + "host port -1 out of range",
		},
		{
			name:    "host port too high",
			binding: PortBinding{HostIP: "127.0.0.1", HostPort: 65536, ContainerPort: 80},
			want:    invalidSpecPrefix + "host port 65536 out of range",
		},
		{
			name:    "container port zero",
			binding: PortBinding{HostIP: "127.0.0.1", ContainerPort: 0},
			want:    invalidSpecPrefix + "container port 0 out of range",
		},
		{
			name:    "container port negative",
			binding: PortBinding{HostIP: "127.0.0.1", ContainerPort: -1},
			want:    invalidSpecPrefix + "container port -1 out of range",
		},
		{
			name:    "container port too high",
			binding: PortBinding{HostIP: "127.0.0.1", ContainerPort: 65536},
			want:    invalidSpecPrefix + "container port 65536 out of range",
		},
		{
			name:    "protocol sctp",
			binding: PortBinding{HostIP: "127.0.0.1", ContainerPort: 80, Protocol: "sctp"},
			want:    invalidSpecPrefix + `protocol "sctp" is not supported`,
		},
		{
			name:    "protocol icmp",
			binding: PortBinding{HostIP: "127.0.0.1", ContainerPort: 80, Protocol: "ICMP"},
			want:    invalidSpecPrefix + `protocol "ICMP" is not supported`,
		},
		{
			name:    "protocol padded",
			binding: PortBinding{HostIP: "127.0.0.1", ContainerPort: 80, Protocol: " tcp "},
			want:    invalidSpecPrefix + `protocol " tcp " is not supported`,
		},
		{
			name: "host ip before host port",
			binding: PortBinding{
				HostIP:        "0.0.0.0",
				HostPort:      -1,
				ContainerPort: 0,
				Protocol:      "sctp",
			},
			want: invalidSpecPrefix + `published host IP "0.0.0.0" must be loopback`,
		},
		{
			name: "host port before container port",
			binding: PortBinding{
				HostIP:        "127.0.0.1",
				HostPort:      65536,
				ContainerPort: 0,
				Protocol:      "sctp",
			},
			want: invalidSpecPrefix + "host port 65536 out of range",
		},
		{
			name: "container port before protocol",
			binding: PortBinding{
				HostIP:        "127.0.0.1",
				ContainerPort: 0,
				Protocol:      "sctp",
			},
			want: invalidSpecPrefix + "container port 0 out of range",
		},
	}
	for _, tt := range invalid {
		t.Run(tt.name, func(t *testing.T) {
			assertSpecError(t, validatePortBinding(tt.binding), tt.want)
		})
	}
}

func TestValidateMountCharacterization(t *testing.T) {
	valid := []struct {
		name  string
		mount Mount
	}{
		{
			name:  "volume",
			mount: Mount{Type: "volume", Source: "profile", Destination: "/data"},
		},
		{
			name:  "bind read only",
			mount: Mount{Type: "bind", Source: "/host/data", Destination: "/data", ReadOnly: true},
		},
		{
			name:  "socket name in destination",
			mount: Mount{Type: "volume", Source: "profile", Destination: "/var/run/docker.sock"},
		},
	}
	for _, tt := range valid {
		t.Run(tt.name, func(t *testing.T) {
			if err := validateMount(tt.mount); err != nil {
				t.Fatalf("validateMount() error = %v", err)
			}
		})
	}

	invalid := []struct {
		name  string
		mount Mount
		want  string
	}{
		{
			name:  "empty type",
			mount: Mount{Type: "", Source: "/a", Destination: "/b"},
			want:  invalidSpecPrefix + `mount type "" is not supported`,
		},
		{
			name:  "tmpfs type",
			mount: Mount{Type: "tmpfs", Source: "/a", Destination: "/b"},
			want:  invalidSpecPrefix + `mount type "tmpfs" is not supported`,
		},
		{
			name:  "empty source",
			mount: Mount{Type: "bind", Source: "", Destination: "/b"},
			want:  invalidSpecPrefix + "mount source and destination are required",
		},
		{
			name:  "whitespace source",
			mount: Mount{Type: "bind", Source: "  ", Destination: "/b"},
			want:  invalidSpecPrefix + "mount source and destination are required",
		},
		{
			name:  "empty destination",
			mount: Mount{Type: "volume", Source: "profile", Destination: ""},
			want:  invalidSpecPrefix + "mount source and destination are required",
		},
		{
			name:  "whitespace destination",
			mount: Mount{Type: "volume", Source: "profile", Destination: " "},
			want:  invalidSpecPrefix + "mount source and destination are required",
		},
		{
			name:  "docker socket",
			mount: Mount{Type: "bind", Source: "/var/run/docker.sock", Destination: "/sock"},
			want:  invalidSpecPrefix + "runtime socket mounts are forbidden",
		},
		{
			name:  "podman socket",
			mount: Mount{Type: "bind", Source: "/run/podman/podman.sock", Destination: "/sock"},
			want:  invalidSpecPrefix + "runtime socket mounts are forbidden",
		},
		{
			name:  "socket upper case",
			mount: Mount{Type: "bind", Source: "/var/run/Docker.Sock", Destination: "/sock"},
			want:  invalidSpecPrefix + "runtime socket mounts are forbidden",
		},
		{
			name:  "socket relative source",
			mount: Mount{Type: "volume", Source: "docker.sock", Destination: "/sock"},
			want:  invalidSpecPrefix + "runtime socket mounts are forbidden",
		},
		{
			name:  "comma in source",
			mount: Mount{Type: "bind", Source: "/a,b", Destination: "/b"},
			want:  invalidSpecPrefix + "mount paths must not contain commas",
		},
		{
			name:  "comma in destination",
			mount: Mount{Type: "volume", Source: "profile", Destination: "/a,b"},
			want:  invalidSpecPrefix + "mount paths must not contain commas",
		},
		{
			name:  "type before required fields",
			mount: Mount{Type: "tmpfs", Source: "", Destination: ""},
			want:  invalidSpecPrefix + `mount type "tmpfs" is not supported`,
		},
		{
			name:  "required before socket",
			mount: Mount{Type: "bind", Source: "", Destination: "/var/run/docker.sock"},
			want:  invalidSpecPrefix + "mount source and destination are required",
		},
		{
			name:  "socket before comma",
			mount: Mount{Type: "bind", Source: "/var/run/docker.sock,/a", Destination: "/b"},
			want:  invalidSpecPrefix + "runtime socket mounts are forbidden",
		},
	}
	for _, tt := range invalid {
		t.Run(tt.name, func(t *testing.T) {
			assertSpecError(t, validateMount(tt.mount), tt.want)
		})
	}
}

func TestValidateTmpfsCharacterization(t *testing.T) {
	valid := []struct {
		name  string
		tmpfs Tmpfs
	}{
		{name: "root", tmpfs: Tmpfs{Destination: "/", Size: 1}},
		{name: "tmp", tmpfs: Tmpfs{Destination: "/tmp", Size: 4096}},
		{name: "nested", tmpfs: Tmpfs{Destination: "/var/tmp/skixx", Size: 1024}},
	}
	for _, tt := range valid {
		t.Run(tt.name, func(t *testing.T) {
			if err := validateTmpfs(tt.tmpfs); err != nil {
				t.Fatalf("validateTmpfs() error = %v", err)
			}
		})
	}

	invalid := []struct {
		name  string
		tmpfs Tmpfs
		want  string
	}{
		{
			name:  "empty destination",
			tmpfs: Tmpfs{Destination: "", Size: 1024},
			want:  invalidSpecPrefix + `tmpfs "" needs an absolute destination and positive size`,
		},
		{
			name:  "relative destination",
			tmpfs: Tmpfs{Destination: "tmp", Size: 1024},
			want:  invalidSpecPrefix + `tmpfs "tmp" needs an absolute destination and positive size`,
		},
		{
			name:  "comma destination",
			tmpfs: Tmpfs{Destination: "/tmp,x", Size: 1024},
			want:  invalidSpecPrefix + `tmpfs "/tmp,x" needs an absolute destination and positive size`,
		},
		{
			name:  "zero size",
			tmpfs: Tmpfs{Destination: "/tmp", Size: 0},
			want:  invalidSpecPrefix + `tmpfs "/tmp" needs an absolute destination and positive size`,
		},
		{
			name:  "negative size",
			tmpfs: Tmpfs{Destination: "/tmp", Size: -1},
			want:  invalidSpecPrefix + `tmpfs "/tmp" needs an absolute destination and positive size`,
		},
		{
			name:  "relative and zero size",
			tmpfs: Tmpfs{Destination: "tmp", Size: 0},
			want:  invalidSpecPrefix + `tmpfs "tmp" needs an absolute destination and positive size`,
		},
	}
	for _, tt := range invalid {
		t.Run(tt.name, func(t *testing.T) {
			assertSpecError(t, validateTmpfs(tt.tmpfs), tt.want)
		})
	}
}

func TestHasControlOrSpaceCharacterization(t *testing.T) {
	tests := []struct {
		name  string
		value string
		want  bool
	}{
		{name: "empty", value: "", want: false},
		{name: "plain", value: "skixx-browser_1.2", want: false},
		{name: "unicode", value: "caf\u00e9", want: false},
		{name: "other control", value: "a\x01b", want: false},
		{name: "delete control", value: "a\x7fb", want: false},
		{name: "nul", value: "a\x00b", want: true},
		{name: "space", value: "a b", want: true},
		{name: "tab", value: "a\tb", want: true},
		{name: "carriage return", value: "a\rb", want: true},
		{name: "newline", value: "a\nb", want: true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := hasControlOrSpace(tt.value); got != tt.want {
				t.Fatalf("hasControlOrSpace(%q) = %v, want %v", tt.value, got, tt.want)
			}
		})
	}
}

func TestValidateContainerAttachmentsCharacterization(t *testing.T) {
	if err := validateContainerAttachments(ContainerSpec{}); err != nil {
		t.Fatalf("validateContainerAttachments(empty) error = %v", err)
	}

	valid := ContainerSpec{
		Publish: []PortBinding{{HostIP: "127.0.0.1", ContainerPort: 80}},
		Mounts:  []Mount{{Type: "volume", Source: "profile", Destination: "/data"}},
		Tmpfs:   []Tmpfs{{Destination: "/tmp", Size: 1}},
	}
	if err := validateContainerAttachments(valid); err != nil {
		t.Fatalf("validateContainerAttachments(valid) error = %v", err)
	}

	tests := []struct {
		name string
		spec ContainerSpec
		want string
	}{
		{
			name: "publish error",
			spec: ContainerSpec{
				Publish: []PortBinding{{HostIP: "0.0.0.0", ContainerPort: 80}},
			},
			want: invalidSpecPrefix + `published host IP "0.0.0.0" must be loopback`,
		},
		{
			name: "publish before mount",
			spec: ContainerSpec{
				Publish: []PortBinding{{HostIP: "0.0.0.0", ContainerPort: 80}},
				Mounts:  []Mount{{Type: "tmpfs", Source: "/a", Destination: "/b"}},
			},
			want: invalidSpecPrefix + `published host IP "0.0.0.0" must be loopback`,
		},
		{
			name: "mount before tmpfs",
			spec: ContainerSpec{
				Mounts: []Mount{{Type: "tmpfs", Source: "/a", Destination: "/b"}},
				Tmpfs:  []Tmpfs{{Destination: "tmp", Size: 0}},
			},
			want: invalidSpecPrefix + `mount type "tmpfs" is not supported`,
		},
		{
			name: "tmpfs error",
			spec: ContainerSpec{
				Tmpfs: []Tmpfs{{Destination: "tmp", Size: 0}},
			},
			want: invalidSpecPrefix + `tmpfs "tmp" needs an absolute destination and positive size`,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			assertSpecError(t, validateContainerAttachments(tt.spec), tt.want)
		})
	}
}

func TestValidateContainerSpecCharacterization(t *testing.T) {
	if err := validateContainerSpec(validValidationSpec()); err != nil {
		t.Fatalf("validateContainerSpec(valid) error = %v", err)
	}
	if err := validateContainerSpec(ContainerSpec{Name: "c", Image: "img"}); err != nil {
		t.Fatalf("validateContainerSpec(minimal) error = %v", err)
	}

	spec := validValidationSpec()
	spec.Name = ""
	spec.Env = map[string]string{"": "1"}
	spec.Labels = map[string]string{"": "1"}
	spec.PidsLimit = -1
	spec.Networks = []string{"host"}
	spec.NetworkAliases = []string{"bad alias"}
	spec.Publish = []PortBinding{{HostIP: "0.0.0.0", ContainerPort: 80}}
	spec.Mounts = []Mount{{Type: "tmpfs", Source: "/a", Destination: "/b"}}
	spec.Tmpfs = []Tmpfs{{Destination: "tmp", Size: 0}}
	spec.Command = []string{"ok", "bad\x00arg"}

	steps := []struct {
		name string
		fix  func(*ContainerSpec)
		want string
	}{
		{
			name: "identity first",
			want: invalidSpecPrefix + "container name is empty",
		},
		{
			name: "env after identity",
			fix:  func(spec *ContainerSpec) { spec.Name = "c" },
			want: invalidSpecPrefix + `invalid environment entry ""`,
		},
		{
			name: "labels after env",
			fix:  func(spec *ContainerSpec) { spec.Env = nil },
			want: invalidSpecPrefix + `invalid label ""`,
		},
		{
			name: "limits after labels",
			fix:  func(spec *ContainerSpec) { spec.Labels = nil },
			want: invalidSpecPrefix + "resource limits must be non-negative",
		},
		{
			name: "networks after limits",
			fix:  func(spec *ContainerSpec) { spec.PidsLimit = 0 },
			want: invalidSpecPrefix + `invalid network "host"`,
		},
		{
			name: "aliases after networks",
			fix:  func(spec *ContainerSpec) { spec.Networks = []string{"skixx-internal"} },
			want: invalidSpecPrefix + `invalid network alias "bad alias"`,
		},
		{
			name: "publish after aliases",
			fix:  func(spec *ContainerSpec) { spec.NetworkAliases = nil },
			want: invalidSpecPrefix + `published host IP "0.0.0.0" must be loopback`,
		},
		{
			name: "mount after publish",
			fix:  func(spec *ContainerSpec) { spec.Publish = nil },
			want: invalidSpecPrefix + `mount type "tmpfs" is not supported`,
		},
		{
			name: "tmpfs after mount",
			fix:  func(spec *ContainerSpec) { spec.Mounts = nil },
			want: invalidSpecPrefix + `tmpfs "tmp" needs an absolute destination and positive size`,
		},
		{
			name: "command after tmpfs",
			fix:  func(spec *ContainerSpec) { spec.Tmpfs = nil },
			want: invalidSpecPrefix + "command contains NUL",
		},
		{
			name: "valid after command fix",
			fix:  func(spec *ContainerSpec) { spec.Command = []string{"ok"} },
			want: "",
		},
	}
	for _, step := range steps {
		t.Run(step.name, func(t *testing.T) {
			if step.fix != nil {
				step.fix(&spec)
			}
			err := validateContainerSpec(spec)
			if step.want == "" {
				if err != nil {
					t.Fatalf("validateContainerSpec() error = %v", err)
				}
				return
			}
			assertSpecError(t, err, step.want)
		})
	}
}
