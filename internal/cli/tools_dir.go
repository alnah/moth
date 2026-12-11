package cli

import "fmt"

// validateToolsDir requires toolsDir to name an existing directory when set.
// tools check then rejects a bad --tools-dir as invalid arguments before
// probing any external tool. An empty value means no tools directory is
// configured and needs no validation.
func validateToolsDir(toolsDir string) error {
	if toolsDir == "" {
		return nil
	}
	state, err := inspectDirectoryPath(toolsDir)
	switch {
	case err != nil:
		return newInvalidArgumentsError(fmt.Errorf("inspect --tools-dir %q: %w", toolsDir, err))
	case state == directoryMissing:
		return newInvalidArgumentsError(fmt.Errorf("--tools-dir %q does not exist", toolsDir))
	case state == directoryBlocked:
		return newInvalidArgumentsError(fmt.Errorf("--tools-dir %q is not a directory", toolsDir))
	}
	return nil
}
