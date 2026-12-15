package pdf2txt

import (
	"context"
	"fmt"
	"regexp"
	"strconv"

	"github.com/alnah/skixx/internal/tools"
)

// pdfInfoPagesPattern matches the Pages line printed by pdfinfo.
var pdfInfoPagesPattern = regexp.MustCompile(`(?m)^Pages:\s+(\d+)\s*$`)

// runPDFToText runs pdftotext for the configured page range and records that
// range plus pagesTotal, which callers precompute with validatePageRange. A
// zero pagesTotal leaves pages_total unpublished.
func (extractor *Extractor) runPDFToText(
	ctx context.Context,
	inputPDF string,
	outputPath string,
	pagesTotal int,
) (pdfText, error) {
	path, err := extractor.toolPath(ctx, tools.ToolPDFToText, extractor.pdfToTextPath, "PDFTOTEXT_PATH")
	if err != nil {
		return pdfText{}, err
	}
	_, err = extractor.runner.Run(ctx, extractor.pdfToTextCommand(path, inputPDF, outputPath))
	if err != nil {
		return pdfText{}, fmt.Errorf("run pdftotext: %w", err)
	}

	text, err := readTextFile(outputPath, extractor.maxTextBytes)
	if err != nil {
		return pdfText{}, err
	}
	if extractor.firstPage > 0 {
		text.PageStart = extractor.firstPage
		text.PageEnd = extractor.lastPage
		text.PagesTotal = pagesTotal
	}

	return text, nil
}

// documentPages reads the total page count with pdfinfo. It is best effort: a
// missing tool, a failing run, or unparsable output reports false, so callers
// skip the page bound and leave pages_total unpublished.
func (extractor *Extractor) documentPages(ctx context.Context, inputPDF string) (int, bool) {
	path, err := extractor.toolPath(ctx, tools.ToolPDFInfo, extractor.pdfInfoPath, "PDFINFO_PATH")
	if err != nil {
		return 0, false
	}
	result, err := extractor.runner.Run(ctx, tools.Command{
		Tool:             tools.ToolPDFInfo,
		Path:             path,
		Args:             []string{inputPDF},
		StdoutLimitBytes: 4096,
		StderrLimitBytes: 4096,
	})
	if err != nil {
		return 0, false
	}
	match := pdfInfoPagesPattern.FindSubmatch(result.Stdout)
	if len(match) != 2 {
		return 0, false
	}
	total, err := strconv.Atoi(string(match[1]))
	if err != nil || total <= 0 {
		return 0, false
	}

	return total, true
}

func (extractor *Extractor) runOCRMyPDF(ctx context.Context, inputPDF string, outputPDF string) error {
	_, err := extractor.toolPath(ctx, tools.ToolTesseract, extractor.tesseractPath, "TESSERACT_PATH")
	if err != nil {
		return err
	}

	path, err := extractor.toolPath(ctx, tools.ToolOCRMyPDF, extractor.ocrMyPDFPath, "OCRMYPDF_PATH")
	if err != nil {
		return err
	}
	_, err = extractor.runner.Run(ctx, extractor.ocrMyPDFCommand(path, inputPDF, outputPDF))
	if err != nil {
		return fmt.Errorf("run ocrmypdf: %w", err)
	}

	return nil
}

func (extractor *Extractor) pdfToTextCommand(path string, inputPDF string, outputPath string) tools.Command {
	args := []string{"-layout"}
	if extractor.firstPage > 0 {
		args = append(args, "-f", strconv.Itoa(extractor.firstPage), "-l", strconv.Itoa(extractor.lastPage))
	}
	args = append(args, inputPDF, outputPath)

	return tools.Command{
		Tool:             tools.ToolPDFToText,
		Path:             path,
		Args:             args,
		StdoutLimitBytes: extractor.maxTextBytes,
		StderrLimitBytes: extractor.maxTextBytes,
	}
}

func (extractor *Extractor) ocrMyPDFCommand(path string, inputPDF string, outputPDF string) tools.Command {
	return tools.Command{
		Tool: tools.ToolOCRMyPDF,
		Path: path,
		Args: []string{
			"-l", extractor.ocrLanguage,
			"--mode", extractor.ocrMode,
			"--output-type", "pdf",
			"--optimize", "0",
			inputPDF,
			outputPDF,
		},
		StdoutLimitBytes: extractor.maxTextBytes,
		StderrLimitBytes: extractor.maxTextBytes,
	}
}

func (extractor *Extractor) toolPath(
	ctx context.Context,
	name tools.ToolName,
	explicitPath string,
	envVar string,
) (string, error) {
	if explicitPath != "" {
		return explicitPath, nil
	}
	resolved, err := tools.Resolve(ctx, tools.ResolveOptions{
		Name:     name,
		EnvVar:   envVar,
		ToolsDir: extractor.toolsDir,
	})
	if err != nil {
		return "", err
	}

	return resolved.Path, nil
}
