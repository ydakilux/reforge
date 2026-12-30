package i18n_test

import (
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/ydakilux/reforge/internal/i18n"
)

var (
	verbs    = regexp.MustCompile(`%[-+#0]*[0-9]*(\.[0-9]+)?[a-zA-Z%]`)
	pageText = regexp.MustCompile(`\{\{([^}]+)\}\}`)
)

// textsInCode returns the English texts that the code passes to this package,
// and those of the dashboard page.
func textsInCode(t *testing.T) map[string]bool {
	t.Helper()
	texts := map[string]bool{}
	root := filepath.Join("..", "..")
	err := filepath.WalkDir(root, func(path string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(path, ".go") || strings.HasSuffix(path, "_test.go") {
			return err
		}
		src, err := os.ReadFile(path)
		if err != nil {
			return err
		}
		if strings.HasSuffix(filepath.ToSlash(path), "dashboard/template.go") {
			for _, m := range pageText.FindAllStringSubmatch(string(src), -1) {
				texts[m[1]] = true
			}
		}
		file, err := parser.ParseFile(token.NewFileSet(), path, src, 0)
		if err != nil {
			return err
		}
		ast.Inspect(file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok || len(call.Args) == 0 {
				return true
			}
			fn, ok := call.Fun.(*ast.SelectorExpr)
			if !ok || !slices.Contains([]string{"T", "N", "Errorf"}, fn.Sel.Name) {
				return true
			}
			pkg, ok := fn.X.(*ast.Ident)
			if !ok || pkg.Name != "i18n" {
				return true
			}
			if lit, ok := call.Args[0].(*ast.BasicLit); ok {
				text, _ := strconv.Unquote(lit.Value)
				texts[text] = true
			}
			return true
		})
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	return texts
}

func TestEveryTextHasOneFrenchTranslation(t *testing.T) {
	texts := textsInCode(t)
	if len(texts) < 300 {
		t.Fatalf("only %d texts found in the code", len(texts))
	}
	for text := range texts {
		fr, ok := i18n.FrenchTexts[text]
		if !ok {
			t.Errorf("no French translation for %q", text)
			continue
		}
		if want, got := verbs.FindAllString(text, -1), verbs.FindAllString(fr, -1); !slices.Equal(want, got) {
			t.Errorf("%q has verbs %v, its translation has %v", text, want, got)
		}
	}
	for text := range i18n.FrenchTexts {
		if !texts[text] {
			t.Errorf("translation of an unused text: %q", text)
		}
	}
}

func TestLanguageChoice(t *testing.T) {
	t.Cleanup(func() { i18n.Set(i18n.English) })
	for _, tc := range []struct{ setting, locale, want string }{
		{"fr", "en_US.UTF-8", "fr"},
		{"en", "fr_BE.UTF-8", "en"},
		{"", "fr_BE.UTF-8", "fr"},
		{"", "de_DE.UTF-8", "en"},
		{"klingon", "C", "en"},
	} {
		t.Setenv("LC_ALL", tc.locale)
		i18n.Set(tc.setting)
		if got := i18n.Current(); got != tc.want {
			t.Errorf("setting %q with locale %q = %q, want %q", tc.setting, tc.locale, got, tc.want)
		}
	}
	i18n.Set("fr")
	if got := i18n.T("%d run(s)", 3); got != "3 run(s)" {
		t.Errorf("T = %q", got)
	}
	if got := i18n.T("Quit"); got != "Quitter" {
		t.Errorf("T = %q", got)
	}
}
