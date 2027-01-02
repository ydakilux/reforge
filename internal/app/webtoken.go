package app

import (
	"crypto/rand"
	"net"
	"strings"

	cfgpkg "github.com/ydakilux/reforge/internal/config"
	"github.com/ydakilux/reforge/internal/fileutil"
	"github.com/ydakilux/reforge/internal/i18n"
	"github.com/ydakilux/reforge/internal/types"
)

const (
	webTokenLength = 8
	// 32 characters without the look-alikes 0/O and 1/I.
	webTokenAlphabet = "23456789ABCDEFGHJKLMNPQRSTUVWXYZ"
)

// ensureWebToken makes sure that a Web UI reachable from other machines asks
// for a token. If none is configured, it creates one in cfg and saves it to the
// config file, so that it stays the same on the next start. When saving fails,
// the token is still set in cfg and the error is returned.
func ensureWebToken(cfg *types.Config, cfgPath string) error {
	if cfg.Web.AuthToken != "" || isLoopbackAddr(cfg.Web.ListenAddr) {
		return nil
	}
	cfg.Web.AuthToken = newWebToken()

	// Save into the file's own content: cfg also holds command-line overrides.
	saved, err := cfgpkg.LoadConfig(cfgPath)
	if err != nil {
		return i18n.Errorf("the PIN could not be saved in reforge.json: %s", fileutil.Reason(err))
	}
	saved.Web.AuthToken = cfg.Web.AuthToken
	if err := cfgpkg.SaveConfig(cfgPath, saved); err != nil {
		return i18n.Errorf("the PIN could not be saved in reforge.json: %s", fileutil.Reason(err))
	}
	return nil
}

func newWebToken() string {
	b := make([]byte, webTokenLength)
	_, _ = rand.Read(b) // never fails: crypto/rand stops the program instead
	for i := range b {
		b[i] = webTokenAlphabet[int(b[i])%len(webTokenAlphabet)]
	}
	return string(b)
}

func isLoopbackAddr(addr string) bool {
	host, _, err := net.SplitHostPort(strings.TrimSpace(addr))
	if err != nil {
		return false
	}
	if strings.EqualFold(host, "localhost") {
		return true
	}
	ip := net.ParseIP(host)
	return ip != nil && ip.IsLoopback()
}
