package app

import (
	"path/filepath"
	"regexp"
	"testing"

	cfgpkg "github.com/ydakilux/reforge/internal/config"
	"github.com/ydakilux/reforge/internal/types"
)

func TestEnsureWebToken(t *testing.T) {
	for _, tc := range []struct {
		addr, token string
		wantNew     bool
	}{
		{"127.0.0.1:8300", "", false},
		{"localhost:8300", "", false},
		{"[::1]:8300", "", false},
		{"0.0.0.0:8300", "", true},
		{":8300", "", true},
		{"192.168.1.20:8300", "", true},
		{"0.0.0.0:8300", "mine", false},
	} {
		path := filepath.Join(t.TempDir(), "reforge.json")
		if err := cfgpkg.SaveConfig(path, types.Config{QualityPreset: "saved"}); err != nil {
			t.Fatal(err)
		}
		// The preset stands for a command-line override that must not be saved.
		cfg := types.Config{QualityPreset: "override", Web: types.WebConfig{ListenAddr: tc.addr, AuthToken: tc.token}}
		if err := ensureWebToken(&cfg, path); err != nil {
			t.Fatal(err)
		}
		saved, err := cfgpkg.LoadConfig(path)
		if err != nil {
			t.Fatal(err)
		}
		if !tc.wantNew {
			if cfg.Web.AuthToken != tc.token || saved.Web.AuthToken != "" {
				t.Errorf("%s: token changed to %q, saved %q", tc.addr, cfg.Web.AuthToken, saved.Web.AuthToken)
			}
			continue
		}
		if !regexp.MustCompile(`^[2-9A-HJ-NP-Z]{8}$`).MatchString(cfg.Web.AuthToken) {
			t.Errorf("%s: token = %q", tc.addr, cfg.Web.AuthToken)
		}
		if saved.Web.AuthToken != cfg.Web.AuthToken || saved.QualityPreset != "saved" {
			t.Errorf("%s: saved token %q and preset %q", tc.addr, saved.Web.AuthToken, saved.QualityPreset)
		}
	}
}
