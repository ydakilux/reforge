package webui

import (
	"crypto/sha256"
	"crypto/subtle"
	"net"
	"net/http"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ydakilux/reforge/internal/i18n"
)

const (
	maxFailedTokens  = 8 // different wrong tokens allowed before a lock
	firstLock        = time.Minute
	longestLock      = 15 * time.Minute
	forgetFailures   = time.Hour
	maxTrackedClient = 1024
)

// loginLimiter slows down PIN guessing. It counts the different wrong tokens
// that each client sent, so that a browser tab that repeats one outdated token
// is never locked out.
type loginLimiter struct {
	mu      sync.Mutex
	now     func() time.Time
	clients map[string]*clientFailures
}

type clientFailures struct {
	wrong       map[[sha256.Size]byte]bool
	locks       int
	lockedUntil time.Time
	last        time.Time
}

func newLoginLimiter() *loginLimiter {
	return &loginLimiter{now: time.Now, clients: make(map[string]*clientFailures)}
}

func (l *loginLimiter) locked(client string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	c := l.clients[client]
	return c != nil && l.now().Before(c.lockedUntil)
}

func (l *loginLimiter) fail(client, token string) {
	l.mu.Lock()
	defer l.mu.Unlock()
	now := l.now()
	c := l.clients[client]
	if c == nil || now.Sub(c.last) > forgetFailures {
		l.makeRoom(now)
		c = &clientFailures{wrong: make(map[[sha256.Size]byte]bool)}
		l.clients[client] = c
	}
	c.last = now
	c.wrong[sha256.Sum256([]byte(token))] = true
	if len(c.wrong) < maxFailedTokens {
		return
	}
	c.lockedUntil = now.Add(min(firstLock<<min(c.locks, 4), longestLock))
	c.locks++
	clear(c.wrong)
}

// makeRoom keeps the number of tracked clients bounded: it drops the outdated
// ones and, if that is not enough, the one that failed longest ago.
func (l *loginLimiter) makeRoom(now time.Time) {
	if len(l.clients) < maxTrackedClient {
		return
	}
	oldest := ""
	for name, c := range l.clients {
		if now.Sub(c.last) > forgetFailures {
			delete(l.clients, name)
		} else if oldest == "" || c.last.Before(l.clients[oldest].last) {
			oldest = name
		}
	}
	if len(l.clients) >= maxTrackedClient {
		delete(l.clients, oldest)
	}
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

// tokenMatches reports whether candidate is the configured token. An empty
// candidate does not count as a failed attempt.
func (s *Server) tokenMatches(r *http.Request, candidate string) bool {
	if candidate == "" {
		return false
	}
	if subtle.ConstantTimeCompare([]byte(candidate), []byte(s.cfg.AuthToken)) == 1 {
		return true
	}
	s.limiter.fail(clientIP(r), candidate)
	return false
}

// isAuthenticated reports whether r carries the configured token as a bearer
// token, a cookie or a query parameter, or comes from a network without PIN.
func (s *Server) isAuthenticated(r *http.Request) bool {
	return s.cfg.AuthToken == "" || s.isTrustedNetwork(r) || s.carriesToken(r)
}

func (s *Server) carriesToken(r *http.Request) bool {
	if s.limiter.locked(clientIP(r)) {
		return false
	}
	if bearer, ok := strings.CutPrefix(r.Header.Get("Authorization"), "Bearer "); ok && s.tokenMatches(r, bearer) {
		return true
	}
	if c, err := r.Cookie(authCookieName); err == nil && s.tokenMatches(r, c.Value) {
		return true
	}
	return s.tokenMatches(r, r.URL.Query().Get("token"))
}

// isOwner is stricter than isAuthenticated: a network without PIN is not enough.
// The request must carry the token or come from this machine itself, whose user
// can manage the files anyway.
func (s *Server) isOwner(r *http.Request) bool {
	if s.cfg.AuthToken == "" {
		return true
	}
	direct := !slices.ContainsFunc(proxyHeaders, func(h string) bool { return r.Header.Get(h) != "" })
	if direct && addrOf(r.RemoteAddr).IsLoopback() && isLoopbackName(r.Host) {
		return true
	}
	return s.carriesToken(r)
}

func isLoopbackName(hostport string) bool {
	host, _, err := net.SplitHostPort(hostport)
	if err != nil {
		host = hostport
	}
	ip := net.ParseIP(strings.Trim(host, "[]"))
	return strings.EqualFold(host, "localhost") || (ip != nil && ip.IsLoopback())
}

// requireOwner wraps the actions that touch the files of the user. It comes
// after requireAuth.
func (s *Server) requireOwner(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.isOwner(r) {
			s.refuseUnauthenticated(w, r, i18n.T("Enter the PIN of Reforge to do this."))
			return
		}
		next(w, r)
	}
}

// refuseUnauthenticated answers a request without a valid token.
func (s *Server) refuseUnauthenticated(w http.ResponseWriter, r *http.Request, msg string) {
	if s.limiter.locked(clientIP(r)) {
		writeJSONError(w, http.StatusTooManyRequests, i18n.T("Too many wrong PINs. Wait a few minutes, then try again."))
		return
	}
	writeJSONError(w, http.StatusUnauthorized, msg)
}

// checkHost refuses unknown host names while no token is set. Otherwise a web
// page could point its own domain name at this machine (DNS rebinding) and use
// the interface through the visitor's browser.
func (s *Server) checkHost(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if s.cfg.AuthToken == "" && !isLocalOrIP(r.Host) {
			writeJSONError(w, http.StatusForbidden,
				i18n.T("For your safety, Reforge only opens under a name once it has a PIN. Use its address in numbers, such as http://192.168.1.10:8300, or set a PIN in Settings."))
			return
		}
		next.ServeHTTP(w, r)
	})
}

func isLocalOrIP(hostport string) bool {
	host, _, err := net.SplitHostPort(hostport)
	if err != nil {
		host = hostport
	}
	host = strings.TrimSuffix(strings.TrimPrefix(host, "["), "]")
	return strings.EqualFold(host, "localhost") || net.ParseIP(host) != nil
}
