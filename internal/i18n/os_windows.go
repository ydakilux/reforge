package i18n

import "golang.org/x/sys/windows"

// osLanguage returns the display language of Windows, such as "fr-BE".
func osLanguage() string {
	langs, err := windows.GetUserPreferredUILanguages(windows.MUI_LANGUAGE_NAME)
	if err != nil || len(langs) == 0 {
		return ""
	}
	return langs[0]
}
