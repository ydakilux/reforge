// Package i18n holds the display language of Reforge and translates its texts.
//
// The English text in the code is the key: T("Paused") returns "En pause" when
// the language is French. The test of this package fails when a text has no
// French translation, or when a translation is no longer used.
package i18n

import (
	"fmt"
	"os"
	"strings"
	"sync/atomic"
)

// Supported languages.
const (
	English = "en"
	French  = "fr"
)

var useFrench atomic.Bool

// Set selects the display language. "" (automatic) follows the system: French
// on a French system, English everywhere else.
func Set(lang string) {
	if lang = Normalize(lang); lang == "" {
		lang = systemLanguage()
	}
	useFrench.Store(lang == French)
}

// Current returns the language in use.
func Current() string {
	if useFrench.Load() {
		return French
	}
	return English
}

// Normalize returns the supported language that a setting or a locale such as
// "fr_BE.UTF-8" names, or "" when it names none.
func Normalize(lang string) string {
	lang = strings.ToLower(strings.TrimSpace(lang))
	for _, l := range []string{English, French} {
		if lang == l || strings.HasPrefix(lang, l+"-") || strings.HasPrefix(lang, l+"_") {
			return l
		}
	}
	return ""
}

// systemLanguage prefers the variables that Unix systems and terminals set,
// also on Windows, over the language of the Windows display.
func systemLanguage() string {
	for _, name := range []string{"LC_ALL", "LC_MESSAGES", "LANG"} {
		if v := os.Getenv(name); v != "" {
			return Normalize(v)
		}
	}
	return Normalize(osLanguage())
}

// T translates an English text, or a fmt format when it has arguments.
func T(text string, args ...any) string {
	text = translate(text)
	if len(args) == 0 {
		return text
	}
	return fmt.Sprintf(text, args...)
}

// Errorf is fmt.Errorf with a translated format.
func Errorf(format string, args ...any) error {
	return fmt.Errorf(translate(format), args...)
}

// N marks a text for translation where it is only declared. Pass the value to T
// where it is displayed.
func N(text string) string { return text }

func translate(text string) string {
	if useFrench.Load() {
		if fr, ok := french[text]; ok {
			return fr
		}
	}
	return text
}
