package webui

import (
	"maps"
	"net/http"
	"net/http/httptest"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/ydakilux/reforge/internal/i18n"
)

func dictionary(t *testing.T, page, lang string) map[string]string {
	t.Helper()
	_, rest, ok := strings.Cut(page, "\n  "+lang+": {\n")
	if !ok {
		t.Fatalf("no %s dictionary", lang)
	}
	body, _, _ := strings.Cut(rest, "\n  }")
	texts := map[string]string{}
	for _, m := range regexp.MustCompile(`(?m)^    (\w+): '(.*)',?$`).FindAllStringSubmatch(body, -1) {
		if _, dup := texts[m[1]]; dup {
			t.Errorf("%s: %s is defined twice", lang, m[1])
		}
		texts[m[1]] = m[2]
	}
	return texts
}

func TestPageTextsExistInBothLanguages(t *testing.T) {
	fr, en := dictionary(t, webUIHTML, "fr"), dictionary(t, webUIHTML, "en")
	if len(fr) < 200 {
		t.Fatalf("only %d French texts found", len(fr))
	}
	for _, key := range slices.Sorted(maps.Keys(fr)) {
		if en[key] == "" {
			t.Errorf("%s has no English text", key)
		}
	}
	for _, key := range slices.Sorted(maps.Keys(en)) {
		if fr[key] == "" {
			t.Errorf("%s has no French text", key)
		}
	}
	used := regexp.MustCompile(`\btn?\('(\w+)'[,)]|data-i18n(?:-[a-z-]+)?="(\w+)"`)
	for _, m := range used.FindAllStringSubmatch(webUIHTML, -1) {
		if key := m[1] + m[2]; en[key] == "" {
			t.Errorf("the page uses the unknown text %s", key)
		}
	}
	// Texts belong in the dictionaries, where both languages exist.
	_, script, _ := strings.Cut(webUIHTML, "let currentLang")
	for i, line := range strings.Split(script, "\n") {
		if regexp.MustCompile(`[éèêàçùûôîœÉÈÀ]|currentLang === '\w+' ?\?`).MatchString(line) {
			t.Errorf("text outside the dictionaries, script line %d: %s", i, strings.TrimSpace(line))
		}
	}
}

func TestLanguageEndpointSwitchesPage(t *testing.T) {
	i18n.Set(i18n.English)
	t.Cleanup(func() { i18n.Set(i18n.English) })
	s := &Server{cfg: ServerConfig{Hub: NewHub("test", "serve"), OnSetLanguage: func(lang string) error {
		i18n.Set(lang)
		return nil
	}}}
	post := func(body string) int {
		rec := httptest.NewRecorder()
		s.handleLanguage(rec, httptest.NewRequest(http.MethodPost, "/api/language", strings.NewReader(body)))
		return rec.Code
	}
	if code := post(`{"language":"xx"}`); code != http.StatusBadRequest {
		t.Errorf("unknown language: status %d", code)
	}
	if code := post(`{"language":"fr"}`); code != http.StatusOK {
		t.Errorf("French: status %d", code)
	}
	rec := httptest.NewRecorder()
	s.handleIndex(rec, httptest.NewRequest(http.MethodGet, "/", nil))
	if !strings.Contains(rec.Body.String(), `<html lang="fr">`) || s.cfg.Hub.Snapshot().Language != "fr" {
		t.Error("the page or the status does not follow the language")
	}
}
