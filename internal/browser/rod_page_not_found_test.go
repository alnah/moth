package browser

import (
	"errors"
	"strings"
	"testing"
)

// TestSelectedRodPageIndexReportsErrPageNotFound pins the core selection
// contract: a missing page id returns ErrPageNotFound and the error names both
// the requested id and the page the session currently considers active.
func TestSelectedRodPageIndexReportsErrPageNotFound(t *testing.T) {
	session := &rodSession{
		pages: []*rodPersistentPage{
			{id: "page-1"},
			{id: "page-2"},
		},
		active: 1,
	}

	index, err := selectedRodPageIndex(session, "page-gone")
	if index != -1 {
		t.Fatalf("selectedRodPageIndex(missing) index = %d, want -1", index)
	}
	if !errors.Is(err, ErrPageNotFound) {
		t.Fatalf("selectedRodPageIndex(missing) error = %v, want ErrPageNotFound", err)
	}
	for _, want := range []string{"page-gone", "page-2"} {
		if !strings.Contains(err.Error(), want) {
			t.Fatalf("selectedRodPageIndex(missing) error = %q, want %q named", err, want)
		}
	}
}

// TestSelectedRodPageIndexReportsErrPageNotFoundWithoutPages pins the empty
// session contract: selecting the active page without any page is a page not
// found failure, not a generic error.
func TestSelectedRodPageIndexReportsErrPageNotFoundWithoutPages(t *testing.T) {
	index, err := selectedRodPageIndex(&rodSession{active: -1}, "")
	if index != -1 {
		t.Fatalf("selectedRodPageIndex(empty session) index = %d, want -1", index)
	}
	if !errors.Is(err, ErrPageNotFound) {
		t.Fatalf("selectedRodPageIndex(empty session) error = %v, want ErrPageNotFound", err)
	}
}

// TestSelectedRodPageIndexReportsErrPageNotFoundForStaleActiveIndex pins the
// stale active index contract: an out-of-range active index must report
// ErrPageNotFound instead of panicking or returning a generic error.
func TestSelectedRodPageIndexReportsErrPageNotFoundForStaleActiveIndex(t *testing.T) {
	session := &rodSession{
		pages: []*rodPersistentPage{
			{id: "page-1"},
		},
		active: 7,
	}

	if _, err := selectedRodPageIndex(session, ""); !errors.Is(err, ErrPageNotFound) {
		t.Fatalf("selectedRodPageIndex(stale active) error = %v, want ErrPageNotFound", err)
	}
}

// TestSelectedRodPageIndexFindsExplicitPageDespiteStaleActiveIndex pins that an
// explicit live page id wins over a stale active index.
func TestSelectedRodPageIndexFindsExplicitPageDespiteStaleActiveIndex(t *testing.T) {
	session := &rodSession{
		pages: []*rodPersistentPage{
			{id: "page-1"},
			{id: "page-2"},
		},
		active: 7,
	}

	index, err := selectedRodPageIndex(session, "page-1")
	if err != nil || index != 0 {
		t.Fatalf("selectedRodPageIndex(page-1) = %d, %v; want 0, nil", index, err)
	}
}
