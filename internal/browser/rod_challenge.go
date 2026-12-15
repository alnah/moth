package browser

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/alnah/skixx/internal/content"
)

// DetectManualChallenge inspects the selected page for a manual challenge. It
// sets ManualRequired and Kind "captcha" when the visible text names a CAPTCHA
// or a human check, adding captcha_possible when the shared detector missed it.
// The result always carries the page warnings.
func (worker *rodWorker) DetectManualChallenge(
	ctx context.Context,
	request ManualChallengeRequest,
) (ManualChallengeResult, error) {
	page, err := worker.selectedPage(ctx, request.ProfileName, request.SessionName, request.PageID)
	if err != nil {
		return ManualChallengeResult{}, err
	}
	htmlText, err := page.Context(ctx).HTML()
	if err != nil {
		return ManualChallengeResult{}, fmt.Errorf("read challenge page: %w", err)
	}
	item, err := extractPageItem(LoadedPage{URL: page.String(), HTML: htmlText})
	if err != nil {
		return ManualChallengeResult{}, err
	}
	lowerText := strings.ToLower(item.Text)
	if strings.Contains(lowerText, "captcha") || strings.Contains(lowerText, "verify you are human") {
		warnings := item.Warnings
		if !slices.Contains(warnings, content.WarningCaptchaPossible) {
			warnings = append(warnings, content.WarningCaptchaPossible)
		}
		return ManualChallengeResult{
			ManualRequired: true,
			Kind:           "captcha",
			Warnings:       warnings,
		}, nil
	}
	return ManualChallengeResult{Warnings: item.Warnings}, nil
}
