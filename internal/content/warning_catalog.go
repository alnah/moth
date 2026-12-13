package content

import (
	"cmp"
	"slices"
)

// WarningInfo is one public warning code and the stable description published
// with it. Consumers branch on Code and treat Description as prose.
type WarningInfo struct {
	Code        Warning
	Description string
}

// WarningCatalog returns a fresh slice holding every public warning code with
// its description, sorted by ascending code. It is the single source that
// schema warning_codes and help --json publish, so a declared Warning constant
// without an entry fails the catalog test before a consumer sees an
// undocumented code.
func WarningCatalog() []WarningInfo {
	catalog := []WarningInfo{
		{
			Code:        WarningAutomaticFallback,
			Description: "Automatic captions were used because no published subtitle was written.",
		},
		{
			Code:        WarningCaptchaPossible,
			Description: "The page may be gated by a CAPTCHA challenge.",
		},
		{
			Code:        WarningEmptyPage,
			Description: "The page returned no visible text.",
		},
		{
			Code:        WarningEmptyResult,
			Description: "The command returned no items and no other warning.",
		},
		{
			Code:        WarningFetchFailed,
			Description: "At least one URL in a batch failed to fetch.",
		},
		{
			Code:        WarningFileTooLarge,
			Description: "A downloaded or extracted file exceeded the configured size limit.",
		},
		{
			Code:        WarningLanguageUnavailable,
			Description: "At least one requested language has no matching subtitle, or the run produced no subtitle.",
		},
		{
			Code:        WarningLoginRequired,
			Description: "The site requires authentication before it returns the requested content.",
		},
		{
			Code:        WarningLoginWall,
			Description: "The page body carries a password field, so content may be gated behind a login.",
		},
		{
			Code:        WarningLowRelevance,
			Description: "No returned item carries every query term.",
		},
		{
			Code:        WarningMissingArtifact,
			Description: "An artifact manifest was published without a file entry.",
		},
		{
			Code:        WarningMissingRequiredTools,
			Description: "One or more required external tools are missing; the command still exits 0.",
		},
		{
			Code:        WarningNoResults,
			Description: "The result list is empty.",
		},
		{
			Code:        WarningNoText,
			Description: "No text could be extracted from the source.",
		},
		{
			Code:        WarningNoTranscriptFound,
			Description: "No transcript matches the requested source.",
		},
		{
			Code:        WarningOCRFailed,
			Description: "The OCR pass failed to extract text.",
		},
		{
			Code:        WarningOCRUsed,
			Description: "Text was recovered by an OCR pass.",
		},
		{
			Code:        WarningPartialContent,
			Description: "Only part of the requested content was retrieved.",
		},
		{
			Code:        WarningProviderRateLimited,
			Description: "The provider refused or throttled the request.",
		},
		{
			Code:        WarningTextUnsupported,
			Description: "Text extraction targets a file type it does not support.",
		},
		{
			Code:        WarningTimeout,
			Description: "An operation exceeded its deadline.",
		},
		{
			Code:        WarningToolMissing,
			Description: "An external tool is missing; the affected check or command stays usable.",
		},
		{
			Code:        WarningTruncated,
			Description: "Text or content reached the configured size budget and was cut.",
		},
	}
	slices.SortFunc(catalog, func(left, right WarningInfo) int {
		return cmp.Compare(left.Code, right.Code)
	})
	return catalog
}
