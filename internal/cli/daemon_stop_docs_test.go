package cli

import (
	"strings"
	"testing"
)

// TestReadmeDocumentsDaemonStopContract specifies that the README explains how
// daemon stop behaves with an active browser: it waits, it is retry-safe, it
// reports stopped, and daemon_unavailable only covers real failures.
func TestReadmeDocumentsDaemonStopContract(t *testing.T) {
	readme := strings.ReplaceAll(readReadmeLowercase(t), "\r\n", "\n")
	starts := indexesOf(readme, "daemon stop")
	if len(starts) == 0 {
		t.Fatal("README does not mention daemon stop")
	}

	for _, start := range starts {
		end := min(start+1600, len(readme))
		section := readme[start:end]
		if !strings.Contains(section, "browser") ||
			!strings.Contains(section, "stopped") ||
			!strings.Contains(section, "daemon_unavailable") {
			continue
		}
		if containsAny(section, "retry", "idempotent", "second stop") {
			return
		}
	}

	t.Fatalf(
		"README daemon stop text does not document waiting for the active browser, " +
			"retry returning stopped, and daemon_unavailable reserved for real failures",
	)
}

func indexesOf(text string, fragment string) []int {
	var indexes []int
	for offset := 0; offset < len(text); {
		index := strings.Index(text[offset:], fragment)
		if index < 0 {
			return indexes
		}
		indexes = append(indexes, offset+index)
		offset += index + len(fragment)
	}
	return indexes
}
