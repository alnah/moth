package browser

import (
	"context"
	"fmt"
	"net"
	"net/url"
	"strings"
)

func (service *PersistentService) allow(ctx context.Context, action Action, host string) error {
	if service.policy.Mode == "" {
		return nil
	}
	decision := service.policy.AllowAction(action, host)
	if !decision.Allowed {
		return fmt.Errorf("%w: %s", ErrPolicyDenied, decision.Reason)
	}
	if decision.ApprovalRequired && !ApprovalGranted(ctx) {
		return fmt.Errorf("%w: %s", ErrApprovalRequired, decision.Reason)
	}
	return nil
}

func policyHostFromURL(raw string) string {
	parsed, err := url.Parse(strings.TrimSpace(raw))
	if err != nil {
		return ""
	}
	return parsed.Hostname()
}

func policyHostFromHostPort(raw string) string {
	host, _, err := net.SplitHostPort(strings.TrimSpace(raw))
	if err != nil {
		return strings.Trim(strings.TrimSpace(raw), "[]")
	}
	return strings.Trim(host, "[]")
}
