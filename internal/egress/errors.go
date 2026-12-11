package egress

import (
	"errors"
	"fmt"
)

// ErrBlockedDestination reports a destination rejected by policy.
//
// It also covers a rendered fetch that lands on the egress proxy refusal page
// instead of the target.
var ErrBlockedDestination = errors.New("egress destination blocked")

// ErrInvalidDestination reports a URL that cannot be parsed or is incomplete.
var ErrInvalidDestination = errors.New("egress destination invalid")

func blocked(format string, args ...any) error {
	return fmt.Errorf("%w: %s", ErrBlockedDestination, fmt.Sprintf(format, args...))
}
