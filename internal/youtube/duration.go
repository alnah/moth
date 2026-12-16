package youtube

import (
	"fmt"
	"math"
	"strings"
)

// parseISODuration converts the ISO 8601 duration subset YouTube publishes in
// contentDetails.duration: PnDTnHnMnS, also written PnD, PTnH, PTnM, or PTnS.
// It returns seconds and known=true for a known playback length, including
// PT0S. It returns known=false with no error for an empty value and for P0D,
// the zero duration the API reports for a live broadcast, because the playback
// duration is unknown. Years and months are rejected because they have no fixed
// second count. Weeks are a fixed seven days but outside the documented API
// subset, so they are rejected as well.
func parseISODuration(raw string) (seconds int, known bool, err error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "P0D" {
		return 0, false, nil
	}
	if !strings.HasPrefix(raw, "P") {
		return 0, false, fmt.Errorf("youtube videos: duration %q: missing P designator", raw)
	}

	rest := raw[1:]
	inTime := false
	sawComponent := false
	haveNumber := false
	number := 0
	total := 0

	for index := 0; index < len(rest); index++ {
		char := rest[index]
		if char >= '0' && char <= '9' {
			digit := int(char - '0')
			if number > (math.MaxInt-digit)/10 {
				return 0, false, fmt.Errorf("youtube videos: duration %q: value overflow", raw)
			}
			number = number*10 + digit
			haveNumber = true
			continue
		}
		if char == 'T' {
			if inTime {
				return 0, false, fmt.Errorf("youtube videos: duration %q: misplaced T designator", raw)
			}
			inTime = true
			continue
		}
		if !haveNumber {
			return 0, false, fmt.Errorf("youtube videos: duration %q: missing component value", raw)
		}

		componentSeconds, componentErr := durationComponentSeconds(char, number, inTime)
		if componentErr != nil {
			return 0, false, fmt.Errorf("youtube videos: duration %q: %w", raw, componentErr)
		}
		total += componentSeconds
		sawComponent = true
		haveNumber = false
		number = 0
	}

	if haveNumber || !sawComponent {
		return 0, false, fmt.Errorf("youtube videos: duration %q: trailing value without designator", raw)
	}

	return total, true, nil
}

// durationComponentSeconds converts one ISO 8601 component to seconds. M is
// minutes inside the time part and rejected outside it, where it would mean
// months.
func durationComponentSeconds(designator byte, value int, inTime bool) (int, error) {
	switch designator {
	case 'D':
		if inTime {
			return 0, fmt.Errorf("misplaced D designator")
		}
		return scaleSeconds(value, 86400)
	case 'H':
		if !inTime {
			return 0, fmt.Errorf("misplaced H designator")
		}
		return scaleSeconds(value, 3600)
	case 'M':
		if !inTime {
			return 0, fmt.Errorf("months are not a fixed second count")
		}
		return scaleSeconds(value, 60)
	case 'S':
		if !inTime {
			return 0, fmt.Errorf("misplaced S designator")
		}
		return scaleSeconds(value, 1)
	case 'Y', 'W':
		return 0, fmt.Errorf("years and weeks are not a fixed second count")
	default:
		return 0, fmt.Errorf("unknown designator %q", string(designator))
	}
}

// scaleSeconds multiplies a component value by its second count and rejects an
// overflow instead of wrapping around.
func scaleSeconds(value int, factor int) (int, error) {
	if value > math.MaxInt/factor {
		return 0, fmt.Errorf("value overflow")
	}

	return value * factor, nil
}
