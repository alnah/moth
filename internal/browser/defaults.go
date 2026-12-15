package browser

import (
	_ "embed"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// DefaultBrowserImage is the hardened browser image expected by container mode.
const DefaultBrowserImage = "localhost/skixx/browser:latest"

const defaultSeccompFileName = "seccomp.json"

//go:embed seccomp.json
var defaultSeccompProfile []byte

// DefaultSeccompProfile writes the embedded hardened profile in stateDir and
// returns its stable path. The file is owner-only and overwritten on each call.
func DefaultSeccompProfile(stateDir string) (string, error) {
	stateDir = strings.TrimSpace(stateDir)
	if stateDir == "" {
		return "", fmt.Errorf("%w: seccomp state directory is empty", ErrContainerLaunch)
	}
	if err := os.MkdirAll(stateDir, 0o700); err != nil {
		return "", fmt.Errorf("%w: create seccomp state directory: %w", ErrContainerLaunch, err)
	}
	path := filepath.Join(stateDir, defaultSeccompFileName)
	if err := os.WriteFile(path, defaultSeccompProfile, 0o600); err != nil {
		return "", fmt.Errorf("%w: write seccomp profile: %w", ErrContainerLaunch, err)
	}
	if err := os.Chmod(path, 0o600); err != nil {
		return "", fmt.Errorf("%w: chmod seccomp profile: %w", ErrContainerLaunch, err)
	}
	return path, nil
}
