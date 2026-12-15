package cli

import (
	"context"
	"path/filepath"
	"testing"

	"github.com/alnah/skixx/internal/audit"
	"github.com/alnah/skixx/internal/browser"
)

// approvalBrowser records the consent marker carried by the context that
// reaches each approval-capable browser capability.
type approvalBrowser struct {
	*fakeBrowser
	approvals int
	scripted  bool
}

func (fake *approvalBrowser) record(ctx context.Context) {
	fake.approvals++
	fake.scripted = audit.ScriptedApproval(ctx)
}

func (fake *approvalBrowser) OpenPage(
	ctx context.Context,
	request browser.OpenPageRequest,
) (browser.PageInfo, error) {
	fake.record(ctx)
	return fake.fakeBrowser.OpenPage(ctx, request)
}

func (fake *approvalBrowser) Screenshot(ctx context.Context, request browser.ScreenshotRequest) error {
	fake.record(ctx)
	return fake.fakeBrowser.Screenshot(ctx, request)
}

func (fake *approvalBrowser) PDF(ctx context.Context, request browser.PDFRequest) error {
	fake.record(ctx)
	return fake.fakeBrowser.PDF(ctx, request)
}

func (fake *approvalBrowser) Download(
	ctx context.Context,
	request browser.DownloadRequest,
) (browser.CapturedDownload, error) {
	fake.record(ctx)
	return fake.fakeBrowser.Download(ctx, request)
}

func (fake *approvalBrowser) Click(ctx context.Context, request browser.InteractionRequest) error {
	fake.record(ctx)
	return fake.fakeBrowser.Click(ctx, request)
}

func (fake *approvalBrowser) Input(ctx context.Context, request browser.InputRequest) error {
	fake.record(ctx)
	return fake.fakeBrowser.Input(ctx, request)
}

// TestBrowserApprovalCommandsMarkScriptedApproval pins the service context
// contract: --yes marks explicit consent, its absence leaves the context clean.
func TestBrowserApprovalCommandsMarkScriptedApproval(t *testing.T) {
	tests := []struct {
		name string
		args func(*testing.T) []string
	}{
		{
			name: "page open",
			args: func(*testing.T) []string {
				return []string{"browser", "page", "open", "https://example.test"}
			},
		},
		{
			name: "capture screenshot",
			args: func(t *testing.T) []string {
				t.Helper()
				return []string{
					"browser", "capture", "screenshot", "https://example.test",
					"--output-file", filepath.Join(t.TempDir(), "shot.png"),
				}
			},
		},
		{
			name: "capture pdf",
			args: func(t *testing.T) []string {
				t.Helper()
				return []string{
					"browser", "capture", "pdf", "https://example.test",
					"--output-file", filepath.Join(t.TempDir(), "page.pdf"),
				}
			},
		},
		{
			name: "capture download",
			args: func(t *testing.T) []string {
				t.Helper()
				return []string{
					"browser", "capture", "download", "a.save",
					"--output-file", filepath.Join(t.TempDir(), "file.pdf"),
				}
			},
		},
		{
			name: "interact click",
			args: func(*testing.T) []string {
				return []string{"browser", "interact", "click", "#go"}
			},
		},
		{
			name: "interact type",
			args: func(*testing.T) []string {
				return []string{"browser", "interact", "type", "#query", "skixx"}
			},
		},
	}

	for _, tt := range tests {
		t.Run(tt.name+"/without yes", func(t *testing.T) {
			harness := newCommandHarness()
			recorder := &approvalBrowser{fakeBrowser: harness.browser}
			harness.deps.Browser = recorder

			_, stderr, err := harness.execute(tt.args(t)...)
			if err != nil {
				t.Fatalf("execute %q without --yes: %v\nstderr: %s", tt.name, err, stderr)
			}
			if recorder.approvals != 1 {
				t.Fatalf("service calls = %d, want 1", recorder.approvals)
			}
			if recorder.scripted {
				t.Fatal("ScriptedApproval(ctx) = true without --yes, want false")
			}
		})

		t.Run(tt.name+"/with yes", func(t *testing.T) {
			for _, position := range []string{"before", "after"} {
				t.Run(position, func(t *testing.T) {
					harness := newCommandHarness()
					recorder := &approvalBrowser{fakeBrowser: harness.browser}
					harness.deps.Browser = recorder

					args := placeApprovalFlag(tt.args(t), position, "--yes")
					_, stderr, err := harness.execute(args...)
					if err != nil {
						t.Fatalf("execute %q with --yes %s: %v\nstderr: %s", tt.name, position, err, stderr)
					}
					if recorder.approvals != 1 {
						t.Fatalf("service calls = %d, want 1", recorder.approvals)
					}
					if !recorder.scripted {
						t.Fatal("ScriptedApproval(ctx) = false with --yes, want true")
					}
				})
			}
		})
	}
}
