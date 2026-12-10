package cli

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/alnah/moth/internal/browser"
)

func newBrowserCaptureScreenshotCommand(
	rootOptions *rootFlags,
	deps *Dependencies,
	catalog *Catalog,
) *cobra.Command {
	var outputFile string
	var fullPage bool
	cmd := &cobra.Command{
		Use:   "screenshot <url>",
		Short: "Capture a page screenshot",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 {
				return newInvalidArgumentsError(errors.New("browser capture screenshot accepts exactly one URL"))
			}
			if outputFile == "" {
				return newInvalidArgumentsError(errors.New("browser capture screenshot requires --output-file"))
			}
			ctx, cancel := commandContext(cmd, rootOptions)
			defer cancel()
			request := browser.ScreenshotRequest{
				URL:      args[0],
				Path:     outputFile,
				FullPage: fullPage,
				MaxBytes: rootOptions.Runtime.Limits.MaxBytes,
			}
			if err := deps.Browser.Screenshot(ctx, request); err != nil {
				return fmt.Errorf("browser capture screenshot: %w", err)
			}
			return renderResult(cmd, rootOptions.Output, screenshotPack(request))
		},
	}
	cmd.Flags().StringVar(&outputFile, "output-file", "", "write the screenshot to a file")
	cmd.Flags().BoolVar(&fullPage, "full-page", false, "capture full page")
	attachCommandSpec(catalog, cmd, newBrowserCommandSpec("browser.capture.screenshot"))
	return cmd
}

func newBrowserCapturePDFCommand(rootOptions *rootFlags, deps *Dependencies, catalog *Catalog) *cobra.Command {
	var outputFile string
	cmd := &cobra.Command{
		Use:   "pdf <url>",
		Short: "Capture a page PDF",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 {
				return newInvalidArgumentsError(errors.New("browser capture pdf accepts exactly one URL"))
			}
			if outputFile == "" {
				return newInvalidArgumentsError(errors.New("browser capture pdf requires --output-file"))
			}
			ctx, cancel := commandContext(cmd, rootOptions)
			defer cancel()
			request := browser.PDFRequest{
				URL:      args[0],
				Path:     outputFile,
				MaxBytes: rootOptions.Runtime.Limits.MaxBytes,
			}
			if err := deps.Browser.PDF(ctx, request); err != nil {
				return fmt.Errorf("browser capture pdf: %w", err)
			}
			return renderResult(cmd, rootOptions.Output, browserPDFPack(request))
		},
	}
	cmd.Flags().StringVar(&outputFile, "output-file", "", "write the PDF to a file")
	attachCommandSpec(catalog, cmd, newBrowserCommandSpec("browser.capture.pdf"))
	return cmd
}

func newBrowserCaptureDownloadCommand(
	rootOptions *rootFlags,
	deps *Dependencies,
	catalog *Catalog,
) *cobra.Command {
	var outputFile string
	var pageID string
	var host string
	cmd := &cobra.Command{
		Use:   "download <selector>",
		Short: "Capture a browser download",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 {
				return newInvalidArgumentsError(errors.New("browser capture download accepts exactly one selector"))
			}
			if outputFile == "" {
				return newInvalidArgumentsError(errors.New("browser capture download requires --output-file"))
			}
			ctx, cancel := commandContext(cmd, rootOptions)
			defer cancel()
			result, err := deps.Browser.Download(ctx, browser.DownloadRequest{
				PageID:   pageID,
				Selector: args[0],
				Path:     outputFile,
				Host:     host,
			})
			if err != nil {
				return fmt.Errorf("browser capture download: %w", err)
			}
			return renderResult(cmd, rootOptions.Output, downloadPack(result))
		},
	}
	cmd.Flags().StringVar(&outputFile, "output-file", "", "write the download to a file")
	addBrowserPageIDFlag(cmd, &pageID)
	addBrowserHostFlag(cmd, &host)
	attachCommandSpec(catalog, cmd, newBrowserCommandSpec("browser.capture.download"))
	return cmd
}

func newBrowserInspectAccessibilityCommand(
	rootOptions *rootFlags,
	deps *Dependencies,
	catalog *Catalog,
) *cobra.Command {
	flags := browserSessionFlags{}
	var maxDepth int
	cmd := &cobra.Command{
		Use:   "accessibility",
		Short: "Extract the accessibility tree",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 0 {
				return newInvalidArgumentsError(errors.New("browser inspect accessibility accepts no positional arguments"))
			}
			ctx, cancel := commandContext(cmd, rootOptions)
			defer cancel()
			tree, err := deps.Browser.AccessibilityTree(ctx, browser.AccessibilityRequest{
				ProfileName: flags.Profile,
				SessionName: flags.Session,
				PageID:      flags.PageID,
				MaxDepth:    maxDepth,
			})
			if err != nil {
				return fmt.Errorf("browser inspect accessibility: %w", err)
			}
			return renderResult(cmd, rootOptions.Output, browserAccessibilityResult(tree))
		},
	}
	addBrowserPageFlags(cmd, &flags)
	cmd.Flags().IntVar(&maxDepth, "max-depth", 0, "maximum tree depth")
	attachCommandSpec(catalog, cmd, newBrowserCommandSpec("browser.inspect.accessibility"))
	return cmd
}

func newBrowserInspectChallengeCommand(
	rootOptions *rootFlags,
	deps *Dependencies,
	catalog *Catalog,
) *cobra.Command {
	flags := browserSessionFlags{}
	cmd := &cobra.Command{
		Use:   "challenge",
		Short: "Detect manual challenge state",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 0 {
				return newInvalidArgumentsError(errors.New("browser inspect challenge accepts no positional arguments"))
			}
			ctx, cancel := commandContext(cmd, rootOptions)
			defer cancel()
			challenge, err := deps.Browser.DetectManualChallenge(ctx, browser.ManualChallengeRequest{
				ProfileName: flags.Profile,
				SessionName: flags.Session,
				PageID:      flags.PageID,
			})
			if err != nil {
				return fmt.Errorf("browser inspect challenge: %w", err)
			}
			return renderResult(cmd, rootOptions.Output, browserChallengeResult(challenge))
		},
	}
	addBrowserPageFlags(cmd, &flags)
	attachCommandSpec(catalog, cmd, newBrowserCommandSpec("browser.inspect.challenge"))
	return cmd
}

func newBrowserInspectMetadataCommand(
	rootOptions *rootFlags,
	deps *Dependencies,
	catalog *Catalog,
) *cobra.Command {
	var maxHeaderBytes int
	cmd := &cobra.Command{
		Use:   "metadata <url>",
		Short: "Capture response metadata",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 {
				return newInvalidArgumentsError(errors.New("browser inspect metadata accepts exactly one URL"))
			}
			ctx, cancel := commandContext(cmd, rootOptions)
			defer cancel()
			metadata, err := deps.Browser.ResponseMetadata(ctx, browser.ResponseMetadataRequest{
				URL:            args[0],
				MaxHeaderBytes: maxHeaderBytes,
			})
			if err != nil {
				return fmt.Errorf("browser inspect metadata: %w", err)
			}
			return renderResult(cmd, rootOptions.Output, browserMetadataResult(metadata))
		},
	}
	cmd.Flags().IntVar(&maxHeaderBytes, "max-header-bytes", 0, "maximum header bytes")
	attachCommandSpec(catalog, cmd, newBrowserCommandSpec("browser.inspect.metadata"))
	return cmd
}
