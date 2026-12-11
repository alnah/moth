package browser

import (
	"context"
	"errors"
	"fmt"

	"github.com/go-rod/rod/lib/proto"
)

// CaptureCurrentScreenshot captures the selected persistent page without
// navigating it again, so the capture keeps the live page state.
func (connection *rodBrowserConnection) CaptureCurrentScreenshot(
	ctx context.Context,
	selection PageSelection,
	request ScreenshotRequest,
) ([]byte, error) {
	return connection.worker.CaptureCurrentScreenshot(ctx, selection, request)
}

// CaptureCurrentPDF captures the selected persistent page as PDF without
// navigating it again.
func (connection *rodBrowserConnection) CaptureCurrentPDF(
	ctx context.Context,
	selection PageSelection,
	request PDFRequest,
) ([]byte, error) {
	return connection.worker.CaptureCurrentPDF(ctx, selection, request)
}

// CurrentResponseMetadata probes the selected persistent page URL.
func (connection *rodBrowserConnection) CurrentResponseMetadata(
	ctx context.Context,
	selection PageSelection,
	request ResponseMetadataRequest,
) (ResponseMetadata, error) {
	return connection.worker.CurrentResponseMetadata(ctx, selection, request)
}

func (worker *rodWorker) CaptureCurrentScreenshot(
	ctx context.Context,
	selection PageSelection,
	request ScreenshotRequest,
) ([]byte, error) {
	page, err := worker.selectedPage(ctx, selection.ProfileName, selection.SessionName, selection.PageID)
	if err != nil {
		return nil, err
	}
	image, err := capturePageScreenshot(page, request)
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		return nil, fmt.Errorf("capture screenshot: %w", err)
	}
	if err := rejectOversizedCapture(image, "screenshot", request.MaxBytes); err != nil {
		return nil, err
	}
	return image, nil
}

func (worker *rodWorker) CaptureCurrentPDF(
	ctx context.Context,
	selection PageSelection,
	request PDFRequest,
) ([]byte, error) {
	page, err := worker.selectedPage(ctx, selection.ProfileName, selection.SessionName, selection.PageID)
	if err != nil {
		return nil, err
	}
	reader, err := page.PDF(&proto.PagePrintToPDF{PrintBackground: true})
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return nil, ctxErr
		}
		return nil, fmt.Errorf("capture pdf: %w", err)
	}
	defer func() { _ = reader.Close() }()
	pdf, err := readBrowserCapture(reader, "pdf", request.MaxBytes)
	if err != nil {
		return nil, fmt.Errorf("read pdf: %w", err)
	}
	return pdf, nil
}

func (worker *rodWorker) CurrentResponseMetadata(
	ctx context.Context,
	selection PageSelection,
	request ResponseMetadataRequest,
) (ResponseMetadata, error) {
	page, err := worker.selectedPage(ctx, selection.ProfileName, selection.SessionName, selection.PageID)
	if err != nil {
		return ResponseMetadata{}, err
	}
	info, err := page.Info()
	if err != nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return ResponseMetadata{}, ctxErr
		}
		return ResponseMetadata{}, fmt.Errorf("read current page info: %w", err)
	}
	if info.URL == "" {
		return ResponseMetadata{}, errors.New("current page has no URL")
	}
	request.URL = info.URL
	return worker.ResponseMetadata(ctx, request)
}
