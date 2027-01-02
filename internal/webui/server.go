package webui

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/sirupsen/logrus"

	"github.com/ydakilux/reforge/internal/activity"
	cfgpkg "github.com/ydakilux/reforge/internal/config"
	"github.com/ydakilux/reforge/internal/converter"
	"github.com/ydakilux/reforge/internal/dashboard"
	"github.com/ydakilux/reforge/internal/database"
	"github.com/ydakilux/reforge/internal/fileutil"
	"github.com/ydakilux/reforge/internal/i18n"
	"github.com/ydakilux/reforge/internal/notify"
	"github.com/ydakilux/reforge/internal/originals"
	"github.com/ydakilux/reforge/internal/outcome"
	"github.com/ydakilux/reforge/internal/types"
)

const authCookieName = "reforge_token"

// DriveEntry describes one mounted storage volume exposed to the remote folder picker.
type DriveEntry struct {
	Root      string `json:"root"`
	Label     string `json:"label"`
	FreeBytes int64  `json:"freeBytes"`
}

// DirListing returns subdirectories and video file summary for GET /api/fs/list.
type DirListing struct {
	Path             string     `json:"path"`
	Parent           string     `json:"parent"`
	Subdirs          []DirChild `json:"subdirs"`
	DirectVideoFiles int        `json:"directVideoFiles"`
	DirectVideoBytes int64      `json:"directVideoBytes"`
}

// DirChild represents one subdirectory inside a browsed folder.
type DirChild struct {
	Name string `json:"name"`
	Path string `json:"path"`
}

// StartRunRequest carries parameters submitted from the "Convert" page.
type StartRunRequest struct {
	Paths         []string `json:"paths"`
	Encoder       string   `json:"encoder"`       // e.g. "auto", "auto_av1", "hevc_nvenc", "libsvtav1"
	QualityPreset string   `json:"qualityPreset"` // "auto_vmaf", "high_quality", "balanced", "space_saver"
	FilmGrain     int      `json:"filmGrain"`
	ParallelJobs  int      `json:"parallelJobs"`
	OutputDrive   string   `json:"outputDrive"` // "" = same drive as source
	Bypass        bool     `json:"bypass"`
	RetryRejected bool     `json:"retryRejected"` // only files rejected earlier; wins over Bypass
	ForceHevc     bool     `json:"forceHevc"`
	ForceAV1      bool     `json:"forceAv1"`
	NoVerify      bool     `json:"noVerify"`
	TargetVMAF    float64  `json:"targetVmaf"`
	MinVMAF       float64  `json:"minVmaf"`
	DryRun        bool     `json:"dryRun"`

	// Restored marks a run that a restart of Reforge interrupted or kept waiting.
	// DoneSince is when such a run first started: files done since then are not
	// done again, even with Bypass or RetryRejected.
	Restored  bool      `json:"-"`
	DoneSince time.Time `json:"-"`
}

// ConfigDTO is the editable configuration payload exposed via GET/POST /api/config.
type ConfigDTO struct {
	VideoEncoder       string  `json:"videoEncoder"`
	QualityPreset      string  `json:"qualityPreset"`
	AV1FilmGrain       int     `json:"av1FilmGrain"`
	MaxParallelJobs    int     `json:"maxParallelJobs"`
	MaxEncodesPerGPU   int     `json:"maxEncodesPerGpu"`
	VerifyQuality      bool    `json:"verifyQuality"`
	TargetVMAF         float64 `json:"targetVmaf"`
	MinVMAF            float64 `json:"minVmaf"`
	ExpressSetup       bool    `json:"expressSetup"`
	DefaultOutputDrive string  `json:"defaultOutputDrive"`
	BypassByDefault    bool    `json:"bypassByDefault"`
	ForceHevcByDefault bool    `json:"forceHevcByDefault"`
	ForceAV1ByDefault  bool    `json:"forceAv1ByDefault"`
	UsePartialHash     bool    `json:"usePartialHash"`
	DisableHWDecode    bool    `json:"disableHwDecode"`
	ActivityMode       string  `json:"activityMode"`
	IdleMinutes        int     `json:"idleMinutes"`
	WebEnabled         bool    `json:"webEnabled"`
	WebListenAddr      string  `json:"webListenAddr"`
	HasAuthToken       bool    `json:"hasAuthToken"`
	NoPINLocal         bool    `json:"noPinLocal"`
	NoPINTailscale     bool    `json:"noPinTailscale"`
	NotifyEnabled      bool    `json:"notifyEnabled"`
	NotifyTopic        string  `json:"notifyTopic"`
	NotifyServer       string  `json:"notifyServer"` // read-only
	NewAuthToken       string  `json:"newAuthToken,omitempty"`
	ClearAuthToken     bool    `json:"clearAuthToken,omitempty"`
}

// ConfigToDTO converts a types.Config into a safe JSON DTO (omitting the raw AuthToken).
func ConfigToDTO(cfg types.Config) ConfigDTO {
	if cfg.QualityPreset == "" {
		cfg.QualityPreset = "balanced" // what an unset preset stands for
	}
	return ConfigDTO{
		VideoEncoder:       cfg.VideoEncoder,
		QualityPreset:      cfg.QualityPreset,
		AV1FilmGrain:       cfg.AV1FilmGrain,
		MaxParallelJobs:    cfg.MaxParallelJobs,
		MaxEncodesPerGPU:   cfg.MaxEncodesPerGPU,
		VerifyQuality:      cfg.VerifyQuality,
		TargetVMAF:         cfg.TargetVMAF,
		MinVMAF:            cfg.MinVMAF,
		ExpressSetup:       cfg.ExpressSetup,
		DefaultOutputDrive: cfg.DefaultOutputDrive,
		BypassByDefault:    cfg.BypassByDefault,
		ForceHevcByDefault: cfg.ForceHevcByDefault,
		ForceAV1ByDefault:  cfg.ForceAV1ByDefault,
		UsePartialHash:     cfg.UsePartialHash,
		DisableHWDecode:    cfg.DisableHWDecode,
		ActivityMode:       cfg.Activity.Mode,
		IdleMinutes:        cfg.Activity.IdleMinutes,
		WebEnabled:         cfg.Web.Enabled,
		WebListenAddr:      cfg.Web.ListenAddr,
		HasAuthToken:       cfg.Web.AuthToken != "",
		NoPINLocal:         cfg.Web.NoPINLocal,
		NoPINTailscale:     cfg.Web.NoPINTailscale,
		NotifyEnabled:      cfg.Notify.Enabled,
		NotifyTopic:        cfg.Notify.Topic,
		NotifyServer:       notify.Server(cfg.Notify),
	}
}

// ServerConfig configures the embedded Web UI HTTP/SSE server.
type ServerConfig struct {
	ListenAddr      string
	AuthToken       string
	Hub             *Hub
	StoreProvider   func() (database.Store, func(), error)
	DrivesProvider  func() []DriveEntry
	VideoExtensions []string
	OnControl       func(action string) error
	// OnStartRun starts req, or queues it behind the active run and returns the
	// queued batch.
	OnStartRun         func(req StartRunRequest) (*QueuedBatch, error)
	OnRemoveQueueItems func(fileNums []int)
	OnActivityConfig   func(mode string, idleMinutes int) (activity.Status, error)
	OnGetConfig        func() (types.Config, error)
	OnSaveConfig       func(dto ConfigDTO) (types.Config, bool, error)
	OnSetLanguage      func(lang string) error
	OnRunAdvisor       func(ctx context.Context) (*AdvisorReport, error)
	// OnCheckCopy returns what is wrong with a converted copy, or "". Without
	// it, the page of the originals is unavailable.
	OnCheckCopy func(ctx context.Context, original, copyPath string) string
	Logger      *logrus.Logger
}

// Server hosts the embedded HTTP + SSE remote monitoring and control interface.
type Server struct {
	cfg      ServerConfig
	listener net.Listener
	httpSrv  *http.Server
	extMap   map[string]bool
	limiter  *loginLimiter
	trashMu  sync.Mutex                         // one move to the Recycle Bin at a time
	copying  atomic.Pointer[originals.Progress] // nil when no file is being copied

	closing        chan struct{}              // closed when the server shuts down
	interfaceAddrs func() ([]net.Addr, error) // replaced in tests
}

// NewServer constructs and binds a new Web UI Server on cfg.ListenAddr.
// Call Start() to begin serving requests in the background and Shutdown() to stop cleanly.
func NewServer(cfg ServerConfig) (*Server, error) {
	addr := strings.TrimSpace(cfg.ListenAddr)
	if addr == "" {
		addr = cfgpkg.DefaultWebListenAddr
	}
	cfg.ListenAddr = addr

	extMap := make(map[string]bool, len(cfg.VideoExtensions))
	for _, ext := range cfg.VideoExtensions {
		extMap[strings.ToLower(ext)] = true
	}
	if len(extMap) == 0 {
		for _, ext := range []string{".mp4", ".mkv", ".avi", ".mov", ".wmv", ".m4v", ".ts", ".m2ts", ".webm"} {
			extMap[ext] = true
		}
	}

	ln, err := net.Listen("tcp", addr)
	if err != nil {
		return nil, i18n.Errorf("listen on %s: %w", addr, err)
	}

	s := &Server{
		closing:  make(chan struct{}),
		cfg:      cfg,
		listener: ln,
		extMap:   extMap,
		limiter:  newLoginLimiter(),

		interfaceAddrs: net.InterfaceAddrs,
	}

	mux := http.NewServeMux()
	mux.HandleFunc("/", s.handleIndex)
	for path, a := range assets {
		mux.HandleFunc(path, a.serve)
	}
	mux.HandleFunc("/api/auth/check", s.handleAuthCheck)
	mux.HandleFunc("/api/auth/login", s.handleAuthLogin)
	mux.HandleFunc("/api/auth/logout", s.handleAuthLogout)
	mux.HandleFunc("/api/status", s.requireAuth(s.handleStatus))
	mux.HandleFunc("/api/events", s.requireAuth(s.handleEvents))
	mux.HandleFunc("/api/control", s.requireAuth(s.handleControl))
	mux.HandleFunc("/api/activity", s.requireAuth(s.handleActivity))
	mux.HandleFunc("/api/config", s.requireAuth(s.handleConfig))
	mux.HandleFunc("/api/notify/test", s.requireAuth(s.handleNotifyTest))
	mux.HandleFunc("/api/language", s.requireAuth(s.handleLanguage))
	mux.HandleFunc("/api/advisor/run", s.requireAuth(s.handleAdvisorRun))
	mux.HandleFunc("/api/queue", s.requireAuth(s.handleQueue))
	mux.HandleFunc("/api/queue/notconverted", s.requireAuth(s.handleNotConverted))
	mux.HandleFunc("/api/queue/remove", s.requireAuth(s.handleQueueRemove))
	mux.HandleFunc("/api/runs/start", s.requireAuth(s.handleStartRun))
	mux.HandleFunc("/api/runs/check", s.requireAuth(s.handleCheckRun))
	mux.HandleFunc("/api/runs", s.requireAuth(s.handleRuns))
	mux.HandleFunc("/api/runs/", s.requireAuth(s.handleRunFiles))
	mux.HandleFunc("/api/dashboard", s.requireAuth(s.handleDashboard))
	mux.HandleFunc("/api/originals", s.requireAuth(s.handleOriginals))
	mux.HandleFunc("/api/originals/progress", s.requireAuth(s.handleOriginalsProgress))
	mux.HandleFunc("/api/originals/trash", s.requireAuth(s.requireOwner(s.handleOriginalsTrash)))
	mux.HandleFunc("/api/duplicates", s.requireAuth(s.handleDuplicates))
	mux.HandleFunc("/api/duplicates/trash", s.requireAuth(s.requireOwner(s.handleDuplicatesTrash)))
	mux.HandleFunc("/api/fs/drives", s.requireAuth(s.handleDrives))
	mux.HandleFunc("/api/fs/list", s.requireAuth(s.handleFSList))

	s.httpSrv = &http.Server{
		Handler:           s.securityHeaders(s.checkHost(http.NewCrossOriginProtection().Handler(s.timingMiddleware(gzipMiddleware(mux))))),
		ReadHeaderTimeout: 10 * time.Second,
	}
	s.httpSrv.RegisterOnShutdown(sync.OnceFunc(func() { close(s.closing) }))

	if cfg.Hub != nil {
		cfg.Hub.SetHooks(cfg.OnControl != nil, cfg.OnStartRun != nil)
	}

	return s, nil
}

// Start begins serving HTTP requests in a background goroutine.
func (s *Server) Start() {
	go func() {
		err := s.httpSrv.Serve(s.listener)
		if err != nil && !errors.Is(err, http.ErrServerClosed) && s.cfg.Logger != nil {
			s.cfg.Logger.Warnf("Web server stopped with error: %v", err)
		}
	}()
}

// Shutdown gracefully stops the HTTP server and closes active connections.
func (s *Server) Shutdown(ctx context.Context) error {
	return s.httpSrv.Shutdown(ctx)
}

// Addr returns the bound TCP address (useful when ListenAddr used port :0 in tests).
func (s *Server) Addr() string {
	return s.listener.Addr().String()
}

// DisplayURLs returns human-friendly HTTP URLs (preferring LAN IPv4 addresses when
// bound to 0.0.0.0 / ::) suitable for displaying in the TUI header and logs.
func (s *Server) DisplayURLs() []string {
	host, port, err := net.SplitHostPort(s.listener.Addr().String())
	if err != nil {
		return []string{"http://" + s.listener.Addr().String()}
	}
	if host != "" && host != "0.0.0.0" && host != "::" && host != "[::]" {
		return []string{fmt.Sprintf("http://%s:%s", host, port)}
	}

	var urls []string
	ifaces, _ := net.Interfaces()
	for _, iface := range ifaces {
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		nameLower := strings.ToLower(iface.Name)
		if strings.Contains(nameLower, "vethernet") || strings.Contains(nameLower, "wsl") || strings.Contains(nameLower, "docker") {
			continue
		}
		addrs, _ := iface.Addrs()
		for _, a := range addrs {
			ipNet, ok := a.(*net.IPNet)
			if !ok {
				continue
			}
			ip4 := ipNet.IP.To4()
			if ip4 == nil || ip4.IsLoopback() || ip4.IsLinkLocalUnicast() {
				continue
			}
			urls = append(urls, fmt.Sprintf("http://%s:%s", ip4.String(), port))
		}
	}
	urls = append(urls, fmt.Sprintf("http://localhost:%s", port))
	return urls
}

// PrimaryURL returns the primary LAN (or localhost) URL for compact TUI display.
func (s *Server) PrimaryURL() string {
	urls := s.DisplayURLs()
	if len(urls) > 0 {
		return urls[0]
	}
	return "http://" + s.Addr()
}

// ── Middleware & Auth ────────────────────────────────────────────────────────

func (s *Server) securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("X-Frame-Options", "SAMEORIGIN")
		next.ServeHTTP(w, r)
	})
}

func (s *Server) requireAuth(next http.HandlerFunc) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if !s.isAuthenticated(r) {
			s.refuseUnauthenticated(w, r, i18n.T("Enter the PIN of Reforge to continue."))
			return
		}
		next(w, r)
	}
}

func (s *Server) handleAuthCheck(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]bool{
		"authRequired":  s.cfg.AuthToken != "",
		"authenticated": s.isAuthenticated(r),
	})
}

func (s *Server) handleAuthLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, mismatch("POST required"))
		return
	}
	var body struct {
		Token string `json:"token"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		writeJSONError(w, http.StatusBadRequest, mismatch("invalid JSON"))
		return
	}
	if s.cfg.AuthToken != "" && (s.limiter.locked(clientIP(r)) || !s.tokenMatches(r, body.Token)) {
		s.refuseUnauthenticated(w, r, i18n.T("This PIN is not the right one."))
		return
	}
	isHTTPS := r.TLS != nil || strings.EqualFold(r.Header.Get("X-Forwarded-Proto"), "https")
	http.SetCookie(w, &http.Cookie{
		Name:     authCookieName,
		Value:    body.Token,
		Path:     "/",
		HttpOnly: true,
		Secure:   isHTTPS,
		SameSite: http.SameSiteLaxMode,
		MaxAge:   30 * 24 * 3600,
	})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleAuthLogout(w http.ResponseWriter, r *http.Request) {
	http.SetCookie(w, &http.Cookie{
		Name:     authCookieName,
		Value:    "",
		Path:     "/",
		HttpOnly: true,
		MaxAge:   -1,
	})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// ── Handlers ─────────────────────────────────────────────────────────────────

func (s *Server) handleIndex(w http.ResponseWriter, r *http.Request) {
	if r.URL.Path != "/" && r.URL.Path != "/index.html" {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache")
	_, _ = w.Write([]byte(strings.Replace(webUIHTML, `<html lang="fr">`, `<html lang="`+i18n.Current()+`">`, 1)))
}

func (s *Server) handleStatus(w http.ResponseWriter, r *http.Request) {
	if s.cfg.Hub == nil {
		writeJSON(w, http.StatusOK, Snapshot{State: StateIdle})
		return
	}
	writeJSON(w, http.StatusOK, s.cfg.Hub.Snapshot())
}

func (s *Server) handleEvents(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeJSONError(w, http.StatusInternalServerError, mismatch("streaming unsupported"))
		return
	}

	// Explicit headers to disable buffering on Nginx / Nginx Proxy Manager / Caddy / Traefik / Cloudflare.
	w.Header().Set("Content-Type", "text/event-stream; charset=utf-8")
	w.Header().Set("Cache-Control", "no-cache, no-transform")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	if s.cfg.Logger != nil {
		s.cfg.Logger.Debugf("WEB SSE connected: remote=%s", r.RemoteAddr)
	}
	sseStart := time.Now()
	var sseEvents int64
	defer func() {
		if s.cfg.Logger != nil {
			s.cfg.Logger.Debugf("WEB SSE disconnected: remote=%s duration=%v events=%d", r.RemoteAddr, time.Since(sseStart).Round(time.Millisecond), sseEvents)
		}
	}()

	sendSnapshot := func() error {
		t0 := time.Now()
		var snap Snapshot
		if s.cfg.Hub != nil {
			snap = s.cfg.Hub.Snapshot()
		} else {
			snap = Snapshot{State: StateIdle}
		}
		b, err := json.Marshal(snap)
		if err != nil {
			return err
		}
		if _, err := fmt.Fprintf(w, "event: status\ndata: %s\n\n", b); err != nil {
			return err
		}
		flusher.Flush()
		sseEvents++
		if d := time.Since(t0); d >= 250*time.Millisecond && s.cfg.Logger != nil {
			s.cfg.Logger.Warnf("WEB SSE SLOW snapshot: %d bytes in %v (remote=%s)", len(b), d.Round(time.Millisecond), r.RemoteAddr)
		}
		return nil
	}

	if err := sendSnapshot(); err != nil {
		return
	}

	var (
		subCh <-chan struct{}
		unsub = func() {}
	)
	if s.cfg.Hub != nil {
		subCh, unsub = s.cfg.Hub.Subscribe()
	}
	defer unsub()

	ticker := time.NewTicker(1 * time.Second)
	defer ticker.Stop()

	keepAlive := time.NewTicker(15 * time.Second)
	defer keepAlive.Stop()

	dirty := false
	lastPush := time.Now()

	for {
		select {
		case <-r.Context().Done():
			return
		case <-s.closing: // an open page must not hold up the exit
			return
		case <-subCh:
			dirty = true
			if time.Since(lastPush) >= 350*time.Millisecond {
				if err := sendSnapshot(); err != nil {
					return
				}
				dirty = false
				lastPush = time.Now()
			}
		case <-ticker.C:
			busy := s.cfg.Hub != nil && s.cfg.Hub.IsBusy()
			if dirty || busy {
				if err := sendSnapshot(); err != nil {
					return
				}
				dirty = false
				lastPush = time.Now()
			}
		case <-keepAlive.C:
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

func (s *Server) handleControl(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, mismatch("POST required"))
		return
	}
	if s.cfg.OnControl == nil {
		writeJSONError(w, http.StatusConflict, i18n.T("No conversion is running any more."))
		return
	}
	var req struct {
		Action string `json:"action"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, mismatch("invalid JSON"))
		return
	}
	switch req.Action {
	case "pause", "resume", "toggle_pause", "stop_after_current", "stop_now":
	default:
		writeJSONError(w, http.StatusBadRequest, mismatch("unknown action "+req.Action))
		return
	}
	if err := s.cfg.OnControl(req.Action); err != nil {
		writeJSONError(w, http.StatusConflict, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleActivity(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		if s.cfg.Hub == nil {
			writeJSON(w, http.StatusOK, activity.Status{Mode: activity.ModeEco, IdleMinutes: 3, Effective: "full"})
			return
		}
		writeJSON(w, http.StatusOK, s.cfg.Hub.Snapshot().Activity)
		return
	}
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, mismatch("GET or POST required"))
		return
	}
	if s.cfg.OnActivityConfig == nil {
		writeJSONError(w, http.StatusConflict, i18n.T("This page cannot do that while Reforge runs in the terminal. Use the Reforge window on the PC."))
		return
	}
	var body struct {
		Mode        string `json:"mode"`
		IdleMinutes int    `json:"idleMinutes"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		writeJSONError(w, http.StatusBadRequest, mismatch("invalid JSON"))
		return
	}
	if !activity.ValidMode(body.Mode) {
		writeJSONError(w, http.StatusBadRequest, mismatch("invalid activity mode (expected eco, pause, or off)"))
		return
	}
	if body.IdleMinutes < 0 || body.IdleMinutes > 120 {
		writeJSONError(w, http.StatusBadRequest, i18n.T("The number of minutes must be between 1 and 120. Nothing was saved."))
		return
	}
	st, err := s.cfg.OnActivityConfig(body.Mode, body.IdleMinutes)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, problem(err))
		return
	}
	writeJSON(w, http.StatusOK, st)
}

// handleLanguage changes the display language of the program: the web pages, the
// messages of the server and the terminal.
func (s *Server) handleLanguage(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, mismatch("POST required"))
		return
	}
	var req struct {
		Language string `json:"language"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, mismatch("invalid JSON"))
		return
	}
	lang := i18n.Normalize(req.Language)
	if lang == "" {
		writeJSONError(w, http.StatusBadRequest, mismatch("unknown language "+req.Language))
		return
	}
	if s.cfg.OnSetLanguage == nil {
		writeJSONError(w, http.StatusConflict, i18n.T("This page cannot do that while Reforge runs in the terminal. Use the Reforge window on the PC."))
		return
	}
	if err := s.cfg.OnSetLanguage(lang); err != nil {
		writeJSONError(w, http.StatusInternalServerError, problem(err))
		return
	}
	s.cfg.Hub.notifySubscribers()
	writeJSON(w, http.StatusOK, map[string]string{"language": lang})
}

func (s *Server) handleConfig(w http.ResponseWriter, r *http.Request) {
	if r.Method == http.MethodGet {
		if s.cfg.OnGetConfig == nil {
			writeJSONError(w, http.StatusConflict, i18n.T("This page cannot do that while Reforge runs in the terminal. Use the Reforge window on the PC."))
			return
		}
		cfg, err := s.cfg.OnGetConfig()
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, problem(err))
			return
		}
		writeJSON(w, http.StatusOK, ConfigToDTO(cfg))
		return
	}
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, mismatch("GET or POST required"))
		return
	}
	if s.cfg.OnSaveConfig == nil {
		writeJSONError(w, http.StatusConflict, i18n.T("This page cannot do that while Reforge runs in the terminal. Use the Reforge window on the PC."))
		return
	}
	var dto ConfigDTO
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 16384)).Decode(&dto); err != nil {
		writeJSONError(w, http.StatusBadRequest, mismatch(err.Error()))
		return
	}
	// Otherwise a visitor who was let in without the PIN could replace it.
	if (dto.NewAuthToken != "" || dto.ClearAuthToken) && !s.isOwner(r) {
		s.refuseUnauthenticated(w, r, i18n.T("Enter the PIN of Reforge to do this."))
		return
	}
	if err := cfgpkg.ValidateEncoder(dto.VideoEncoder); err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	if dto.QualityPreset != "" {
		valid := false
		for _, p := range cfgpkg.ValidQualityPresets() {
			if strings.EqualFold(dto.QualityPreset, p) {
				dto.QualityPreset = p
				valid = true
				break
			}
		}
		if !valid {
			writeJSONError(w, http.StatusBadRequest, mismatch("unknown preset "+dto.QualityPreset))
			return
		}
	}
	if !activity.ValidMode(dto.ActivityMode) {
		writeJSONError(w, http.StatusBadRequest, mismatch("invalid activity mode (expected eco, pause, or off)"))
		return
	}
	if dto.IdleMinutes < 1 || dto.IdleMinutes > 120 {
		writeJSONError(w, http.StatusBadRequest, i18n.T("The number of minutes must be between 1 and 120. Nothing was saved."))
		return
	}
	if dto.TargetVMAF < 70 || dto.TargetVMAF > 99.5 {
		writeJSONError(w, http.StatusBadRequest, i18n.T("The quality to reach must be between 70 and 99.5. Nothing was saved."))
		return
	}
	if dto.MinVMAF < 60 || dto.MinVMAF > 99 {
		writeJSONError(w, http.StatusBadRequest, i18n.T("The minimum quality must be between 60 and 99. Nothing was saved."))
		return
	}
	if dto.AV1FilmGrain < 0 || dto.AV1FilmGrain > 50 {
		writeJSONError(w, http.StatusBadRequest, i18n.T("The film grain must be between 0 and 50. Nothing was saved."))
		return
	}
	if dto.MaxParallelJobs < 0 || dto.MaxParallelJobs > 8 {
		writeJSONError(w, http.StatusBadRequest, i18n.T("The number of files at once must be between 0 and 8. Nothing was saved."))
		return
	}
	dto.NotifyTopic = strings.TrimSpace(dto.NotifyTopic)
	if (dto.NotifyEnabled || dto.NotifyTopic != "") && !notify.ValidTopic(dto.NotifyTopic) {
		writeJSONError(w, http.StatusBadRequest, notify.ErrTopic().Error())
		return
	}

	updated, restartReq, err := s.cfg.OnSaveConfig(dto)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, problem(err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"ok":              true,
		"restartRequired": restartReq,
		"config":          ConfigToDTO(updated),
	})
}

// handleNotifyTest sends a test message to the channel shown on the page, which
// may not be saved yet.
func (s *Server) handleNotifyTest(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, mismatch("POST required"))
		return
	}
	if s.cfg.OnGetConfig == nil {
		writeJSONError(w, http.StatusConflict, i18n.T("This page cannot do that while Reforge runs in the terminal. Use the Reforge window on the PC."))
		return
	}
	var req struct {
		Topic string `json:"topic"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 1024)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, mismatch(err.Error()))
		return
	}
	cfg, err := s.cfg.OnGetConfig()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, problem(err))
		return
	}
	cfg.Notify.Topic = strings.TrimSpace(req.Topic)
	if err := notify.SendTest(r.Context(), cfg.Notify); err != nil {
		writeJSONError(w, http.StatusBadGateway, i18n.T("The test message was not sent: %s. Check that this PC is connected to the internet.", fileutil.Reason(err)))
		return
	}
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

func (s *Server) handleAdvisorRun(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, mismatch("POST required"))
		return
	}
	if s.cfg.OnRunAdvisor == nil {
		writeJSONError(w, http.StatusConflict, i18n.T("This page cannot do that while Reforge runs in the terminal. Use the Reforge window on the PC."))
		return
	}
	report, err := s.cfg.OnRunAdvisor(r.Context())
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, problem(err))
		return
	}
	writeJSON(w, http.StatusOK, report)
}

func (s *Server) handleQueue(w http.ResponseWriter, _ *http.Request) {
	if s.cfg.Hub == nil {
		writeJSON(w, http.StatusOK, map[string]interface{}{
			"files":   []QueueFileItem{},
			"batches": []QueuedBatch{},
		})
		return
	}
	snap := s.cfg.Hub.Snapshot()
	writeJSON(w, http.StatusOK, map[string]interface{}{
		"files":   s.cfg.Hub.AllWaitingFiles(),
		"batches": snap.QueuedBatches,
	})
}

func (s *Server) handleNotConverted(w http.ResponseWriter, _ *http.Request) {
	groups := []FileGroup{}
	if s.cfg.Hub != nil {
		groups = s.cfg.Hub.NotConverted()
	}
	writeJSON(w, http.StatusOK, groups)
}

func (s *Server) handleQueueRemove(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, mismatch("POST required"))
		return
	}
	var body struct {
		ID      uint64  `json:"id"`
		FileNum int     `json:"fileNum"`
		Folder  *string `json:"folder"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&body); err != nil {
		writeJSONError(w, http.StatusBadRequest, mismatch("invalid JSON payload"))
		return
	}
	if s.cfg.Hub == nil {
		writeJSONError(w, http.StatusNotFound, i18n.T("This page cannot do that while Reforge runs in the terminal. Use the Reforge window on the PC."))
		return
	}

	if body.ID > 0 {
		if !s.cfg.Hub.RemoveQueuedBatch(body.ID) {
			writeJSONError(w, http.StatusNotFound, i18n.T("It is no longer waiting: its conversion has started, or it was already removed."))
			return
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true, "removed": 1})
		return
	}

	if body.FileNum > 0 {
		removed := s.cfg.Hub.RemoveQueueFile(body.FileNum)
		if len(removed) == 0 {
			writeJSONError(w, http.StatusNotFound, i18n.T("It is no longer waiting: its conversion has started, or it was already removed."))
			return
		}
		if s.cfg.OnRemoveQueueItems != nil {
			s.cfg.OnRemoveQueueItems(removed)
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true, "removed": len(removed)})
		return
	}

	if body.Folder != nil {
		removed := s.cfg.Hub.RemoveQueueFolder(*body.Folder)
		if len(removed) == 0 {
			writeJSONError(w, http.StatusNotFound, i18n.T("It is no longer waiting: its conversion has started, or it was already removed."))
			return
		}
		if s.cfg.OnRemoveQueueItems != nil {
			s.cfg.OnRemoveQueueItems(removed)
		}
		writeJSON(w, http.StatusOK, map[string]interface{}{"ok": true, "removed": len(removed)})
		return
	}

	writeJSONError(w, http.StatusBadRequest, mismatch("valid batch id, fileNum, or folder required"))
}

func (s *Server) handleStartRun(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, mismatch("POST required"))
		return
	}
	if s.cfg.OnStartRun == nil {
		writeJSONError(w, http.StatusConflict, i18n.T("This page cannot do that while Reforge runs in the terminal. Use the Reforge window on the PC."))
		return
	}
	var req StartRunRequest
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, mismatch(err.Error()))
		return
	}
	if len(req.Paths) == 0 {
		writeJSONError(w, http.StatusBadRequest, i18n.T("Choose at least one folder or video first."))
		return
	}
	for _, p := range req.Paths {
		if _, err := os.Stat(p); err != nil {
			writeJSONError(w, http.StatusBadRequest, i18n.T("Reforge cannot open %s: %s. Nothing was started. Choose the folder or the video again.", p, fileutil.Reason(err)))
			return
		}
	}
	queued, err := s.cfg.OnStartRun(req)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, err.Error())
		return
	}
	resp := map[string]interface{}{"ok": true, "queued": queued != nil}
	if queued != nil {
		resp["batchId"] = queued.ID
	}
	writeJSON(w, http.StatusAccepted, resp)
}

func (s *Server) withStore(w http.ResponseWriter, r *http.Request, fn func(store database.Store)) {
	if s.cfg.StoreProvider == nil {
		writeJSONError(w, http.StatusServiceUnavailable, i18n.T("Reforge cannot open its history. Your videos are not affected. Close any other Reforge, then start it again."))
		return
	}
	tOpen := time.Now()
	store, cleanup, err := s.cfg.StoreProvider()
	openDur := time.Since(tOpen)
	if err != nil || store == nil {
		msg := i18n.T("Reforge cannot open its history. Your videos are not affected. Close any other Reforge, then start it again.")
		if err != nil {
			msg = historyProblem(err)
		}
		writeJSONError(w, http.StatusServiceUnavailable, msg)
		return
	}
	if cleanup != nil {
		defer cleanup()
	}
	tQuery := time.Now()
	fn(store)
	queryDur := time.Since(tQuery)
	if s.cfg.Logger != nil && (openDur >= 100*time.Millisecond || queryDur >= 250*time.Millisecond) {
		s.cfg.Logger.Warnf("WEB DB SLOW (%s): open=%v query=%v", r.URL.Path, openDur.Round(time.Millisecond), queryDur.Round(time.Millisecond))
	}
}

func (s *Server) handleRuns(w http.ResponseWriter, r *http.Request) {
	limit := 50
	if q := r.URL.Query().Get("limit"); q != "" {
		if n, err := strconv.Atoi(q); err == nil && n > 0 && n <= 500 {
			limit = n
		}
	}
	s.withStore(w, r, func(store database.Store) {
		runs, err := store.GetRuns(r.Context(), limit)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, problem(err))
			return
		}
		if runs == nil {
			runs = []database.RunSummary{}
		}
		writeJSON(w, http.StatusOK, runs)
	})
}

func (s *Server) handleRunFiles(w http.ResponseWriter, r *http.Request) {
	// Path format: /api/runs/{id}/files or /api/runs/{id}/concurrency
	rest := strings.TrimPrefix(r.URL.Path, "/api/runs/")
	parts := strings.Split(strings.Trim(rest, "/"), "/")
	if len(parts) < 1 {
		http.NotFound(w, r)
		return
	}
	runID, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || runID <= 0 {
		writeJSONError(w, http.StatusBadRequest, mismatch("invalid run ID"))
		return
	}
	if len(parts) >= 2 && parts[1] == "concurrency" {
		s.withStore(w, r, func(store database.Store) {
			samples, err := store.GetRunConcurrency(r.Context(), runID)
			if err != nil {
				writeJSONError(w, http.StatusInternalServerError, problem(err))
				return
			}
			if samples == nil {
				samples = []database.ConcurrencySample{}
			}
			writeJSON(w, http.StatusOK, samples)
		})
		return
	}
	s.withStore(w, r, func(store database.Store) {
		files, err := store.GetRunFiles(r.Context(), runID)
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, problem(err))
			return
		}
		out := make([]explainedFile, len(files))
		for i, file := range files {
			out[i] = explainedFile{file, outcome.Label(file.Error), outcome.Help(file.Error)}
			if file.Error == "" {
				out[i].Label = outcome.Label(file.Note)
				if file.Note == "low_quality" || file.Note == "dolby_vision" { // the label says it all for the others
					out[i].Help = outcome.Help(file.Note)
				}
			}
		}
		writeJSON(w, http.StatusOK, out)
	})
}

// explainedFile adds to a file why it was not converted, in the language of the page.
type explainedFile struct {
	database.RunFileRecord
	Label string
	Help  string
}

func (s *Server) handleDashboard(w http.ResponseWriter, r *http.Request) {
	s.withStore(w, r, func(store database.Store) {
		data, err := dashboard.CollectData(r.Context(), store, r.URL.Query().Get("drive"))
		if err != nil {
			writeJSONError(w, http.StatusInternalServerError, problem(err))
			return
		}
		writeJSON(w, http.StatusOK, data)
	})
}

// handleCheckRun counts the videos in the chosen folders that were converted to
// HEVC earlier. A run to AV1 converts them again, which the page tells.
func (s *Server) handleCheckRun(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		writeJSONError(w, http.StatusMethodNotAllowed, mismatch("POST required"))
		return
	}
	var req struct {
		Paths []string `json:"paths"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 65536)).Decode(&req); err != nil {
		writeJSONError(w, http.StatusBadRequest, mismatch("invalid JSON"))
		return
	}
	store, done, err := s.cfg.StoreProvider()
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, problem(err))
		return
	}
	if done != nil {
		defer done()
	}
	n, err := database.CountKeptHEVC(r.Context(), store, req.Paths)
	if err != nil {
		writeJSONError(w, http.StatusInternalServerError, problem(err))
		return
	}
	writeJSON(w, http.StatusOK, map[string]int{"hevcDone": n})
}

func (s *Server) handleDrives(w http.ResponseWriter, _ *http.Request) {
	var drives []DriveEntry
	if s.cfg.DrivesProvider != nil {
		drives = s.cfg.DrivesProvider()
	}
	if drives == nil {
		drives = []DriveEntry{}
	}
	writeJSON(w, http.StatusOK, drives)
}

func (s *Server) handleFSList(w http.ResponseWriter, r *http.Request) {
	rawPath := strings.TrimSpace(r.URL.Query().Get("path"))
	if rawPath == "" {
		writeJSONError(w, http.StatusBadRequest, mismatch("path query parameter required"))
		return
	}
	clean := filepath.Clean(rawPath)
	if runtime.GOOS == "windows" && len(clean) == 2 && clean[1] == ':' {
		clean += `\`
	}
	if !filepath.IsAbs(clean) {
		writeJSONError(w, http.StatusBadRequest, mismatch("absolute path required"))
		return
	}

	entries, err := os.ReadDir(clean)
	if err != nil {
		writeJSONError(w, http.StatusBadRequest, i18n.T("Reforge cannot open this folder: %s.", fileutil.Reason(err)))
		return
	}

	var (
		subdirs    []DirChild
		videoCount int
		videoBytes int64
	)
	for _, e := range entries {
		name := e.Name()
		if strings.HasPrefix(name, ".") {
			continue
		}
		upper := strings.ToUpper(name)
		if upper == "$RECYCLE.BIN" || upper == "SYSTEM VOLUME INFORMATION" || strings.EqualFold(name, converter.OutputDirName) {
			continue
		}
		if e.IsDir() {
			subdirs = append(subdirs, DirChild{
				Name: name,
				Path: filepath.Join(clean, name),
			})
			continue
		}
		if s.extMap[strings.ToLower(filepath.Ext(name))] {
			videoCount++
			if info, err := e.Info(); err == nil {
				videoBytes += info.Size()
			}
		}
	}

	sort.Slice(subdirs, func(i, j int) bool {
		return strings.ToLower(subdirs[i].Name) < strings.ToLower(subdirs[j].Name)
	})
	if subdirs == nil {
		subdirs = []DirChild{}
	}

	parent := filepath.Dir(clean)
	if parent == clean {
		parent = ""
	}

	writeJSON(w, http.StatusOK, DirListing{
		Path:             clean,
		Parent:           parent,
		Subdirs:          subdirs,
		DirectVideoFiles: videoCount,
		DirectVideoBytes: videoBytes,
	})
}

func writeJSON(w http.ResponseWriter, status int, v interface{}) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(v)
}

// mismatch is the message for a request that the page of this version never sends.
func mismatch(technical string) string {
	return i18n.T("This page does not match the Reforge that is running. Reload the page. If it happens again, restart Reforge. Technical detail: %s", technical)
}

// problem is the message for an error that the user did not cause.
func problem(err error) string {
	return i18n.T("Reforge could not do this: %s. Your videos are not affected. Try again, and restart Reforge if it happens again.", fileutil.Reason(err))
}

func historyProblem(err error) string {
	return i18n.T("Reforge cannot open its history: %s. Your videos are not affected. Close any other Reforge, then start it again.", fileutil.Reason(err))
}

func writeJSONError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

type gzipResponseWriter struct {
	http.ResponseWriter
	Writer io.Writer
}

func (g *gzipResponseWriter) Write(b []byte) (int, error) {
	return g.Writer.Write(b)
}

type statusResponseWriter struct {
	http.ResponseWriter
	status int
	bytes  int
}

func (w *statusResponseWriter) WriteHeader(code int) {
	w.status = code
	w.ResponseWriter.WriteHeader(code)
}

func (w *statusResponseWriter) Write(b []byte) (int, error) {
	if w.status == 0 {
		w.status = http.StatusOK
	}
	n, err := w.ResponseWriter.Write(b)
	w.bytes += n
	return n, err
}

func (w *statusResponseWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (s *Server) timingMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/events" {
			next.ServeHTTP(w, r)
			return
		}
		start := time.Now()
		sw := &statusResponseWriter{ResponseWriter: w, status: http.StatusOK}
		next.ServeHTTP(sw, r)
		dur := time.Since(start)
		if s.cfg.Logger == nil {
			return
		}
		if dur >= 250*time.Millisecond {
			s.cfg.Logger.Warnf("WEB SLOW: %s %s -> %d (%d B) in %v [remote=%s]",
				r.Method, r.URL.Path, sw.status, sw.bytes, dur.Round(time.Millisecond), r.RemoteAddr)
		} else {
			s.cfg.Logger.Debugf("WEB HTTP: %s %s -> %d (%d B) in %v",
				r.Method, r.URL.Path, sw.status, sw.bytes, dur.Round(time.Millisecond))
		}
	})
}

func gzipMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, asset := assets[r.URL.Path] // already compressed, or tiny
		if r.URL.Path == "/api/events" || asset || !strings.Contains(r.Header.Get("Accept-Encoding"), "gzip") {
			next.ServeHTTP(w, r)
			return
		}
		w.Header().Set("Content-Encoding", "gzip")
		w.Header().Add("Vary", "Accept-Encoding")
		gz := gzip.NewWriter(w)
		defer gz.Close()
		next.ServeHTTP(&gzipResponseWriter{ResponseWriter: w, Writer: gz}, r)
	})
}
