package browser

import (
	"fmt"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
)

func (worker *rodWorker) configureRequestPolicy(page *rod.Page) error {
	policy := worker.requestPolicy
	if policy.Mode == "" {
		return nil
	}
	if policy.Mode == ModeReadOnly {
		if err := (proto.BrowserSetDownloadBehavior{
			Behavior:         proto.BrowserSetDownloadBehaviorBehaviorDeny,
			BrowserContextID: worker.browser.BrowserContextID,
		}).Call(worker.browser); err != nil {
			return fmt.Errorf("deny browser downloads: %w", err)
		}
		if err := (proto.NetworkSetBlockedURLs{Urls: []string{"ws://*", "wss://*"}}).Call(page); err != nil {
			return fmt.Errorf("block browser websockets: %w", err)
		}
	}
	// Start Rod's lazy event channel before enabling Fetch. Enabling Fetch
	// first can pause a request before the channel subscriber exists, which
	// leaves navigation stuck. The explicit enable below is the activation
	// barrier; it runs before any navigation and is required.
	wait := page.EachEvent(func(event *proto.FetchRequestPaused) bool {
		worker.handlePausedRequest(page, event)
		return false
	})
	go wait()
	if err := enableFetchPolicy(page); err != nil {
		return fmt.Errorf("enable browser fetch policy: %w", err)
	}
	return nil
}

var enableFetchCommand = func(page *rod.Page) error {
	return (proto.FetchEnable{
		Patterns: []*proto.FetchRequestPattern{{URLPattern: "*"}},
	}).Call(page)
}

func enableFetchPolicy(page *rod.Page) error {
	return enableFetchCommand(page)
}

func (worker *rodWorker) configurePageDownloadPolicy(page *rod.Page) error {
	if worker.requestPolicy.Mode != ModeReadOnly {
		return nil
	}
	if err := (proto.PageSetDownloadBehavior{
		Behavior: proto.PageSetDownloadBehaviorBehaviorDeny,
	}).Call(page); err != nil {
		return fmt.Errorf("deny page downloads: %w", err)
	}
	return nil
}

func (worker *rodWorker) handlePausedRequest(page *rod.Page, event *proto.FetchRequestPaused) {
	if event == nil || event.Request == nil {
		if event != nil {
			_ = (proto.FetchFailRequest{
				RequestID:   event.RequestID,
				ErrorReason: proto.NetworkErrorReasonBlockedByClient,
			}).Call(page)
		}
		return
	}
	decision := worker.requestPolicy.AllowedMethod(event.Request.Method)
	if !decision.Allowed || decision.ApprovalRequired {
		_ = (proto.FetchFailRequest{
			RequestID:   event.RequestID,
			ErrorReason: proto.NetworkErrorReasonBlockedByClient,
		}).Call(page)
		return
	}
	_ = (proto.FetchContinueRequest{RequestID: event.RequestID}).Call(page)
}
