package dashboard

import (
	"strings"
	"testing"

	"github.com/ydakilux/reforge/internal/i18n"
)

func TestPageFollowsLanguage(t *testing.T) {
	t.Cleanup(func() { i18n.Set(i18n.English) })
	for lang, want := range map[string]string{i18n.English: ">Space Savings<", i18n.French: ">Gain de place<"} {
		i18n.Set(lang)
		page := renderHTML(`{"path":"{{Date}}"}`)
		if !strings.Contains(page, want) || !strings.Contains(page, `<html lang="`+lang+`">`) {
			t.Errorf("the page is not in %q", lang)
		}
		if !strings.Contains(page, `const DATA = {"path":"{{Date}}"};`) {
			t.Error("the data must stay as it is")
		}
	}
}

// Some texts are inside JavaScript strings, where a quote would end the string.
func TestTranslationsHoldNoQuotes(t *testing.T) {
	i18n.Set(i18n.French)
	t.Cleanup(func() { i18n.Set(i18n.English) })
	for _, m := range templateText.FindAllString(pageTemplate, -1) {
		if fr := i18n.T(m[2 : len(m)-2]); strings.ContainsAny(fr, "\"'`\\") {
			t.Errorf("%s: the translation %q holds a quote", m, fr)
		}
	}
}
