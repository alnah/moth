package webfetch

import "time"

// RenderTimings records the measured phases of one browser-rendered fetch.
// Navigation covers the document request through response headers, Wait covers
// the page load, and Body covers reading the rendered HTML, so Total is
// wall-clock for the render and is at least their sum. Spawn covers the call
// time outside the render, such as a cold daemon start and transport, and is
// never negative: a call that takes no longer than Total reports no Spawn.
type RenderTimings struct {
	Spawn      time.Duration `json:"spawn"`
	Navigation time.Duration `json:"navigation"`
	Wait       time.Duration `json:"wait"`
	Body       time.Duration `json:"body"`
	Total      time.Duration `json:"total"`
}

// attributed returns timings whose Spawn is the part of elapsed that Total does
// not cover. elapsed is the whole browser call, so a Total that already covers
// the call adds no Spawn.
func (timings RenderTimings) attributed(elapsed time.Duration) RenderTimings {
	if spawn := elapsed - timings.Total; spawn > 0 {
		timings.Spawn = spawn
	}

	return timings
}

// metadata publishes the phases as Go duration strings, matching the other
// command timing contracts. Every phase is always present, and a zero duration
// renders as "0s".
func (timings RenderTimings) metadata() map[string]any {
	return map[string]any{
		"spawn":      timings.Spawn.String(),
		"navigation": timings.Navigation.String(),
		"wait":       timings.Wait.String(),
		"body":       timings.Body.String(),
		"total":      timings.Total.String(),
	}
}
