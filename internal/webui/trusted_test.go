package webui

import (
	"context"
	"net"
	"net/http"
	"testing"

	"github.com/ydakilux/reforge/internal/types"
)

func TestTrustedNetworksNeedNoPIN(t *testing.T) {
	const (
		home, homePC = "192.168.1.30:5000", "192.168.1.20:8300"
		tail, tailPC = "100.101.102.103:5000", "100.90.80.70:8300"
	)
	var web types.WebConfig
	s := newSecurityTestServer(t, "1234")
	s.cfg.OnGetConfig = func() (types.Config, error) { return types.Config{Web: web}, nil }
	s.interfaceAddrs = func() ([]net.Addr, error) {
		return []net.Addr{
			&net.IPNet{IP: net.ParseIP("192.168.1.20"), Mask: net.CIDRMask(24, 32)},
			&net.IPNet{IP: net.ParseIP("203.0.113.5"), Mask: net.CIDRMask(24, 32)},
			&net.IPNet{IP: net.ParseIP("100.90.80.70"), Mask: net.CIDRMask(32, 32)},
		}, nil
	}
	local, tailscale := types.WebConfig{NoPINLocal: true}, types.WebConfig{NoPINTailscale: true}
	both := types.WebConfig{NoPINLocal: true, NoPINTailscale: true}

	for _, tc := range []struct {
		name           string
		web            types.WebConfig
		from, to, host string
		header         string
		trusted        bool
	}{
		{"home, options off", types.WebConfig{}, home, homePC, homePC, "", false},
		{"Tailscale, options off", types.WebConfig{}, tail, tailPC, tailPC, "", false},
		{"home", local, home, homePC, homePC, "", true},
		{"home by computer name", local, home, homePC, "my-pc:8300", "", true},
		{"this PC", local, "127.0.0.1:5000", "127.0.0.1:8300", "localhost:8300", "", true},
		{"home, only Tailscale on", tailscale, home, homePC, homePC, "", false},
		{"this PC, only Tailscale on", tailscale, "127.0.0.1:5000", "127.0.0.1:8300", "localhost:8300", "", false},
		{"Tailscale", tailscale, tail, tailPC, tailPC, "", true},
		{"Tailscale IPv6", tailscale, "[fd7a:115c:a1e0::5]:5000", "[fd7a:115c:a1e0::6]:8300", "[fd7a:115c:a1e0::6]:8300", "", true},
		{"Tailscale by name", tailscale, tail, tailPC, "my-pc.tail1234.ts.net:8300", "", true},
		{"Tailscale, only home on", local, tail, tailPC, tailPC, "", false},
		{"Tailscale-like address on another interface", both, tail, homePC, homePC, "", false},
		{"another private network", both, "192.168.2.30:5000", homePC, homePC, "", false},
		{"internet through a forwarded port", both, "198.51.100.7:5000", homePC, "203.0.113.9:8300", "", false},
		{"public neighbour", both, "203.0.113.6:5000", "203.0.113.5:8300", "203.0.113.5:8300", "", false},
		{"reverse proxy at home", both, home, homePC, homePC, "X-Forwarded-For", false},
		{"reverse proxy on this PC", both, "127.0.0.1:5000", "127.0.0.1:8300", "localhost:8300", "X-Real-IP", false},
		{"web site pointing its name here", both, home, homePC, "evil.example:8300", "", false},
	} {
		web = tc.web
		w := send(s, http.MethodGet, "/api/status", "", func(r *http.Request) {
			to, err := net.ResolveTCPAddr("tcp", tc.to)
			if err != nil {
				t.Fatal(err)
			}
			*r = *r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey, net.Addr(to)))
			r.RemoteAddr, r.Host = tc.from, tc.host
			if tc.header != "" {
				r.Header.Set(tc.header, "198.51.100.7")
			}
		})
		want := http.StatusUnauthorized
		if tc.trusted {
			want = http.StatusOK
		}
		if w.Code != want {
			t.Errorf("%s: status = %d, want %d", tc.name, w.Code, want)
		}
	}
}

// Other web sites must not control Reforge through a trusted visitor's browser.
func TestTrustedNetworkStillRefusesOtherSites(t *testing.T) {
	s := newSecurityTestServer(t, "1234")
	s.cfg.OnGetConfig = func() (types.Config, error) {
		return types.Config{Web: types.WebConfig{NoPINLocal: true}}, nil
	}
	post := func(origin string) int {
		return send(s, http.MethodPost, "/api/control", `{"action":"pause"}`, func(r *http.Request) {
			*r = *r.WithContext(context.WithValue(r.Context(), http.LocalAddrContextKey, s.listener.Addr()))
			r.RemoteAddr = "127.0.0.1:5000"
			r.Header.Set("Origin", origin)
		}).Code
	}
	if got := post("http://127.0.0.1:8300"); got != http.StatusOK {
		t.Errorf("own page: status = %d, want 200", got)
	}
	if got := post("https://evil.example"); got != http.StatusForbidden {
		t.Errorf("other site: status = %d, want 403", got)
	}
}
