package cli

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/alnah/skixx/internal/egress"
)

func addEgressProxyCommand(root *cobra.Command) {
	cmd := &cobra.Command{
		Use:    "egress-proxy",
		Short:  "Run the internal egress proxy",
		Hidden: true,
		RunE: func(cmd *cobra.Command, _ []string) error {
			return serveEgressProxy(cmd.Context())
		},
	}
	markCommandWithoutDependencies(cmd)
	root.AddCommand(cmd)
}

func serveEgressProxy(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	listen := envString("SKIXX_EGRESS_LISTEN", "0.0.0.0:8080")
	policy := egressPolicyFromEnvironment()
	logger := slog.New(slog.NewTextHandler(os.Stderr, nil))
	proxy := &egress.Proxy{Policy: policy, Logger: logger}
	server := &http.Server{
		Addr:              listen,
		Handler:           proxy,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	errCh := make(chan error, 2)
	go func() {
		errCh <- server.ListenAndServe()
	}()

	var relayListener net.Listener
	relayTarget := envString("SKIXX_CDP_RELAY_TARGET", "")
	if relayTarget != "" {
		var err error
		var listenConfig net.ListenConfig
		relayListener, err = listenConfig.Listen(
			ctx, "tcp", envString("SKIXX_CDP_RELAY_LISTEN", "0.0.0.0:9223"),
		)
		if err != nil {
			_ = server.Close()
			return fmt.Errorf("listen cdp relay: %w", err)
		}
		relay := &egress.CDPRelay{Target: relayTarget, Logger: logger}
		go func() {
			errCh <- relay.Serve(ctx, relayListener)
		}()
	}

	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if relayListener != nil {
			_ = relayListener.Close()
		}
		return server.Shutdown(shutdownCtx)
	case err := <-errCh:
		if relayListener != nil {
			_ = relayListener.Close()
		}
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = server.Shutdown(shutdownCtx)
		if errors.Is(err, http.ErrServerClosed) || err == nil {
			return nil
		}
		return fmt.Errorf("serve egress proxy: %w", err)
	}
}

func egressPolicyFromEnvironment() egress.Policy {
	policy := egress.DefaultPolicy()
	policy.AllowHosts = envList("SKIXX_EGRESS_ALLOW_HOSTS")
	ports := envIntList("SKIXX_EGRESS_ALLOW_PORTS")
	if len(ports) > 0 {
		policy.AllowPorts = ports
	}
	return policy
}

func envString(name string, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(name)); value != "" {
		return value
	}
	return fallback
}

func envList(name string) []string {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return nil
	}
	values := []string{}
	for value := range strings.SplitSeq(raw, ",") {
		if value = strings.TrimSpace(value); value != "" {
			values = append(values, value)
		}
	}
	return values
}

func envIntList(name string) []int {
	raw := strings.TrimSpace(os.Getenv(name))
	if raw == "" {
		return nil
	}
	values := []int{}
	for value := range strings.SplitSeq(raw, ",") {
		port, err := strconv.Atoi(strings.TrimSpace(value))
		if err == nil && port > 0 && port <= 65535 {
			values = append(values, port)
		}
	}
	return values
}
