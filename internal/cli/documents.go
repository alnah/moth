package cli

import (
	"maps"

	"github.com/alnah/skixx/internal/browser"
	"github.com/alnah/skixx/internal/content"
	"github.com/alnah/skixx/internal/podcast"
	"github.com/alnah/skixx/internal/supervisor"
	"github.com/alnah/skixx/internal/transcription"
	"github.com/alnah/skixx/internal/ytdlp"
)

// daemonStatusDocument is the daemon status payload. Browser mirrors the
// readiness nested in Health so agents read one top-level object: running
// liveness and browser readiness stay separate facts.
type daemonStatusDocument struct {
	Type     string                       `json:"type"`
	Status   string                       `json:"status"`
	Browser  *supervisor.BrowserReadiness `json:"browser,omitempty"`
	Health   *supervisor.Health           `json:"health,omitempty"`
	DryRun   bool                         `json:"dry_run,omitempty"`
	Warnings []content.Warning            `json:"warnings"`
}

type browserStatusDocument struct {
	Type     string                `json:"type"`
	Status   browser.BrowserStatus `json:"status"`
	DryRun   bool                  `json:"dry_run,omitempty"`
	Warnings []content.Warning     `json:"warnings"`
}

type browserPageDocument struct {
	Type     string            `json:"type"`
	Page     browser.PageInfo  `json:"page"`
	Warnings []content.Warning `json:"warnings"`
}

type browserPagesDocument struct {
	Type     string             `json:"type"`
	Pages    []browser.PageInfo `json:"pages"`
	Warnings []content.Warning  `json:"warnings"`
}

type browserOperationDocument struct {
	Type     string            `json:"type"`
	OK       bool              `json:"ok"`
	DryRun   bool              `json:"dry_run,omitempty"`
	Warnings []content.Warning `json:"warnings"`
}

type browserMaintenanceReport struct {
	ClosedPages       int `json:"closed_pages"`
	ClosedSessions    int `json:"closed_sessions"`
	ClosedBrowsers    int `json:"closed_browsers"`
	RemovedStates     int `json:"removed_states"`
	RemovedLifecycles int `json:"removed_lifecycles"`
	RemovedProxies    int `json:"removed_proxies"`
	RemovedNetworks   int `json:"removed_networks"`
	KilledProcesses   int `json:"killed_processes"`
	Skipped           int `json:"skipped"`
	Failed            int `json:"failed"`
}

type browserMaintenanceDecision struct {
	Action      string `json:"action"`
	ContainerID string `json:"container_id,omitempty"`
	Network     string `json:"network,omitempty"`
	Reason      string `json:"reason"`
	Scope       string `json:"scope,omitempty"`
	ProfileName string `json:"profile,omitempty"`
	SessionName string `json:"session,omitempty"`
	PageID      string `json:"page_id,omitempty"`
	PID         int    `json:"pid,omitempty"`
	Owned       bool   `json:"owned,omitempty"`
	AgeMS       int64  `json:"age_ms,omitempty"`
}

type browserMaintenanceDocument struct {
	Type      string                       `json:"type"`
	Mode      browser.MaintenanceMode      `json:"mode"`
	DryRun    bool                         `json:"dry_run"`
	Report    browserMaintenanceReport     `json:"report"`
	Decisions []browserMaintenanceDecision `json:"decisions"`
	Warnings  []content.Warning            `json:"warnings"`
}

type browserResponseMetadataDocument struct {
	Type     string                   `json:"type"`
	Response browser.ResponseMetadata `json:"response"`
	Warnings []content.Warning        `json:"warnings"`
}

type browserAccessibilityTreeDocument struct {
	Type     string                    `json:"type"`
	Tree     browser.AccessibilityTree `json:"tree"`
	Warnings []content.Warning         `json:"warnings"`
}

type browserChallengeDocument struct {
	Type      string                        `json:"type"`
	Challenge browser.ManualChallengeResult `json:"challenge"`
	Warnings  []content.Warning             `json:"warnings"`
}

// daemonStatusResult publishes browser readiness next to the daemon status, so
// a running daemon never hides an unavailable browser.
func daemonStatusResult(status string, health *supervisor.Health) daemonStatusDocument {
	document := daemonStatusDocument{
		Type:     "daemon_status",
		Status:   status,
		Health:   health,
		Warnings: []content.Warning{},
	}
	if health != nil {
		document.Browser = health.Browser
	}
	return document
}

// daemonStatusDryRunResult reports a planned daemon stop without changing state.
func daemonStatusDryRunResult(status string, health *supervisor.Health) daemonStatusDocument {
	document := daemonStatusResult(status, health)
	document.DryRun = true
	return document
}

func browserStatusResult(status browser.BrowserStatus) browserStatusDocument {
	return browserStatusDocument{Type: "browser_status", Status: status, Warnings: []content.Warning{}}
}

// browserStatusDryRunResult reports a planned browser stop without changing state.
func browserStatusDryRunResult(scope string, profile string) browserStatusDocument {
	document := browserStatusResult(browser.BrowserStatus{
		Status:  "unchanged",
		Scope:   scope,
		Profile: profile,
	})
	document.DryRun = true
	return document
}

func browserPageResult(page browser.PageInfo) browserPageDocument {
	return browserPageDocument{Type: "browser_page", Page: page, Warnings: []content.Warning{}}
}

func browserPagesResult(pages []browser.PageInfo) browserPagesDocument {
	return browserPagesDocument{Type: "browser_pages", Pages: pages, Warnings: []content.Warning{}}
}

func browserOperationResult() browserOperationDocument {
	return browserOperationDocument{Type: "browser_operation", OK: true, Warnings: []content.Warning{}}
}

// browserOperationDryRunResult reports a planned browser mutation without changing state.
func browserOperationDryRunResult() browserOperationDocument {
	document := browserOperationResult()
	document.DryRun = true
	return document
}

func browserMetadataResult(response browser.ResponseMetadata) browserResponseMetadataDocument {
	return browserResponseMetadataDocument{
		Type:     "browser_response_metadata",
		Response: response,
		Warnings: []content.Warning{},
	}
}

func browserAccessibilityResult(tree browser.AccessibilityTree) browserAccessibilityTreeDocument {
	return browserAccessibilityTreeDocument{
		Type:     "browser_accessibility_tree",
		Tree:     tree,
		Warnings: []content.Warning{},
	}
}

func browserChallengeResult(challenge browser.ManualChallengeResult) browserChallengeDocument {
	return browserChallengeDocument{
		Type:      "browser_challenge",
		Challenge: challenge,
		Warnings:  challenge.Warnings,
	}
}

func contentPack(items ...content.Item) content.Pack {
	for index := range items {
		if items[index].Warnings == nil {
			items[index].Warnings = []content.Warning{}
		}
	}
	return content.Pack{Type: content.TypeContentPack, Items: items, Warnings: []content.Warning{}}
}

// subtitlePack wraps downloaded subtitle files and their artifact manifest in
// one content pack with no warnings.
func subtitlePack(files ytdlp.SubtitleFiles) content.Pack {
	return withArtifactPaths(contentPack(content.Item{
		Kind: content.KindFile,
	}), files.Paths, "")
}

// audioArtifactPack wraps one audio artifact item in a content pack.
func audioArtifactPack(item content.Item) content.Pack {
	item.Kind = content.KindAudio
	return contentPack(item)
}

// audioPack wraps one downloaded audio file and its artifact manifest.
func audioPack(file ytdlp.AudioFile) content.Pack {
	return withArtifactPath(audioArtifactPack(content.Item{}), file.Path, "")
}

// podcastAudioPack wraps one downloaded podcast episode and its artifact manifest.
// Metadata carries the measured download phases as Go duration strings, so a
// slow download can be attributed to resolve, connect, transfer, or commit.
func podcastAudioPack(file podcast.AudioFile, path string) content.Pack {
	pack := audioArtifactPack(content.Item{
		URL: file.URL,
		Metadata: map[string]any{
			"content_type": file.ContentType,
			"timings": map[string]any{
				"resolve":  file.Timings.Resolve.String(),
				"connect":  file.Timings.Connect.String(),
				"transfer": file.Timings.Transfer.String(),
				"commit":   file.Timings.Commit.String(),
			},
		},
	})
	return withArtifactPath(pack, path, file.ContentType)
}

func podcastTranscriptPack(document podcast.TranscriptDocument) content.Pack {
	pack := content.Pack{
		Type:     content.TypeContentPack,
		Items:    []content.Item{},
		Warnings: document.Warnings,
	}
	if pack.Warnings == nil {
		pack.Warnings = []content.Warning{}
	}
	if document.URL == "" {
		return pack
	}

	pack.Items = append(pack.Items, content.Item{
		Kind: content.KindTranscript,
		URL:  document.URL,
		Text: document.Text,
		Metadata: map[string]any{
			"episode_id":      document.EpisodeID,
			"episode_guid":    document.EpisodeGUID,
			"transcript_type": document.Type,
			"language":        document.Language,
		},
		Warnings: []content.Warning{},
	})

	return pack
}

type transcriptionCapabilitiesDocument struct {
	Type     string                            `json:"type"`
	Provider transcription.Provider            `json:"provider"`
	Features transcriptionCapabilitiesFeatures `json:"features"`
}

type transcriptionCapabilitiesFeatures struct {
	Diarization           bool `json:"diarization"`
	SpeakerIdentification bool `json:"speaker_identification"`
}

func transcriptionCapabilitiesResult(
	provider transcription.Provider,
	capabilities transcription.Capabilities,
) transcriptionCapabilitiesDocument {
	return transcriptionCapabilitiesDocument{
		Type:     "transcription_capabilities",
		Provider: provider,
		Features: transcriptionCapabilitiesFeatures{
			Diarization:           capabilities.Diarization,
			SpeakerIdentification: capabilities.SpeakerIdentification,
		},
	}
}

// transcriptionPack builds the audio content pack.
//
// Provider metadata is flattened into item.metadata, next to the reserved
// segments key. Segments are written last so the normalized value always wins
// over any provider key of that name.
func transcriptionPack(result transcription.Result) content.Pack {
	metadata := make(map[string]any, len(result.Metadata)+1)
	maps.Copy(metadata, result.Metadata)
	metadata["segments"] = result.Segments

	return contentPack(content.Item{
		Kind:       content.KindAudio,
		Transcript: result.Text,
		Metadata:   metadata,
	})
}

// browserArtifactPack builds the content pack for one captured browser artifact.
func browserArtifactPack(kind content.Kind, url string, metadata map[string]any) content.Pack {
	return contentPack(content.Item{Kind: kind, URL: url, Metadata: metadata})
}

// browserPruneResult builds the browser_prune document: prune-only decisions
// stamped with mode=prune.
func browserPruneResult(report browser.ReapReport, dryRun bool) browserMaintenanceDocument {
	pruned := report.PruneOnly().WithMode(browser.MaintenanceModePrune)
	return browserMaintenanceResult("browser_prune", pruned, dryRun)
}

// browserReapResult builds the browser_reap document: the full report, process
// decisions included, stamped with mode=reap.
func browserReapResult(report browser.ReapReport, dryRun bool) browserMaintenanceDocument {
	return browserMaintenanceResult("browser_reap", report.WithMode(browser.MaintenanceModeReap), dryRun)
}

// browserMaintenanceResult builds one maintenance document, marked as a plan during a dry run.
func browserMaintenanceResult(
	documentType string,
	report browser.ReapReport,
	dryRun bool,
) browserMaintenanceDocument {
	return browserMaintenanceDocument{
		Type:      documentType,
		Mode:      report.Mode,
		DryRun:    dryRun,
		Report:    browserMaintenanceReportFrom(report),
		Decisions: browserMaintenanceDecisions(report.Decisions),
		Warnings:  []content.Warning{},
	}
}

// browserMaintenanceReportFrom copies the counters of report, leaving Mode and
// decisions to the enclosing document.
func browserMaintenanceReportFrom(report browser.ReapReport) browserMaintenanceReport {
	return browserMaintenanceReport{
		ClosedPages:       report.ClosedPages,
		ClosedSessions:    report.ClosedSessions,
		ClosedBrowsers:    report.ClosedBrowsers,
		RemovedStates:     report.RemovedStates,
		RemovedLifecycles: report.RemovedLifecycles,
		RemovedProxies:    report.RemovedProxies,
		RemovedNetworks:   report.RemovedNetworks,
		KilledProcesses:   report.KilledProcesses,
		Skipped:           report.Skipped,
		Failed:            report.Failed,
	}
}

// browserMaintenanceDecisions converts maintenance decisions to their JSON form.
func browserMaintenanceDecisions(decisions []browser.ReapDecision) []browserMaintenanceDecision {
	result := make([]browserMaintenanceDecision, 0, len(decisions))
	for _, decision := range decisions {
		result = append(result, browserMaintenanceDecision{
			Action:      decision.Action,
			ContainerID: decision.ContainerID,
			Network:     decision.Network,
			Reason:      decision.Reason,
			Scope:       decision.Scope,
			ProfileName: decision.ProfileName,
			SessionName: decision.SessionName,
			PageID:      decision.PageID,
			PID:         decision.PID,
			Owned:       decision.Owned,
			AgeMS:       decision.Age.Milliseconds(),
		})
	}
	return result
}
