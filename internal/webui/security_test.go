package webui

import (
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"regexp"
	"strings"
	"testing"
	"time"
)

func newSecurityTestServer(t *testing.T, token string) *Server {
	t.Helper()
	s, err := NewServer(ServerConfig{
		ListenAddr: "127.0.0.1:0", AuthToken: token, Hub: NewHub("test", "serve"),
		OnControl: func(string) error { return nil },
	})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { s.listener.Close() })
	return s
}

func send(s *Server, method, path, body string, edit func(*http.Request)) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, strings.NewReader(body))
	r.Host = "127.0.0.1:8300"
	if edit != nil {
		edit(r)
	}
	w := httptest.NewRecorder()
	s.httpSrv.Handler.ServeHTTP(w, r)
	return w
}

func TestCrossSiteRequestsAreRefused(t *testing.T) {
	s := newSecurityTestServer(t, "")
	for _, tc := range []struct {
		name, origin, site string
		want               int
	}{
		{"own page", "http://127.0.0.1:8300", "same-origin", http.StatusOK},
		{"own page over plain HTTP on the network", "http://127.0.0.1:8300", "", http.StatusOK},
		{"script or curl", "", "", http.StatusOK},
		{"other site", "https://evil.example", "cross-site", http.StatusForbidden},
		{"other site, old browser", "https://evil.example", "", http.StatusForbidden},
	} {
		w := send(s, http.MethodPost, "/api/control", `{"action":"pause"}`, func(r *http.Request) {
			if tc.origin != "" {
				r.Header.Set("Origin", tc.origin)
			}
			if tc.site != "" {
				r.Header.Set("Sec-Fetch-Site", tc.site)
			}
		})
		if w.Code != tc.want {
			t.Errorf("%s: status = %d, want %d (%s)", tc.name, w.Code, tc.want, w.Body)
		}
	}
}

func TestHostNamesNeedToken(t *testing.T) {
	for _, tc := range []struct {
		token, host string
		want        int
	}{
		{"", "localhost:8300", http.StatusOK},
		{"", "192.168.1.20:8300", http.StatusOK},
		{"", "[::1]:8300", http.StatusOK},
		{"", "[::1]", http.StatusOK},
		{"", "evil.example:8300", http.StatusForbidden},
		{"1234", "reforge.example", http.StatusOK},
	} {
		w := send(newSecurityTestServer(t, tc.token), http.MethodGet, "/api/status", "", func(r *http.Request) {
			r.Host = tc.host
			if tc.token != "" {
				r.Header.Set("Authorization", "Bearer "+tc.token)
			}
		})
		if w.Code != tc.want {
			t.Errorf("token %q, host %q: status = %d, want %d", tc.token, tc.host, w.Code, tc.want)
		}
	}
}

func TestWrongTokensLockTheClient(t *testing.T) {
	s := newSecurityTestServer(t, "1234")
	now := time.Now()
	s.limiter.now = func() time.Time { return now }
	login := func(addr, token string) int {
		return send(s, http.MethodPost, "/api/auth/login", fmt.Sprintf(`{"token":%q}`, token),
			func(r *http.Request) { r.RemoteAddr = addr }).Code
	}
	const attacker, other = "192.0.2.1:5000", "192.0.2.2:5000"

	// A tab repeating one outdated token is refused but never locked.
	for range 50 {
		if got := login(other, "old"); got != http.StatusUnauthorized {
			t.Fatalf("outdated token: status = %d, want 401", got)
		}
	}
	for i := range maxFailedTokens {
		login(attacker, fmt.Sprint("guess", i))
	}
	if got := login(attacker, "1234"); got != http.StatusTooManyRequests {
		t.Errorf("locked client: status = %d, want 429", got)
	}
	w := send(s, http.MethodGet, "/api/status", "", func(r *http.Request) {
		r.RemoteAddr = attacker
		r.Header.Set("Authorization", "Bearer 1234")
	})
	if w.Code != http.StatusTooManyRequests {
		t.Errorf("locked client with bearer token: status = %d, want 429", w.Code)
	}
	if got := login(other, "1234"); got != http.StatusOK {
		t.Errorf("other client: status = %d, want 200", got)
	}
	now = now.Add(firstLock)
	if got := login(attacker, "1234"); got != http.StatusOK {
		t.Errorf("after the lock: status = %d, want 200", got)
	}
}

func TestLoginLimiterStaysBounded(t *testing.T) {
	l := newLoginLimiter()
	for i := range maxTrackedClient * 2 {
		l.fail(fmt.Sprint(i), "x")
	}
	if n := len(l.clients); n > maxTrackedClient {
		t.Errorf("tracking %d clients, want at most %d", n, maxTrackedClient)
	}
}

// HTML-escaped text inside an inline handler is unescaped before it runs, so a
// file or folder name placed there could inject script. Handlers must read
// names from data attributes instead.
func TestInlineHandlersEmbedNoText(t *testing.T) {
	w := send(newSecurityTestServer(t, ""), http.MethodGet, "/", "", nil)
	page, _ := io.ReadAll(w.Body)
	handlers := regexp.MustCompile(`on[a-z]+="[^"]*' \+ ([^+]+) \+`).FindAllSubmatch(page, -1)
	if len(handlers) == 0 {
		t.Fatal("no inline handler found: update this test")
	}
	numeric := regexp.MustCompile(`(?i)(id|num|page|idx|i)$`)
	for _, h := range handlers {
		if arg := strings.TrimSpace(string(h[1])); !numeric.MatchString(arg) {
			t.Errorf("handler embeds %q: %s", arg, h[0])
		}
	}
}
