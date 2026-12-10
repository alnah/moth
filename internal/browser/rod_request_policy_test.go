package browser

import (
	"errors"
	"strings"
	"testing"

	"github.com/go-rod/rod"
)

func TestConfigureRequestPolicySkipsZeroPolicy(t *testing.T) {
	original := enableFetchCommand
	t.Cleanup(func() { enableFetchCommand = original })
	called := false
	enableFetchCommand = func(*rod.Page) error {
		called = true
		return nil
	}
	worker := &rodWorker{}
	if err := worker.configureRequestPolicy(nil); err != nil {
		t.Fatalf("configureRequestPolicy(zero) error = %v", err)
	}
	if called {
		t.Fatal("Fetch.enable called for zero policy")
	}
}

func TestEnableFetchPolicyPropagatesCommandError(t *testing.T) {
	original := enableFetchCommand
	t.Cleanup(func() { enableFetchCommand = original })
	called := false
	enableFetchCommand = func(*rod.Page) error {
		called = true
		return errors.New("fetch enable failed")
	}
	err := enableFetchPolicy(nil)
	if !called {
		t.Fatal("Fetch.enable was not called")
	}
	if err == nil || !strings.Contains(err.Error(), "fetch enable failed") {
		t.Fatalf("enableFetchPolicy() error = %v, want propagated fetch error", err)
	}
}

func TestHandlePausedRequestIgnoresNilEvent(t *testing.T) {
	worker := &rodWorker{requestPolicy: InteractiveRequestPolicy()}
	worker.handlePausedRequest(nil, nil)
}

func TestConfigurePageDownloadPolicySkipsNonReadonly(t *testing.T) {
	worker := &rodWorker{requestPolicy: InteractiveRequestPolicy()}
	if err := worker.configurePageDownloadPolicy(nil); err != nil {
		t.Fatalf("configurePageDownloadPolicy(interactive) error = %v", err)
	}
	worker = &rodWorker{}
	if err := worker.configurePageDownloadPolicy(nil); err != nil {
		t.Fatalf("configurePageDownloadPolicy(zero) error = %v", err)
	}
}
