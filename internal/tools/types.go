package tools

import (
	"encoding/json"

	"github.com/alnah/moth/internal/content"
)

// ToolName identifies an external executable managed by Moth.
type ToolName string

// External tool names checked by doctor.
const (
	ToolYTDLP       ToolName = "yt-dlp"
	ToolFFmpeg      ToolName = "ffmpeg"
	ToolFFprobe     ToolName = "ffprobe"
	ToolPDFToText   ToolName = "pdftotext"
	ToolOCRMyPDF    ToolName = "ocrmypdf"
	ToolTesseract   ToolName = "tesseract"
	ToolChromium    ToolName = "chromium"
	ToolTrafilatura ToolName = "trafilatura"
)

// AllToolNames lists every external tool the doctor can check, in probe order.
// It derives from the doctor tool specs so --tool accepts exactly what the
// doctor probes.
func AllToolNames() []ToolName {
	specs := requiredToolSpecs()
	names := make([]ToolName, 0, len(specs)+2)
	for _, spec := range specs {
		names = append(names, spec.name)
	}
	return append(names, ToolTrafilatura, ToolChromium)
}

// ParseToolName returns the canonical tool name for name and reports whether
// name is a known external tool. Matching is exact: no trimming, no case
// folding.
func ParseToolName(name string) (ToolName, bool) {
	for _, tool := range AllToolNames() {
		if tool == ToolName(name) {
			return tool, true
		}
	}
	return "", false
}

// ToolSource describes where a tool path was found.
type ToolSource string

// Tool resolution sources, ordered by precedence where applicable.
const (
	SourceExplicitPath      ToolSource = "explicit_path"
	SourceEnvPath           ToolSource = "env_path"
	SourceToolsDir          ToolSource = "tools_dir"
	SourcePATH              ToolSource = "path"
	SourceRodManagedCache   ToolSource = "rod_managed_cache"
	SourceCommonInstallPath ToolSource = "common_install_path"
	SourceMothVenv          ToolSource = "moth_venv"
)

// ToolState is the doctor status for one external dependency.
type ToolState string

// Doctor status values.
const (
	StatusOK      ToolState = "ok"
	StatusMissing ToolState = "missing"
	StatusWarning ToolState = "warning"
)

// Platform identifies the target operating system for install hints.
type Platform struct {
	OS string
}

// ResolvedTool is an executable path with its resolution source.
type ResolvedTool struct {
	Name   ToolName   `json:"tool"`
	Path   string     `json:"path"`
	Source ToolSource `json:"source"`
}

// ToolStatus is one JSON doctor status entry.
type ToolStatus struct {
	Name             ToolName          `json:"tool"`
	Status           ToolState         `json:"status"`
	Path             string            `json:"path"`
	Source           ToolSource        `json:"source"`
	Version          string            `json:"version"`
	Warnings         []content.Warning `json:"warnings"`
	InstallHints     []string          `json:"install_hints"`
	MissingLanguages []string          `json:"missing_languages"`
}

// DoctorReport is the stable JSON document emitted by tools check. The status
// fields are derived from Tools, so every construction path publishes them.
type DoctorReport struct {
	Type     string            `json:"type"`
	Tools    []ToolStatus      `json:"tools"`
	Warnings []content.Warning `json:"warnings"`
}

// MarshalJSON adds the derived ok and missing_required fields to the report,
// so a consumer reads the result from one document.
func (report DoctorReport) MarshalJSON() ([]byte, error) {
	document := struct {
		Type            string            `json:"type"`
		OK              bool              `json:"ok"`
		MissingRequired []ToolName        `json:"missing_required"`
		Tools           []ToolStatus      `json:"tools"`
		Warnings        []content.Warning `json:"warnings"`
	}{
		Type:            report.Type,
		OK:              report.OK(),
		MissingRequired: report.MissingRequired(),
		Tools:           report.Tools,
		Warnings:        report.Warnings,
	}
	return json.Marshal(document)
}
