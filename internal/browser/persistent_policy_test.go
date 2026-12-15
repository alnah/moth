//nolint:lll // Policy fixtures keep action, host and expected sentinel explicit.
package browser

import (
	"context"
	"errors"
	"testing"
)

func TestPersistentServiceReadOnlyRefusesEffectsBeforeState(t *testing.T) {
	service := NewPersistentService(PersistentServiceOptions{Policy: ReadOnlyRequestPolicy()})
	tests := []struct {
		name string
		run  func() error
		want error
	}{
		{name: "input", run: func() error { return service.Input(context.Background(), InputRequest{Selector: "input"}) }, want: ErrPolicyDenied},
		{name: "download", run: func() error {
			_, err := service.Download(context.Background(), DownloadRequest{Selector: "a", Path: "file"})
			return err
		}, want: ErrPolicyDenied},
		{name: "connect", run: func() error {
			_, err := service.Connect(context.Background(), ConnectRequest{HostPort: "127.0.0.1:9222"})
			return err
		}, want: ErrPolicyDenied},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if err := tt.run(); !errors.Is(err, tt.want) {
				t.Fatalf("error = %v, want %v", err, tt.want)
			}
		})
	}
}

func TestPersistentServiceReadOnlyRefusesClickBeforeConnecting(t *testing.T) {
	stateDirs := newTestStateDirs(t)
	browser := newFakePersistentBrowser()
	connector := newFakePersistentConnector(map[string]*fakePersistentBrowser{"ws://owned": browser})
	service := NewPersistentService(PersistentServiceOptions{
		StateDirs: stateDirs,
		Connector: connector,
		Policy:    ReadOnlyRequestPolicy(),
		Clock:     fixedPersistentClock,
	})
	writeTestState(t, stateDirs.Local, map[string]any{
		"debug_url":      "ws://owned",
		"owned":          true,
		"active_page_id": "page-1",
	})

	err := service.Click(context.Background(), InteractionRequest{
		Selector: "a",
		Host:     "example.test",
	})
	if !errors.Is(err, ErrPolicyDenied) {
		t.Fatalf("Click(readonly) error = %v, want ErrPolicyDenied", err)
	}
	if errors.Is(err, ErrApprovalRequired) {
		t.Fatalf("Click(readonly) error = %v, want no approval path", err)
	}
	if len(connector.connected) != 0 {
		t.Fatalf("Click(readonly) connections = %#v, want none", connector.connected)
	}
	if len(browser.actions) != 0 {
		t.Fatalf("Click(readonly) browser actions = %#v, want none", browser.actions)
	}
}

func TestPersistentServiceApprovalRequiresConfiguredAction(t *testing.T) {
	policy := ApprovalRequestPolicy().WithCriticalActions(ActionInput, ActionDownload)
	service := NewPersistentService(PersistentServiceOptions{Policy: policy})
	if err := service.Input(context.Background(), InputRequest{Selector: "input"}); !errors.Is(err, ErrApprovalRequired) {
		t.Fatalf("Input(critical) error = %v, want ErrApprovalRequired", err)
	}
	if _, err := service.Download(context.Background(), DownloadRequest{Selector: "a", Path: "file"}); !errors.Is(err, ErrApprovalRequired) {
		t.Fatalf("Download(critical) error = %v, want ErrApprovalRequired", err)
	}
	openPolicy := ApprovalRequestPolicy().WithApprovalHosts("example.org")
	openService := NewPersistentService(PersistentServiceOptions{Policy: openPolicy})
	if _, err := openService.OpenPage(context.Background(), OpenPageRequest{URL: "https://example.org/account"}); !errors.Is(err, ErrApprovalRequired) {
		t.Fatalf("OpenPage(approval host) error = %v, want ErrApprovalRequired", err)
	}
	if err := openService.Screenshot(context.Background(), ScreenshotRequest{URL: "https://example.org/shot", Path: "shot.png"}); !errors.Is(err, ErrApprovalRequired) {
		t.Fatalf("Screenshot(approval host) error = %v, want ErrApprovalRequired", err)
	}
	if err := openService.PDF(context.Background(), PDFRequest{URL: "https://example.org/pdf", Path: "pdf"}); !errors.Is(err, ErrApprovalRequired) {
		t.Fatalf("PDF(approval host) error = %v, want ErrApprovalRequired", err)
	}
}

func TestPersistentServiceAuthenticatedApprovalAllowsAction(t *testing.T) {
	service := NewPersistentService(PersistentServiceOptions{
		Policy: ApprovalRequestPolicy().WithCriticalActions(ActionInput),
	})
	if err := service.allow(context.Background(), ActionInput, ""); !errors.Is(err, ErrApprovalRequired) {
		t.Fatalf("allow(unapproved) error = %v, want ErrApprovalRequired", err)
	}
	if err := service.allow(WithApproval(context.Background()), ActionInput, ""); err != nil {
		t.Fatalf("allow(approved) error = %v, want nil", err)
	}
}

func TestPersistentServiceInteractiveAllowsLocalEffects(t *testing.T) {
	dirs := newTestStateDirs(t)
	browser := newFakePersistentBrowser()
	connector := newFakePersistentConnector(map[string]*fakePersistentBrowser{"ws://owned": browser})
	service := NewPersistentService(PersistentServiceOptions{
		StateDirs: dirs,
		Launcher:  &fakePersistentLauncher{result: LaunchResult{DebugURL: "ws://owned"}},
		Connector: connector,
		Policy:    InteractiveRequestPolicy(),
		Clock:     fixedPersistentClock,
	})
	ctx := context.Background()
	if _, err := service.Start(ctx, StartRequest{Scope: "local"}); err != nil {
		t.Fatalf("Start() error = %v", err)
	}
	if _, err := service.OpenPage(ctx, OpenPageRequest{URL: "https://example.test"}); err != nil {
		t.Fatalf("OpenPage() error = %v", err)
	}
	if err := service.Input(ctx, InputRequest{Selector: "input", Text: "skixx"}); err != nil {
		t.Fatalf("Input(interactive) error = %v", err)
	}
	if _, err := service.Download(ctx, DownloadRequest{Selector: "a", Path: "file"}); err != nil {
		t.Fatalf("Download(interactive) error = %v", err)
	}
}
