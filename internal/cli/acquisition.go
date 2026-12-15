package cli

import (
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/spf13/cobra"

	"github.com/alnah/skixx/internal/limits"
	"github.com/alnah/skixx/internal/pdf2txt"
)

func addPDFCommands(root *cobra.Command, rootOptions *rootFlags, deps *Dependencies, catalog *Catalog) {
	pdfCmd := newCommandGroup("pdf", "Extract PDF content")
	var options struct {
		OCRAllowed   bool
		OCRLanguage  string
		MaxTextBytes int64
		Pages        string
	}
	cmd := &cobra.Command{
		Use:   "extract-text <file>",
		Short: "Extract text from a local PDF",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 {
				return newInvalidArgumentsError(errors.New("pdf extract-text accepts exactly one local PDF file"))
			}
			if isHTTPURL(args[0]) {
				return newInvalidArgumentsError(errors.New(
					"pdf extract-text URL input is not supported: download the PDF first and pass its local path",
				))
			}
			pageRange, err := parsePDFPageRange(options.Pages)
			if err != nil {
				return newInvalidArgumentsError(err)
			}
			ctx, cancel := commandContext(cmd, rootOptions)
			defer cancel()

			return withLocalInput(cmd, args[0], rootOptions.Runtime.Limits.MaxBytes, func(inputPDF string) error {
				outputFile, err := prepareArtifactFile(rootOptions.Output.OutputFile)
				if err != nil {
					return err
				}
				maxTextBytes := int64(rootOptions.Runtime.Limits.MaxTextBytes)
				noTextLimit := false
				if cmd.Flags().Changed("max-text-bytes") {
					if options.MaxTextBytes < 0 {
						return newInvalidArgumentsError(errors.New("--max-text-bytes must be zero or greater"))
					}
					maxTextBytes = options.MaxTextBytes
					noTextLimit = maxTextBytes == 0
				} else if maxTextBytes <= 0 {
					maxTextBytes = limits.DefaultMaxTextBytes
				}
				item, err := deps.PDF2Text.Extract(ctx, inputPDF, pdf2txt.Options{
					OCRAllowed:   options.OCRAllowed,
					OCRLanguage:  options.OCRLanguage,
					MaxTextBytes: maxTextBytes,
					NoTextLimit:  noTextLimit,
					FirstPage:    pageRange.First,
					LastPage:     pageRange.Last,
				})
				if err != nil {
					if errors.Is(err, pdf2txt.ErrPageRangeBeyondTotal) {
						return newInvalidArgumentsError(err)
					}
					return fmt.Errorf("pdf extract-text: %w", err)
				}
				if outputFile != "" {
					if err := writeOutputFile(outputFile, []byte(item.Text)); err != nil {
						return fmt.Errorf("write pdf text: %w", err)
					}
					item.Text = ""
					pack := withArtifacts(contentPack(item), describeArtifacts([]string{outputFile}, "text/plain"))
					return renderResult(cmd, rootOptions.Output, pack)
				}
				return renderResult(cmd, rootOptions.Output, contentPack(item))
			})
		},
	}
	cmd.Flags().BoolVar(&options.OCRAllowed, "ocr", false, "allow OCR fallback")
	cmd.Flags().StringVar(&options.OCRLanguage, "ocr-language", "", "OCR language")
	cmd.Flags().Int64Var(
		&options.MaxTextBytes,
		"max-text-bytes",
		0,
		"maximum extracted text bytes; 0 disables the cap",
	)
	cmd.Flags().StringVar(
		&options.Pages,
		"pages",
		"",
		"inclusive page range, for example 1-40 or 7; bounded by pages_total when pdfinfo is available",
	)
	attachCommandSpec(catalog, cmd, newPDFExtractTextCommandSpec())
	pdfCmd.AddCommand(cmd)
	root.AddCommand(pdfCmd)
}

// newPDFExtractTextCommandSpec describes pdf extract-text in the catalog.
func newPDFExtractTextCommandSpec() CommandSpec {
	return CommandSpec{
		ID:      "pdf.extract-text",
		Path:    []string{"pdf", "extract-text"},
		Summary: "Extract text from a local PDF",
		Description: "Extract text from a local PDF file with optional OCR fallback. Download remote PDFs first. " +
			"A missing or unreadable local input fails with exit code 3 before any tool runs. " +
			"A page selection past pages_total fails with exit code 2 before pdftotext runs.",
		Usage: "skixx pdf extract-text <file> [flags]",
		Examples: []string{
			"skixx pdf extract-text document.pdf",
			"skixx pdf extract-text document.pdf --pages 1-40",
			"skixx pdf extract-text scan.pdf --ocr --ocr-language fra --output-file scan.txt",
		},
		Effects:      []Effect{EffectLocalWrite},
		Idempotent:   true,
		OutputKind:   OutputJSON,
		Artifacts:    []ArtifactKind{ArtifactFile},
		OutputSchema: "content_pack",
		InputSchema: json.RawMessage(
			`{"type":"object","properties":{"file":{"type":"string","description":"local PDF file path"}},"required":["file"]}`,
		),
		Flags: []FlagSpec{
			{Name: "ocr", Type: "bool", Description: "allow OCR fallback"},
			{Name: "ocr-language", Type: "string", Description: "OCR language"},
			{Name: "max-text-bytes", Type: "int", Description: "maximum extracted text bytes; 0 disables the cap"},
			{
				Name: "pages", Type: "string",
				Description: "inclusive page range, for example 1-40 or 7; bounded by pages_total when pdfinfo is available",
			},
			artifactFlagSpec(ArtifactFile, false),
		},
		ExitCodes: standardExitCodes(),
	}
}

// isHTTPURL reports whether value begins with an HTTP or HTTPS URL scheme, ignoring case.
func isHTTPURL(value string) bool {
	lower := strings.ToLower(value)
	return strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://")
}
