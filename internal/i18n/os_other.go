//go:build !windows

package i18n

// osLanguage is empty: these systems use the environment variables.
func osLanguage() string { return "" }
