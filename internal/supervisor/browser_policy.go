package supervisor

import "github.com/alnah/skixx/internal/browser"

func requestPolicyForConfig(mode string, approvalHosts []string, criticalActions []string) browser.RequestPolicy {
	var policy browser.RequestPolicy
	switch browser.Mode(mode) {
	case browser.ModeInteractive:
		policy = browser.InteractiveRequestPolicy()
	case browser.ModeApproval:
		policy = browser.ApprovalRequestPolicy()
	default:
		policy = browser.ReadOnlyRequestPolicy()
	}
	policy = policy.WithApprovalHosts(approvalHosts...)
	actions := make([]browser.Action, 0, len(criticalActions))
	for _, action := range criticalActions {
		actions = append(actions, browser.Action(action))
	}
	return policy.WithCriticalActions(actions...)
}
