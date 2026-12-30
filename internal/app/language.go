package app

import (
	"os"
	"path/filepath"

	cfgpkg "github.com/ydakilux/reforge/internal/config"
	"github.com/ydakilux/reforge/internal/i18n"
)

// InitLanguage applies the language saved in reforge.json, for the texts shown
// before the settings are loaded and for the report commands.
func InitLanguage() {
	path, err := defaultConfigPath()
	if err != nil {
		i18n.Set("")
		return
	}
	i18n.Set(cfgpkg.SavedLanguage(path))
}

// setLanguage applies the command-line language, or else the saved one.
func setLanguage(flagValue, saved string) error {
	if flagValue != "" {
		if i18n.Normalize(flagValue) == "" {
			return i18n.Errorf("unknown language %q: use en or fr", flagValue)
		}
		saved = flagValue
	}
	i18n.Set(saved)
	return nil
}

// toggleSavedLanguage switches between English and French and saves the choice.
func toggleSavedLanguage() error {
	path, err := defaultConfigPath()
	if err != nil {
		return err
	}
	cfg, err := cfgpkg.LoadConfig(path)
	if err != nil {
		return err
	}
	cfg.Language = i18n.French
	if i18n.Current() == i18n.French {
		cfg.Language = i18n.English
	}
	if err := cfgpkg.SaveConfig(path, cfg); err != nil {
		return err
	}
	i18n.Set(cfg.Language)
	return nil
}

func defaultConfigPath() (string, error) {
	exe, err := os.Executable()
	if err != nil {
		return "", err
	}
	return filepath.Join(filepath.Dir(exe), "reforge.json"), nil
}
