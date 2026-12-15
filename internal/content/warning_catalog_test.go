package content_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/alnah/skixx/internal/content"
)

// TestWarningCatalogCoversEveryDeclaredWarning requires the public catalog to
// list every Warning constant exactly once, so adding a constant without a
// catalog entry fails before any consumer sees an undocumented code.
func TestWarningCatalogCoversEveryDeclaredWarning(t *testing.T) {
	catalog := content.WarningCatalog()
	declared := declaredWarningCodes(t)

	got := make([]string, 0, len(catalog))
	seen := make(map[string]bool, len(catalog))
	for index, info := range catalog {
		code := string(info.Code)
		if code == "" {
			t.Fatalf("WarningCatalog entry %d has an empty code", index)
		}
		if seen[code] {
			t.Errorf("WarningCatalog lists code %q more than once", code)
		}
		seen[code] = true
		got = append(got, code)
	}

	if !slices.Equal(got, declared) {
		t.Fatalf(
			"WarningCatalog codes = %v, want every declared Warning constant in ascending order %v",
			got, declared,
		)
	}
}

// TestWarningCatalogDescribesEveryCode requires each public warning code to
// carry a non-empty description without surrounding whitespace.
func TestWarningCatalogDescribesEveryCode(t *testing.T) {
	for _, info := range content.WarningCatalog() {
		code := string(info.Code)
		if code == "" {
			t.Fatalf("WarningCatalog contains a description without a code: %q", info.Description)
		}
		if strings.TrimSpace(info.Description) == "" {
			t.Errorf("WarningCatalog description for %q is empty", code)
		}
		if strings.TrimSpace(info.Description) != info.Description {
			t.Errorf(
				"WarningCatalog description for %q has leading or trailing space: %q",
				code, info.Description,
			)
		}
	}
}

// declaredWarningCodes reads the package source and returns every warning
// constant value in ascending order, so the catalog test does not rely on a
// hand-maintained duplicate list.
func declaredWarningCodes(t *testing.T) []string {
	t.Helper()

	fset := token.NewFileSet()
	entries, err := os.ReadDir(".")
	if err != nil {
		t.Fatalf("read content package for Warning constants: %v", err)
	}

	codes := make([]string, 0)
	for _, entry := range entries {
		name := entry.Name()
		if entry.IsDir() || !strings.HasSuffix(name, ".go") || strings.HasSuffix(name, "_test.go") {
			continue
		}
		file, parseErr := parser.ParseFile(fset, name, nil, 0)
		if parseErr != nil {
			t.Fatalf("parse %s for Warning constants: %v", name, parseErr)
		}
		codes = append(codes, warningCodesInFile(t, fset, file)...)
	}
	if len(codes) == 0 {
		t.Fatal("found no Warning constants in the content package")
	}
	slices.Sort(codes)
	return codes
}

// warningCodesInFile collects string values of constants declared with the
// Warning type, following Go's implicit const type and expression repetition.
func warningCodesInFile(t *testing.T, fset *token.FileSet, file *ast.File) []string {
	t.Helper()

	codes := make([]string, 0)
	for _, decl := range file.Decls {
		gen, ok := decl.(*ast.GenDecl)
		if !ok || gen.Tok != token.CONST {
			continue
		}
		currentType := ""
		var currentValue ast.Expr
		for _, spec := range gen.Specs {
			valueSpec, ok := spec.(*ast.ValueSpec)
			if !ok {
				continue
			}
			if valueSpec.Type != nil {
				if ident, isIdent := valueSpec.Type.(*ast.Ident); isIdent {
					currentType = ident.Name
				} else {
					currentType = ""
				}
			}
			if len(valueSpec.Values) > 0 {
				currentValue = valueSpec.Values[0]
			}
			if currentType != "Warning" || currentValue == nil {
				continue
			}
			literal, ok := currentValue.(*ast.BasicLit)
			if !ok || literal.Kind != token.STRING {
				t.Fatalf(
					"Warning constant at %s is not a string literal, so the catalog cannot be checked",
					fset.Position(valueSpec.Pos()).String(),
				)
			}
			code, err := strconv.Unquote(literal.Value)
			if err != nil {
				t.Fatalf("unquote Warning constant %q: %v", literal.Value, err)
			}
			codes = append(codes, code)
		}
	}
	return codes
}
