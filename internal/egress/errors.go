package egress

import (
	"errors"
	"fmt"
)

// ErrBlockedDestination reports a destination rejected by policy.
var ErrBlockedDestination = errors.New("egress destination blocked")

// ErrInvalidDestination reports a URL that cannot be parsed or is incomplete.
var ErrInvalidDestination = errors.New("egress destination invalid")

func blocked(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrBlockedDestination, fmt.Sprintf(format, args...))
}
