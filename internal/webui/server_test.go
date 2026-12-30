package webui_test

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/sirupsen/logrus"

	"github.com/ydakilux/reforge/internal/database"
	"github.com/ydakilux/reforge/internal/tui"
	"github.com/ydakilux/reforge/internal/types"
	"github.com/ydakilux/reforge/internal/webui"
)

func quietLogger() *logrus.Logger {
	l := logrus.New()
	l.SetOutput(io.Discard)
	return l
}

func TestServer_StatusSSEControlAndAuth(t *testing.T) {
	tmp := t.TempDir()
	vidDir := filepath.Join(tmp, "Movies")
	if err := os.MkdirAll(vidDir, 0755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(vidDir, "clip.mkv"), []byte("123456"), 0644); err != nil {
		t.Fatal(err)
	}

	store, err := database.NewSQLiteStore(filepath.Join(tmp, "test.db"), quietLogger())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	hub := webui.NewHub("0.11.0", "serve")
	stats := &types.Stats{TouchedDrives: map[string]bool{}}
	hub.BeginRun(webui.RunMeta{
		Encoder:       "libsvtav1",
		CodecFamily:   "av1",
		QualityPreset: "auto_vmaf",
		FilmGrain:     6,
		ParallelJobs:  1,
	}, stats)

	var lastAction atomic.Value
	var startedPaths atomic.Value

	srv, err := webui.NewServer(webui.ServerConfig{
		ListenAddr: "127.0.0.1:0",
		AuthToken:  "1234",
		Hub:        hub,
		StoreProvider: func() (database.Store, func(), error) {
			return store, nil, nil
		},
		DrivesProvider: func() []webui.DriveEntry {
			return []webui.DriveEntry{{Root: tmp, Label: tmp, FreeBytes: 1024 * 1024}}
		},
		VideoExtensions: []string{".mkv", ".mp4"},
		OnControl: func(action string) error {
			lastAction.Store(action)
			if action == "toggle_pause" || action == "pause" {
				hub.OnControlState(true, tui.StopKindNone)
			}
			return nil
		},
		OnStartRun: func(req webui.StartRunRequest) (*webui.QueuedBatch, error) {
			startedPaths.Store(req.Paths)
			return nil, nil
		},
		Logger: quietLogger(),
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	srv.Start()
	defer srv.Shutdown(context.Background())

	baseURL := "http://" + srv.Addr()
	client := &http.Client{Timeout: 5 * time.Second}

	// 1. Unauthenticated request to /api/status must return 401.
	resp, err := client.Get(baseURL + "/api/status")
	if err != nil {
		t.Fatalf("GET /api/status: %v", err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusUnauthorized {
		t.Fatalf("unauthenticated status = %d, want 401", resp.StatusCode)
	}

	// 1b. Favicon endpoints must be public (no auth) and return valid PNG bytes.
	for _, path := range []string{"/favicon.png", "/favicon.ico"} {
		favResp, err := client.Get(baseURL + path)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		body, _ := io.ReadAll(favResp.Body)
		favResp.Body.Close()
		if favResp.StatusCode != http.StatusOK {
			t.Fatalf("GET %s status = %d, want 200", path, favResp.StatusCode)
		}
		if ct := favResp.Header.Get("Content-Type"); ct != "image/png" {
			t.Fatalf("GET %s Content-Type = %q, want image/png", path, ct)
		}
		if len(body) < 8 || string(body[:4]) != "\x89PNG" {
			t.Fatalf("GET %s body does not start with PNG signature (len=%d)", path, len(body))
		}
	}

	// 2. Login with wrong PIN fails; login with right PIN sets cookie.
	badLogin, _ := client.Post(baseURL+"/api/auth/login", "application/json", strings.NewReader(`{"token":"9999"}`))
	badLogin.Body.Close()
	if badLogin.StatusCode != http.StatusUnauthorized {
		t.Fatalf("bad login status = %d, want 401", badLogin.StatusCode)
	}

	goodLogin, err := client.Post(baseURL+"/api/auth/login", "application/json", strings.NewReader(`{"token":"1234"}`))
	if err != nil {
		t.Fatalf("POST /api/auth/login: %v", err)
	}
	cookies := goodLogin.Cookies()
	goodLogin.Body.Close()
	if goodLogin.StatusCode != http.StatusOK || len(cookies) == 0 {
		t.Fatalf("good login status=%d cookies=%d, want 200 and cookie", goodLogin.StatusCode, len(cookies))
	}

	authedGet := func(path string) *http.Response {
		t.Helper()
		req, _ := http.NewRequest(http.MethodGet, baseURL+path, nil)
		req.Header.Set("Authorization", "Bearer 1234")
		r, err := client.Do(req)
		if err != nil {
			t.Fatalf("GET %s: %v", path, err)
		}
		return r
	}

	// 3. Emit file queue + job progress through Hub and read /api/status.
	hub.SetFileQueue([]webui.QueueFileItem{
		{FileNum: 1, Name: "movie.mkv", Folder: "Movies", SizeBytes: 1000},
		{FileNum: 2, Name: "ep2.mkv", Folder: "Movies", SizeBytes: 2000},
		{FileNum: 3, Name: "ep3.mkv", Folder: "Movies", SizeBytes: 3000},
	})
	hub.UpdateFileStatus(2, "ready", "H264", 1080)
	hub.OnJobStart(1, "movie.mkv", 1, 3, 2160, 120)
	hub.OnJobStage(1, "AV1 q=26", false)
	hub.OnJobProgress(1, 42)
	stats.AddConverted(true, 1000, 600)
	stats.AddQualityScore(95.8, 93.4)

	stResp := authedGet("/api/status")
	var snap webui.Snapshot
	if err := json.NewDecoder(stResp.Body).Decode(&snap); err != nil {
		t.Fatalf("decode status: %v", err)
	}
	stResp.Body.Close()
	if len(snap.Jobs) != 1 || snap.Jobs[0].Pct != 42 || snap.Jobs[0].Stage != "AV1 q=26" {
		t.Fatalf("unexpected jobs snapshot: %+v", snap.Jobs)
	}
	if snap.QueueCount != 2 || snap.QueueBytes != 5000 || len(snap.QueueFiles) != 3 {
		t.Fatalf("unexpected file queue: count=%d bytes=%d items=%+v", snap.QueueCount, snap.QueueBytes, snap.QueueFiles)
	}
	if snap.QueueFiles[0].FileNum != 1 || snap.QueueFiles[0].Status != "active" || snap.QueueFiles[0].Pct != 42 {
		t.Fatalf("expected file #1 to be 'active' at 42%%, got %+v", snap.QueueFiles[0])
	}
	if snap.QueueFiles[1].FileNum != 2 || snap.QueueFiles[1].Status != "ready" {
		t.Fatalf("expected file #2 to be 'ready', got %+v", snap.QueueFiles[1])
	}
	if snap.Stats.SavedBytes != 400 || snap.Stats.AvgVMAF < 95.7 {
		t.Fatalf("unexpected live stats: %+v", snap.Stats)
	}

	// 4. Verify SSE stream headers (including X-Accel-Buffering: no for reverse proxies) and initial event.
	sseCtx, cancelSSE := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancelSSE()
	sseReq, _ := http.NewRequestWithContext(sseCtx, http.MethodGet, baseURL+"/api/events?token=1234", nil)
	sseResp, err := http.DefaultClient.Do(sseReq)
	if err != nil {
		t.Fatalf("SSE connect: %v", err)
	}
	if got := sseResp.Header.Get("X-Accel-Buffering"); got != "no" {
		t.Errorf("X-Accel-Buffering = %q, want 'no'", got)
	}
	reader := bufio.NewReader(sseResp.Body)
	line1, _ := reader.ReadString('\n')
	sseResp.Body.Close()
	cancelSSE()
	if !strings.HasPrefix(line1, "event: status") {
		t.Errorf("first SSE line = %q, want 'event: status'", line1)
	}

	// 5. Remote pause control updates Hub state to paused.
	ctrlReq, _ := http.NewRequest(http.MethodPost, baseURL+"/api/control", bytes.NewBufferString(`{"action":"toggle_pause"}`))
	ctrlReq.Header.Set("Authorization", "Bearer 1234")
	ctrlReq.Header.Set("Content-Type", "application/json")
	ctrlResp, err := client.Do(ctrlReq)
	if err != nil {
		t.Fatalf("POST /api/control: %v", err)
	}
	ctrlResp.Body.Close()
	if ctrlResp.StatusCode != http.StatusOK || lastAction.Load() != "toggle_pause" || hub.State() != webui.StatePaused {
		t.Fatalf("control failed: code=%d action=%v state=%s", ctrlResp.StatusCode, lastAction.Load(), hub.State())
	}

	// 6. Browse filesystem & launch a new run once idle.
	fsResp := authedGet("/api/fs/list?path=" + tmp)
	var listing webui.DirListing
	if err := json.NewDecoder(fsResp.Body).Decode(&listing); err != nil {
		t.Fatalf("decode fs/list: %v", err)
	}
	fsResp.Body.Close()
	if len(listing.Subdirs) != 1 || listing.Subdirs[0].Name != "Movies" {
		t.Fatalf("unexpected subdirs: %+v", listing.Subdirs)
	}

	hub.FinishRun(false)
	startBody := `{"paths":["` + strings.ReplaceAll(vidDir, `\`, `\\`) + `"],"encoder":"auto_av1","qualityPreset":"balanced"}`
	startReq, _ := http.NewRequest(http.MethodPost, baseURL+"/api/runs/start", bytes.NewBufferString(startBody))
	startReq.Header.Set("Authorization", "Bearer 1234")
	startReq.Header.Set("Content-Type", "application/json")
	startResp, err := client.Do(startReq)
	if err != nil {
		t.Fatalf("POST /api/runs/start: %v", err)
	}
	startResp.Body.Close()
	if startResp.StatusCode != http.StatusAccepted {
		t.Fatalf("start run status = %d, want 202", startResp.StatusCode)
	}
	gotPaths, _ := startedPaths.Load().([]string)
	if len(gotPaths) != 1 || gotPaths[0] != vidDir {
		t.Fatalf("started paths = %v, want [%s]", gotPaths, vidDir)
	}
}

func TestServer_RemoveQueueFileAndFolder(t *testing.T) {
	hub := webui.NewHub("0.12.5", "serve")
	hub.BeginRun(webui.RunMeta{Encoder: "av1_nvenc", CodecFamily: "av1"}, nil)
	hub.OnConversionStats(4, 10000)
	hub.SetFileQueue([]webui.QueueFileItem{
		{FileNum: 1, Name: "a.mp4", Folder: "FolderA", SizeBytes: 1000, Status: "ready"},
		{FileNum: 2, Name: "b.mp4", Folder: "FolderA", SizeBytes: 2000, Status: "ready"},
		{FileNum: 3, Name: "c.mp4", Folder: "FolderB", SizeBytes: 3000, Status: "pending"},
		{FileNum: 4, Name: "d.mp4", Folder: "FolderB", SizeBytes: 4000, Status: "pending"},
	})
	hub.OnJobStart(1, "a.mp4", 1, 4, 1080, 60)

	var skipped []int
	srv, err := webui.NewServer(webui.ServerConfig{
		ListenAddr: "127.0.0.1:0",
		Hub:        hub,
		OnRemoveQueueItems: func(fileNums []int) {
			skipped = append(skipped, fileNums...)
		},
		Logger: quietLogger(),
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	srv.Start()
	defer srv.Shutdown(context.Background())

	baseURL := "http://" + srv.Addr()
	postRemove := func(body string) *http.Response {
		t.Helper()
		resp, err := http.Post(baseURL+"/api/queue/remove", "application/json", strings.NewReader(body))
		if err != nil {
			t.Fatalf("POST /api/queue/remove: %v", err)
		}
		return resp
	}

	// Cannot remove an active file (#1).
	rActive := postRemove(`{"fileNum":1}`)
	rActive.Body.Close()
	if rActive.StatusCode != http.StatusNotFound {
		t.Fatalf("removing active file status = %d, want 404", rActive.StatusCode)
	}

	// Remove waiting file #2.
	rFile := postRemove(`{"fileNum":2}`)
	rFile.Body.Close()
	if rFile.StatusCode != http.StatusOK {
		t.Fatalf("removing waiting file status = %d, want 200", rFile.StatusCode)
	}

	// Remove entire waiting folder FolderB (#3 and #4).
	rFolder := postRemove(`{"folder":"FolderB"}`)
	rFolder.Body.Close()
	if rFolder.StatusCode != http.StatusOK {
		t.Fatalf("removing folder status = %d, want 200", rFolder.StatusCode)
	}

	if len(skipped) != 3 || skipped[0] != 2 || skipped[1] != 3 || skipped[2] != 4 {
		t.Fatalf("OnRemoveQueueItems received %v, want [2 3 4]", skipped)
	}

	snap := hub.Snapshot()
	if snap.QueueCount != 0 || snap.QueueBytes != 0 {
		t.Fatalf("queue after removals: count=%d bytes=%d, want 0/0", snap.QueueCount, snap.QueueBytes)
	}
	if snap.TotalFiles != 1 || snap.TotalBytes != 1000 {
		t.Fatalf("totals after removals: files=%d bytes=%d, want 1/1000", snap.TotalFiles, snap.TotalBytes)
	}
	// Active file #1 should still be present in queueFiles.
	if len(snap.QueueFiles) != 1 || snap.QueueFiles[0].FileNum != 1 || snap.QueueFiles[0].Status != "active" {
		t.Fatalf("unexpected remaining queueFiles: %+v", snap.QueueFiles)
	}
}
