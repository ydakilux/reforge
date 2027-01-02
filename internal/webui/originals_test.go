package webui

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/ydakilux/reforge/internal/database"
	"github.com/ydakilux/reforge/internal/types"
)

// A network without PIN may look at the list, but only the PIN or this PC
// itself may move files or change the PIN.
func TestMovingOriginalsNeedsThePIN(t *testing.T) {
	const phone, pc = "192.168.1.30:5000", "192.168.1.20:8300"
	s := newSecurityTestServer(t, "1234")
	cfg := types.Config{Web: types.WebConfig{NoPINLocal: true}, MinVMAF: 92}
	s.cfg.OnGetConfig = func() (types.Config, error) { return cfg, nil }
	saved := false
	s.cfg.OnSaveConfig = func(ConfigDTO) (types.Config, bool, error) { saved = true; return cfg, false, nil }
	s.cfg.OnCheckCopy = func(context.Context, string, string) string { return "test: nothing is moved" }
	s.interfaceAddrs = func() ([]net.Addr, error) {
		return []net.Addr{&net.IPNet{IP: net.ParseIP("192.168.1.20"), Mask: net.CIDRMask(24, 32)}}, nil
	}
	store, err := database.NewSQLiteStore(filepath.Join(t.TempDir(), "test.db"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	s.cfg.StoreProvider = func() (database.Store, func(), error) { return store, nil, nil }

	call := func(method, path, body, from, host, token, header string) int {
		return send(s, method, path, body, func(r *http.Request) {
			to, _ := net.ResolveTCPAddr("tcp", host)
			*r = *r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey, net.Addr(to)))
			r.RemoteAddr, r.Host = from, host
			if token != "" {
				r.Header.Set("Authorization", "Bearer "+token)
			}
			if header != "" {
				r.Header.Set(header, "198.51.100.7")
			}
		}).Code
	}
	if got := call("GET", "/api/originals", "", phone, pc, "", ""); got != http.StatusOK {
		t.Errorf("list from the phone: %d", got)
	}
	const trash = `{"ids":["x:D:\\"]}`
	for _, tc := range []struct {
		name, from, host, token, header string
		want                            int
	}{
		{"phone without PIN", phone, pc, "", "", http.StatusUnauthorized},
		{"phone with PIN", phone, pc, "1234", "", http.StatusOK},
		{"phone with wrong PIN", phone, pc, "9999", "", http.StatusUnauthorized},
		{"this PC", "127.0.0.1:5000", "127.0.0.1:8300", "", "", http.StatusOK},
		{"proxy on this PC", "127.0.0.1:5000", "127.0.0.1:8300", "", "X-Forwarded-For", http.StatusUnauthorized},
	} {
		if got := call("POST", "/api/originals/trash", trash, tc.from, tc.host, tc.token, tc.header); got != tc.want {
			t.Errorf("%s: status %d, want %d", tc.name, got, tc.want)
		}
	}
	for token, want := range map[string]int{"": http.StatusUnauthorized, "1234": http.StatusOK} {
		if got := call("POST", "/api/duplicates/trash", trash, phone, pc, token, ""); got != want {
			t.Errorf("duplicates with PIN %q: status %d, want %d", token, got, want)
		}
	}
	if got := call("GET", "/api/originals/trash", "", phone, pc, "1234", ""); got != http.StatusMethodNotAllowed {
		t.Errorf("GET: status %d", got)
	}

	settings := ConfigToDTO(types.Config{VideoEncoder: "auto", TargetVMAF: 95, MinVMAF: 92, Activity: types.ActivityConfig{Mode: "eco", IdleMinutes: 3}})
	for _, tc := range []struct {
		newPIN, token string
		want          bool
	}{{"", "", true}, {"5678", "", false}, {"5678", "1234", true}} {
		saved = false
		settings.NewAuthToken = tc.newPIN
		body, _ := json.Marshal(settings)
		call("POST", "/api/config", string(body), phone, pc, tc.token, "")
		if saved != tc.want {
			t.Errorf("new PIN %q with token %q: saved = %t, want %t", tc.newPIN, tc.token, saved, tc.want)
		}
	}
}

func TestTrashRequestTakesNoPaths(t *testing.T) {
	s := newSecurityTestServer(t, "")
	s.cfg.OnGetConfig = func() (types.Config, error) { return types.Config{}, nil }
	s.cfg.OnCheckCopy = func(context.Context, string, string) string { return "" }
	store, err := database.NewSQLiteStore(filepath.Join(t.TempDir(), "test.db"), nil)
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()
	s.cfg.StoreProvider = func() (database.Store, func(), error) { return store, nil, nil }
	victim := filepath.Join(t.TempDir(), "private.txt")
	if err := os.WriteFile(victim, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	body, _ := json.Marshal(map[string][]string{"ids": {victim}})
	w := send(s, http.MethodPost, "/api/originals/trash", string(body), nil)
	if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `"unknown"`) {
		t.Errorf("status %d: %s", w.Code, w.Body)
	}
	if _, err := os.Stat(victim); err != nil {
		t.Error(err)
	}
	if w := send(s, http.MethodPost, "/api/originals/trash", `{"ids":[]}`, nil); w.Code != http.StatusBadRequest {
		t.Errorf("empty list: status %d", w.Code)
	}
}
