package cli

import (
	"encoding/json"
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/alnah/moth/internal/pdf2txt"
)

func addPDFCommands(root *cobra.Command, rootOptions *rootFlags, deps *Dependencies, catalog *Catalog) {
	pdfCmd := newCommandGroup("pdf", "Extract PDF content")
	var options struct {
		OCRAllowed  bool
		OCRLanguage string
		OutputFile  string
	}
	cmd := &cobra.Command{
		Use:   "extract-text <file-or-url>",
		Short: "Extract text from a PDF",
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) != 1 {
				return newInvalidArgumentsError(errors.New("pdf extract-text accepts exactly one file or URL"))
			}
			ctx, cancel := commandContext(cmd, rootOptions)
			defer cancel()
			item, err := deps.PDF2Text.Extract(ctx, args[0], pdf2txt.Options{
				OCRAllowed:   options.OCRAllowed,
				OCRLanguage:  options.OCRLanguage,
				MaxTextBytes: rootOptions.Runtime.Limits.MaxBytes,
			})
			if err != nil {
				return fmt.Errorf("pdf extract-text: %w", err)
			}
			if options.OutputFile != "" {
				if err := writeOutputFile(options.OutputFile, []byte(item.Text)); err != nil {
					return fmt.Errorf("write pdf text: %w", err)
				}
			}
			return renderResult(cmd, rootOptions.Output, contentPack(item))
		},
	}
	cmd.Flags().BoolVar(&options.OCRAllowed, "ocr", false, "allow OCR fallback")
	cmd.Flags().StringVar(&options.OCRLanguage, "ocr-language", "", "OCR language")
	cmd.Flags().StringVar(&options.OutputFile, "output-file", "", "write extracted text to a file")
	attachCommandSpec(catalog, cmd, newPDFExtractTextCommandSpec())
	pdfCmd.AddCommand(cmd)
	root.AddCommand(pdfCmd)
}

// newPDFExtractTextCommandSpec describes pdf extract-text in the catalog.
func newPDFExtractTextCommandSpec() CommandSpec {
	return CommandSpec{
		ID:          "pdf.extract-text",
		Path:        []string{"pdf", "extract-text"},
		Summary:     "Extract text from a PDF",
		Description: "Extract text from a PDF file or URL with optional OCR fallback.",
		Usage:       "moth pdf extract-text <file-or-url> [flags]",
		Examples: []string{
			"moth pdf extract-text document.pdf",
			"moth pdf extract-text scan.pdf --ocr --ocr-language fra --output-file scan.txt",
		},
		Effects:      []Effect{EffectLocalWrite},
		Idempotent:   true,
		OutputKind:   OutputJSON,
		OutputSchema: "content_pack",
		InputSchema: json.RawMessage(
			`{"type":"object","properties":{"input":{"type":"string"}},"required":["input"]}`,
		),
		Flags: []FlagSpec{
			{Name: "ocr", Type: "bool", Description: "allow OCR fallback"},
			{Name: "ocr-language", Type: "string", Description: "OCR language"},
			{Name: "output-file", Type: "string", Description: "write extracted text to a file"},
		},
		ExitCodes: standardExitCodes(),
	}
}
