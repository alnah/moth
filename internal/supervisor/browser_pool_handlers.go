package supervisor

import (
	"context"
	"encoding/json"
	"errors"
	"strings"

	"github.com/alnah/moth/internal/browser"
)

func (server *Server) handleBrowserScreenshot(
	ctx context.Context,
	metadata requestMetadata,
	raw json.RawMessage,
) (json.RawMessage, error) {
	var params BrowserScreenshotParams
	if err := decodeParams(raw, &params); err != nil {
		return nil, err
	}
	path, err := resolveClientPath(metadata.CWD, params.Path)
	if err != nil {
		return nil, err
	}
	request := browser.ScreenshotRequest{
		URL:       params.URL,
		Path:      path,
		FullPage:  params.FullPage,
		Scale:     params.Scale,
		MaxBytes:  params.MaxBytes,
		Headers:   params.Headers,
		UserAgent: params.UserAgent,
		CaptureRequest: browser.CaptureRequest{
			ProfileName: params.ProfileName,
			SessionName: params.SessionName,
			PageID:      params.PageID,
		},
	}
	if strings.TrimSpace(params.URL) == "" {
		err := server.useBrowserProfile(metadata, params.ProfileName, true, func(service *browser.PersistentService) error {
			return service.Screenshot(ctx, request)
		})
		if err != nil {
			return nil, err
		}
		return marshalResult(struct{}{})
	}
	if server.pool == nil {
		return nil, errors.New("browser pool unavailable")
	}
	if err := server.pool.Screenshot(ctx, request); err != nil {
		return nil, err
	}
	return marshalResult(struct{}{})
}

func (server *Server) handleBrowserPDF(
	ctx context.Context,
	metadata requestMetadata,
	raw json.RawMessage,
) (json.RawMessage, error) {
	var params BrowserPDFParams
	if err := decodeParams(raw, &params); err != nil {
		return nil, err
	}
	path, err := resolveClientPath(metadata.CWD, params.Path)
	if err != nil {
		return nil, err
	}
	request := browser.PDFRequest{
		URL:      params.URL,
		Path:     path,
		MaxBytes: params.MaxBytes,
		CaptureRequest: browser.CaptureRequest{
			ProfileName: params.ProfileName,
			SessionName: params.SessionName,
			PageID:      params.PageID,
		},
	}
	if strings.TrimSpace(params.URL) == "" {
		err := server.useBrowserProfile(metadata, params.ProfileName, true, func(service *browser.PersistentService) error {
			return service.PDF(ctx, request)
		})
		if err != nil {
			return nil, err
		}
		return marshalResult(struct{}{})
	}
	if server.pool == nil {
		return nil, errors.New("browser pool unavailable")
	}
	if err := server.pool.PDF(ctx, request); err != nil {
		return nil, err
	}
	return marshalResult(struct{}{})
}

func (server *Server) handleBrowserMetadata(
	ctx context.Context,
	metadata requestMetadata,
	raw json.RawMessage,
) (json.RawMessage, error) {
	var params BrowserMetadataParams
	if err := decodeParams(raw, &params); err != nil {
		return nil, err
	}
	request := browser.ResponseMetadataRequest{
		URL:            params.URL,
		MaxHeaderBytes: params.MaxHeaderBytes,
		CaptureRequest: browser.CaptureRequest{
			ProfileName: params.ProfileName,
			SessionName: params.SessionName,
			PageID:      params.PageID,
		},
	}
	if strings.TrimSpace(params.URL) == "" {
		var result browser.ResponseMetadata
		err := server.useBrowserProfile(metadata, params.ProfileName, true, func(service *browser.PersistentService) error {
			var runErr error
			result, runErr = service.ResponseMetadata(ctx, request)
			return runErr
		})
		if err != nil {
			return nil, err
		}
		return marshalResult(newBrowserMetadataResult(result))
	}
	if server.pool == nil {
		return nil, errors.New("browser pool unavailable")
	}
	result, err := server.pool.ResponseMetadata(ctx, request)
	if err != nil {
		return nil, err
	}
	return marshalResult(newBrowserMetadataResult(result))
}
