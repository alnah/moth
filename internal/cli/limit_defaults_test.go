package cli

import (
	"strings"
	"testing"

	"github.com/alnah/skixx/internal/limits"
)

// TestLimitEffectiveValueReachesEveryProvider pins the effective limit sent to
// every discovery provider: the documented default when neither flag nor config
// sets it, the flag value, and the merged config value.
func TestLimitEffectiveValueReachesEveryProvider(t *testing.T) {
	configPath := writeCLIConfigFile(t, `{"limits": {"limit": 13}}`)

	cases := []struct {
		name string
		args []string
		want int
	}{
		{name: "default", want: limits.DefaultLimit},
		{name: "flag", args: []string{"--limit", "7"}, want: 7},
		{name: "config", args: []string{"--config", configPath}, want: 13},
	}

	for _, probe := range limitProviderProbes() {
		t.Run(probe.name, func(t *testing.T) {
			for _, tt := range cases {
				t.Run(tt.name, func(t *testing.T) {
					harness := newCommandHarness()
					args := append(append([]string{}, tt.args...), probe.args...)

					stdout, stderr, err := harness.execute(args...)
					if err != nil {
						t.Fatalf("execute %q: %v\nstderr: %s", strings.Join(args, " "), err, stderr)
					}
					assertContentPackJSON(t, stdout)
					if got := probe.calls(harness); got != 1 {
						t.Fatalf("provider calls = %d, want 1", got)
					}
					if got := probe.count(harness); got != tt.want {
						t.Fatalf("provider limit = %d, want %d", got, tt.want)
					}
				})
			}
		})
	}
}
