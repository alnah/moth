package cli

import (
	"context"

	"github.com/spf13/cobra"

	"github.com/alnah/moth/internal/browser"
	"github.com/alnah/moth/internal/content"
)

const (
	browserCaptureScreenshotID CommandID = "browser.capture.screenshot"
	browserCapturePDFID        CommandID = "browser.capture.pdf"
	browserCaptureDownloadID   CommandID = "browser.capture.download"
)

// newBrowserCaptureGroup builds the browser artifact capture command group.
func newBrowserCaptureGroup(rootOptions *rootFlags, deps *Dependencies, catalog *Catalog) *cobra.Command {
	group := newCommandGroup("capture", "Capture browser artifacts")
	group.AddCommand(
		newBrowserCaptureScreenshotCommand(rootOptions, deps, catalog),
		newBrowserCapturePDFCommand(rootOptions, deps, catalog),
		newBrowserCaptureDownloadCommand(rootOptions, deps, catalog),
	)
	return group
}

func newBrowserCaptureScreenshotCommand(
	rootOptions *rootFlags,
	deps *Dependencies,
	catalog *Catalog,
) *cobra.Command {
	var fullPage bool
	approval := approvalFlags{}
	return newBrowserCommand(rootOptions, catalog, browserCommand{
		id:            browserCaptureScreenshotID,
		use:           "screenshot <url>",
		short:         "Capture a page screenshot",
		args:          1,
		expectation:   "exactly one URL",
		navigationURL: true,
		approval:      &approval,
		validate: func(*cobra.Command) error {
			return requireBrowserOutputFile(browserCaptureScreenshotID, rootOptions.Output.OutputFile)
		},
		flags: func(cmd *cobra.Command) {
			cmd.Flags().BoolVar(&fullPage, "full-page", false, "capture full page")
		},
		run: func(ctx context.Context, args []string) (any, error) {
			if err := prepareArtifactFile(rootOptions.Output.OutputFile); err != nil {
				return nil, err
			}
			request := browser.ScreenshotRequest{
				URL:      args[0],
				Path:     rootOptions.Output.OutputFile,
				FullPage: fullPage,
				MaxBytes: rootOptions.Runtime.Limits.MaxBytes,
			}
			if err := deps.Browser.Screenshot(ctx, request); err != nil {
				return nil, err
			}
			pack := browserArtifactPack(content.KindImage, request.URL, nil)
			return withArtifactPath(pack, request.Path, "image/png"), nil
		},
	})
}

func newBrowserCapturePDFCommand(rootOptions *rootFlags, deps *Dependencies, catalog *Catalog) *cobra.Command {
	approval := approvalFlags{}
	return newBrowserCommand(rootOptions, catalog, browserCommand{
		id:            browserCapturePDFID,
		use:           "pdf <url>",
		short:         "Capture a page PDF",
		args:          1,
		expectation:   "exactly one URL",
		navigationURL: true,
		approval:      &approval,
		validate: func(*cobra.Command) error {
			return requireBrowserOutputFile(browserCapturePDFID, rootOptions.Output.OutputFile)
		},
		run: func(ctx context.Context, args []string) (any, error) {
			if err := prepareArtifactFile(rootOptions.Output.OutputFile); err != nil {
				return nil, err
			}
			request := browser.PDFRequest{
				URL:      args[0],
				Path:     rootOptions.Output.OutputFile,
				MaxBytes: rootOptions.Runtime.Limits.MaxBytes,
			}
			if err := deps.Browser.PDF(ctx, request); err != nil {
				return nil, err
			}
			pack := browserArtifactPack(content.KindPDF, request.URL, nil)
			return withArtifactPath(pack, request.Path, "application/pdf"), nil
		},
	})
}

func newBrowserCaptureDownloadCommand(
	rootOptions *rootFlags,
	deps *Dependencies,
	catalog *Catalog,
) *cobra.Command {
	var pageID string
	var host string
	approval := approvalFlags{}
	return newBrowserCommand(rootOptions, catalog, browserCommand{
		id:          browserCaptureDownloadID,
		use:         "download <selector>",
		short:       "Capture a browser download",
		args:        1,
		expectation: "exactly one selector",
		approval:    &approval,
		validate: func(*cobra.Command) error {
			return requireBrowserOutputFile(browserCaptureDownloadID, rootOptions.Output.OutputFile)
		},
		flags: func(cmd *cobra.Command) {
			addBrowserPageIDFlag(cmd, &pageID)
			addBrowserHostFlag(cmd, &host)
		},
		run: func(ctx context.Context, args []string) (any, error) {
			if err := prepareArtifactFile(rootOptions.Output.OutputFile); err != nil {
				return nil, err
			}
			result, err := deps.Browser.Download(ctx, browser.DownloadRequest{
				PageID: pageID, Selector: args[0], Path: rootOptions.Output.OutputFile, Host: host,
			})
			if err != nil {
				return nil, err
			}
			pack := browserArtifactPack(content.KindFile, "", map[string]any{
				"bytes":        result.Bytes,
				"content_type": result.ContentType,
			})
			return withArtifactPath(pack, result.Path, result.ContentType), nil
		},
	})
}
