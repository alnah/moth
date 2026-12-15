package browser

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

const profileRootName = "profiles"

// ProfileHash returns the stable directory hash for one profile.
func ProfileHash(profile string) string {
	sum := sha256.Sum256([]byte(normalizedBrowserProfile(profile)))
	return hex.EncodeToString(sum[:16])
}

// ProfileStateDirs returns isolated state roots for one profile.
func ProfileStateDirs(base StateDirs, profile string) StateDirs {
	hash := ProfileHash(profile)
	return StateDirs{
		Local:  filepath.Join(base.Local, profileRootName, hash),
		Global: filepath.Join(base.Global, profileRootName, hash),
	}
}

// MigrateLegacyProfile copies legacy scope state into the default profile.
//
// It is idempotent and never deletes the legacy files. Host chrome-data is left
// in place because a container profile cannot safely reuse host process state.
func MigrateLegacyProfile(base StateDirs) error {
	var errs []error
	for _, root := range []string{base.Local, base.Global} {
		if strings.TrimSpace(root) == "" {
			continue
		}
		target := filepath.Join(root, profileRootName, ProfileHash("default"))
		if stateFileExists(target) {
			continue
		}
		legacyState := filepath.Join(root, persistentStateFileName)
		if _, err := os.Stat(legacyState); err != nil {
			if os.IsNotExist(err) {
				continue
			}
			errs = append(errs, fmt.Errorf("inspect legacy browser state %q: %w", legacyState, err))
			continue
		}
		if err := os.MkdirAll(target, 0o700); err != nil {
			errs = append(errs, fmt.Errorf("create default profile dir %q: %w", target, err))
			continue
		}
		for _, name := range []string{persistentStateFileName, persistentLifecycleFileName} {
			source := filepath.Join(root, name)
			data, err := os.ReadFile(source) //nolint:gosec // Legacy path is under a configured Skixx state root.
			if err != nil {
				if os.IsNotExist(err) {
					continue
				}
				errs = append(errs, fmt.Errorf("read legacy %s: %w", source, err))
				continue
			}
			if err := writeFileAtomic(filepath.Join(target, name), data, 0o600); err != nil {
				errs = append(errs, fmt.Errorf("migrate %s: %w", source, err))
			}
		}
	}
	return errors.Join(errs...)
}
