package content

// Warning is a machine-readable Skixx technical fact code.
type Warning string

// Public warning codes emitted by Skixx. Every constant must appear in
// WarningCatalog, which schema and help --json publish; the catalog test
// fails otherwise.
const (
	WarningTimeout              Warning = "timeout"
	WarningLoginRequired        Warning = "login_required"
	WarningCaptchaPossible      Warning = "captcha_possible"
	WarningNoTranscriptFound    Warning = "no_transcript_found"
	WarningNoResults            Warning = "no_results"
	WarningLowRelevance         Warning = "low_relevance"
	WarningNoText               Warning = "no_text"
	WarningEmptyPage            Warning = "empty_page"
	WarningLoginWall            Warning = "login_wall"
	WarningTextUnsupported      Warning = "text_unsupported"
	WarningFileTooLarge         Warning = "file_too_large"
	WarningPartialContent       Warning = "partial_content"
	WarningToolMissing          Warning = "tool_missing"
	WarningProviderRateLimited  Warning = "provider_rate_limited"
	WarningOCRUsed              Warning = "ocr_used"
	WarningOCRFailed            Warning = "ocr_failed"
	WarningLanguageUnavailable  Warning = "language_unavailable"
	WarningAutomaticFallback    Warning = "automatic_fallback"
	WarningTruncated            Warning = "truncated"
	WarningFetchFailed          Warning = "fetch_failed"
	WarningEmptyResult          Warning = "empty_result"
	WarningMissingArtifact      Warning = "missing_artifact"
	WarningMissingRequiredTools Warning = "missing_required_tools"
)
