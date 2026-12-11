package browser

import (
	"context"

	"github.com/go-rod/rod"
	"github.com/go-rod/rod/lib/proto"
)

func (worker *rodWorker) Click(ctx context.Context, request InteractionRequest) error {
	page, err := worker.selectedPage(ctx, request.ProfileName, request.SessionName, request.PageID)
	if err != nil {
		return err
	}
	element, err := lookupElement(ctx, page, request.Selector)
	if err != nil {
		return newSelectorNotFoundError(ctx, request.Selector, stateInteractable, err)
	}
	if err := element.Context(ctx).Click(proto.InputMouseButtonLeft, 1); err != nil {
		return newElementNotInteractiveError(ctx, request.Selector, stateInteractable, err)
	}
	return nil
}

func (worker *rodWorker) Input(ctx context.Context, request InputRequest) error {
	page, err := worker.selectedPage(ctx, request.ProfileName, request.SessionName, request.PageID)
	if err != nil {
		return err
	}
	element, err := lookupElement(ctx, page, request.Selector)
	if err != nil {
		return newSelectorNotFoundError(ctx, request.Selector, stateWritable, err)
	}
	if err := element.Context(ctx).Input(request.Text); err != nil {
		return newElementNotInteractiveError(ctx, request.Selector, stateWritable, err)
	}
	return nil
}

func (worker *rodWorker) Wait(ctx context.Context, request WaitRequest) error {
	page, err := worker.selectedPage(ctx, request.ProfileName, request.SessionName, request.PageID)
	if err != nil {
		return err
	}
	if request.State == WaitVisible {
		return waitVisible(ctx, page, request.Selector)
	}
	return waitAttached(ctx, page, request.Selector)
}

// lookupElement bounds one click or input lookup so a missing selector fails
// fast instead of consuming the caller deadline.
func lookupElement(ctx context.Context, page *rod.Page, selector string) (*rod.Element, error) {
	lookupCtx, cancel := lookupContext(ctx)
	defer cancel()
	return page.Context(lookupCtx).Element(selector)
}

// waitVisible blocks until the selector is attached and visible. It runs on the
// caller context, so the wait lasts as long as the caller allows.
func waitVisible(ctx context.Context, page *rod.Page, selector string) error {
	element, err := page.Context(ctx).Element(selector)
	if err != nil {
		return NewSelectorWaitError(ctx, selector, string(WaitVisible), err)
	}
	if err := element.Context(ctx).WaitVisible(); err != nil {
		return NewSelectorWaitError(ctx, selector, string(WaitVisible), err)
	}
	return nil
}

// waitAttached blocks until the selector exists in the DOM. It runs on the
// caller context, so the wait lasts as long as the caller allows.
func waitAttached(ctx context.Context, page *rod.Page, selector string) error {
	if err := page.Context(ctx).WaitElementsMoreThan(selector, 0); err != nil {
		return NewSelectorWaitError(ctx, selector, string(WaitAttached), err)
	}
	return nil
}
