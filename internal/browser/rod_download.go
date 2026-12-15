package browser

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"time"

	"github.com/go-rod/rod/lib/proto"
)

// CaptureDownload clicks the requested selector and returns the downloaded
// bytes. The download wait is registered before the click so no early event is
// missed. A host download directory is cleared and polled; otherwise a private
// temporary directory receives the browser download. A caller deadline that
// elapses without a file yields ErrDownloadTimeout naming selector and window.
func (worker *rodWorker) CaptureDownload(ctx context.Context, request DownloadRequest) (CapturedDownload, error) {
	page, err := worker.selectedPage(ctx, request.ProfileName, request.SessionName, request.PageID)
	if err != nil {
		return CapturedDownload{}, err
	}
	limit := downloadWaitLimit(ctx)
	downloadDir := worker.downloadHostDir
	if downloadDir == "" {
		tmpErr := error(nil)
		downloadDir, tmpErr = os.MkdirTemp("", "skixx-browser-download-*")
		if tmpErr != nil {
			return CapturedDownload{}, fmt.Errorf("create download directory: %w", tmpErr)
		}
		defer func() { _ = os.RemoveAll(downloadDir) }()
	} else {
		if mkdirErr := os.MkdirAll(downloadDir, 0o700); mkdirErr != nil {
			return CapturedDownload{}, fmt.Errorf("create download directory: %w", mkdirErr)
		}
		if clearErr := removeDownloadFiles(downloadDir); clearErr != nil {
			return CapturedDownload{}, clearErr
		}
	}
	element, err := lookupElement(ctx, page, request.Selector)
	if err != nil {
		return CapturedDownload{}, newSelectorNotFoundError(ctx, request.Selector, stateInteractable, err)
	}
	browserWait := worker.downloadHostDir == ""
	var waitDownload func() *proto.PageDownloadWillBegin
	if browserWait {
		waitDownload = worker.browser.Context(ctx).WaitDownload(downloadDir)
	}
	if clickErr := element.Context(ctx).Click(proto.InputMouseButtonLeft, 1); clickErr != nil {
		return CapturedDownload{}, newElementNotInteractiveError(ctx, request.Selector, stateInteractable, clickErr)
	}
	if !browserWait {
		return waitForDownloadFile(ctx, downloadDir, request.Selector, limit)
	}
	info := waitDownload()
	if info == nil {
		if ctxErr := ctx.Err(); ctxErr != nil {
			return CapturedDownload{}, newDownloadTimeoutError(ctx, request.Selector, limit, ctxErr)
		}
		return CapturedDownload{}, errors.New("download did not start")
	}
	return readDownloadFile(filepath.Join(downloadDir, info.GUID))
}

func readDownloadFile(path string) (CapturedDownload, error) {
	data, err := os.ReadFile(path) //nolint:gosec // Browser download path is under a private download directory.
	if err != nil {
		return CapturedDownload{}, fmt.Errorf("read download: %w", err)
	}
	return CapturedDownload{Bytes: data, ContentType: http.DetectContentType(data)}, nil
}

func removeDownloadFiles(dir string) error {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return fmt.Errorf("list download directory: %w", err)
	}
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		if removeErr := os.Remove(filepath.Join(dir, entry.Name())); removeErr != nil {
			return fmt.Errorf("clear download directory: %w", removeErr)
		}
	}
	return nil
}

func waitForDownloadFile(
	ctx context.Context,
	dir string,
	selector string,
	limit time.Duration,
) (CapturedDownload, error) {
	for {
		entries, err := os.ReadDir(dir)
		if err != nil {
			return CapturedDownload{}, fmt.Errorf("list download directory: %w", err)
		}
		for _, entry := range entries {
			if entry.IsDir() {
				continue
			}
			return readDownloadFile(filepath.Join(dir, entry.Name()))
		}
		select {
		case <-ctx.Done():
			return CapturedDownload{}, newDownloadTimeoutError(ctx, selector, limit, ctx.Err())
		case <-time.After(50 * time.Millisecond):
		}
	}
}
