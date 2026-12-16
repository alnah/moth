package browser

import (
	"os"

	"github.com/alnah/skixx/internal/browser/atomicfile"
)

// writeFileAtomic replaces path with data using a temporary file in the same directory.
//
//nolint:unparam // The permission argument keeps the helper explicit at call sites.
func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	return atomicfile.WriteFile(path, data, perm)
}
