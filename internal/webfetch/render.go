package webfetch

import "time"

// RenderTimings records the measured phases of one browser-rendered fetch.
// Navigation covers the document request through response headers, Wait covers
// the page load, and Body covers reading the rendered HTML. Phases are
// wall-clock and sequential, so Total is at least their sum.
type RenderTimings struct {
	Navigation time.Duration `json:"navigation"`
	Wait       time.Duration `json:"wait"`
	Body       time.Duration `json:"body"`
	Total      time.Duration `json:"total"`
}

// metadata publishes the phases as Go duration strings, matching the other
// command timing contracts.
func (timings RenderTimings) metadata() map[string]any {
	return map[string]any{
		"navigation": timings.Navigation.String(),
		"wait":       timings.Wait.String(),
		"body":       timings.Body.String(),
		"total":      timings.Total.String(),
	}
}
