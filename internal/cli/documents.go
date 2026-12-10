package cli

import (
	"github.com/alnah/moth/internal/browser"
	"github.com/alnah/moth/internal/content"
	"github.com/alnah/moth/internal/podcast"
	"github.com/alnah/moth/internal/supervisor"
	"github.com/alnah/moth/internal/transcription"
	"github.com/alnah/moth/internal/ytdlp"
)

type daemonStatusDocument struct {
	Type     string             `json:"type"`
	Status   string             `json:"status"`
	Health   *supervisor.Health `json:"health,omitempty"`
	Warnings []content.Warning  `json:"warnings"`
}

type browserStatusDocument struct {
	Type     string                `json:"type"`
	Status   browser.BrowserStatus `json:"status"`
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

func daemonStatusResult(status string, health *supervisor.Health) daemonStatusDocument {
	return daemonStatusDocument{
		Type:     "daemon_status",
		Status:   status,
		Health:   health,
		Warnings: []content.Warning{},
	}
}

func browserStatusResult(status browser.BrowserStatus) browserStatusDocument {
	return browserStatusDocument{Type: "browser_status", Status: status, Warnings: []content.Warning{}}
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

func subtitlePack(files ytdlp.SubtitleFiles) content.Pack {
	return contentPack(content.Item{
		Kind: content.KindFile,
		Metadata: map[string]any{
			"paths": files.Paths,
		},
	})
}

func audioPack(file ytdlp.AudioFile) content.Pack {
	return contentPack(content.Item{
		Kind: content.KindAudio,
		Metadata: map[string]any{
			"path": file.Path,
		},
	})
}

func podcastAudioPack(file podcast.AudioFile) content.Pack {
	return contentPack(content.Item{
		Kind: content.KindAudio,
		URL:  file.URL,
		Metadata: map[string]any{
			"content_type": file.ContentType,
			"bytes":        len(file.Bytes),
		},
	})
}

func podcastTranscriptPack(document podcast.TranscriptDocument) content.Pack {
	warnings := document.Warnings
	if warnings == nil {
		warnings = []content.Warning{}
	}
	pack := content.Pack{
		Type:     content.TypeContentPack,
		Items:    []content.Item{},
		Warnings: warnings,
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

func transcriptionPack(result transcription.Result) content.Pack {
	return contentPack(content.Item{
		Kind:       content.KindAudio,
		Transcript: result.Text,
		Metadata: map[string]any{
			"segments": result.Segments,
			"metadata": result.Metadata,
		},
	})
}

func screenshotPack(request browser.ScreenshotRequest) content.Pack {
	return contentPack(content.Item{
		Kind: content.KindImage,
		URL:  request.URL,
		Metadata: map[string]any{
			"path": request.Path,
		},
	})
}

func browserPDFPack(request browser.PDFRequest) content.Pack {
	return contentPack(content.Item{
		Kind: content.KindPDF,
		URL:  request.URL,
		Metadata: map[string]any{
			"path": request.Path,
		},
	})
}

func downloadPack(result browser.CapturedDownload) content.Pack {
	return contentPack(content.Item{
		Kind: content.KindFile,
		Metadata: map[string]any{
			"path":         result.Path,
			"bytes":        result.Bytes,
			"content_type": result.ContentType,
		},
	})
}

func browserPruneResult(report browser.ReapReport, dryRun bool) browserMaintenanceDocument {
	return browserMaintenanceDocument{
		Type:      "browser_prune",
		DryRun:    dryRun,
		Report:    browserMaintenanceReportFrom(report),
		Decisions: browserMaintenanceDecisions(report.Decisions),
		Warnings:  []content.Warning{},
	}
}

func browserReapResult(report browser.ReapReport, dryRun bool) browserMaintenanceDocument {
	return browserMaintenanceDocument{
		Type:      "browser_reap",
		DryRun:    dryRun,
		Report:    browserMaintenanceReportFrom(report),
		Decisions: browserMaintenanceDecisions(report.Decisions),
		Warnings:  []content.Warning{},
	}
}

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
