package webfetch

import "time"

// RenderTimings records the measured phases of one browser-rendered fetch.
// Spawn covers the delay before the render, such as a cold daemon start and
// transport. Navigation covers the document request through response headers,
// Wait covers the page load, and Body covers reading the rendered HTML. Total
// covers the render only, so a cold fetch takes at least Spawn plus Total.
type RenderTimings struct {
	Spawn      time.Duration `json:"spawn"`
	Navigation time.Duration `json:"navigation"`
	Wait       time.Duration `json:"wait"`
	Body       time.Duration `json:"body"`
	Total      time.Duration `json:"total"`
}

// attributed reports the delay spent outside the render as Spawn. The elapsed
// time is the whole browser call, so a response that reports more render time
// than the call took keeps Spawn at zero.
func (timings RenderTimings) attributed(elapsed time.Duration) RenderTimings {
	if spawn := elapsed - timings.Total; spawn > 0 {
		timings.Spawn = spawn
	}

	return timings
}

// metadata publishes the phases as Go duration strings, matching the other
// command timing contracts.
func (timings RenderTimings) metadata() map[string]any {
	return map[string]any{
		"spawn":      timings.Spawn.String(),
		"navigation": timings.Navigation.String(),
		"wait":       timings.Wait.String(),
		"body":       timings.Body.String(),
		"total":      timings.Total.String(),
	}
}
