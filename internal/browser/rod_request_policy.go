package browser

import (
	"fmt"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
)

// readOnlyWebSocketBlockScript replaces WebSocket construction in every new
// document because Chrome URL blocking does not apply to WebSocket handshakes.
const readOnlyWebSocketBlockScript = `(() => {
  const OriginalWebSocket = window.WebSocket;
  if (!OriginalWebSocket) {
    return;
  }
  const deny = function () {
    throw new DOMException("WebSocket is blocked by the browser request policy", "SecurityError");
  };
  for (const key of ["CONNECTING", "OPEN", "CLOSING", "CLOSED"]) {
    Object.defineProperty(deny, key, { value: OriginalWebSocket[key] });
  }
  Object.defineProperty(deny, "prototype", { value: OriginalWebSocket.prototype });
  Object.defineProperty(window, "WebSocket", {
    configurable: false,
    writable: false,
    value: deny,
  });
})();`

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
		if err := blockReadOnlyWebSockets(page); err != nil {
			return err
		}
	}
	if policy.Mode != ModeReadOnly && worker.downloadContainerDir != "" {
		if err := (proto.BrowserSetDownloadBehavior{
			Behavior:         proto.BrowserSetDownloadBehaviorBehaviorAllow,
			DownloadPath:     worker.downloadContainerDir,
			BrowserContextID: worker.browser.BrowserContextID,
		}).Call(worker.browser); err != nil {
			return fmt.Errorf("enable browser downloads: %w", err)
		}
	}
	if policy.Mode != ModeReadOnly {
		return nil
	}
	return worker.startFetchPolicy(page)
}

var enableFetchCommand = func(page *rod.Page) error {
	return (proto.FetchEnable{
		Patterns: []*proto.FetchRequestPattern{{URLPattern: "*"}},
	}).Call(page.Browser())
}

func enableFetchPolicy(page *rod.Page) error {
	return enableFetchCommand(page)
}

// startFetchPolicy enables one browser-level Fetch domain so the policy also
// sees requests issued by service workers and other out-of-page targets.
func (worker *rodWorker) startFetchPolicy(page *rod.Page) error {
	worker.fetchOnce.Do(func() {
		// Start Rod's lazy event channel before enabling Fetch. Enabling Fetch
		// first can pause a request before the channel subscriber exists, which
		// leaves navigation stuck. The explicit enable below is the activation
		// barrier; it runs before any navigation and is required.
		wait := worker.browser.EachEvent(func(event *proto.FetchRequestPaused) bool {
			worker.handlePausedRequest(event)
			return false
		})
		go wait()
		worker.fetchErr = enableFetchPolicy(page)
	})
	if worker.fetchErr != nil {
		return fmt.Errorf("enable browser fetch policy: %w", worker.fetchErr)
	}
	return nil
}

func blockReadOnlyWebSockets(page *rod.Page) error {
	if page == nil {
		return nil
	}
	if _, err := page.EvalOnNewDocument(readOnlyWebSocketBlockScript); err != nil {
		return fmt.Errorf("block browser websockets: %w", err)
	}
	return nil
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

func (worker *rodWorker) handlePausedRequest(event *proto.FetchRequestPaused) {
	if event == nil {
		return
	}
	if worker.browser == nil {
		return
	}
	if event.Request == nil {
		worker.failPausedRequest(event.RequestID)
		return
	}
	decision := worker.requestPolicy.AllowedMethod(event.Request.Method)
	if !decision.Allowed || decision.ApprovalRequired {
		worker.failPausedRequest(event.RequestID)
		return
	}
	_ = (proto.FetchContinueRequest{RequestID: event.RequestID}).Call(worker.browser)
}

func (worker *rodWorker) failPausedRequest(requestID proto.FetchRequestID) {
	_ = (proto.FetchFailRequest{
		RequestID:   requestID,
		ErrorReason: proto.NetworkErrorReasonBlockedByClient,
	}).Call(worker.browser)
}
