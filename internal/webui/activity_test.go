package webui_test

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"path/filepath"
	"testing"
	"time"

	"github.com/ydakilux/reforge/internal/activity"
	"github.com/ydakilux/reforge/internal/database"
	"github.com/ydakilux/reforge/internal/types"
	"github.com/ydakilux/reforge/internal/webui"
)

func TestServer_ActivityEndpointAndAutoPauseState(t *testing.T) {
	hub := webui.NewHub("test", "serve")
	hub.BeginRun(webui.RunMeta{Encoder: "hevc_nvenc"}, &types.Stats{TouchedDrives: map[string]bool{}})

	var gotMode string
	var gotIdle int
	srv, err := webui.NewServer(webui.ServerConfig{
		ListenAddr: "127.0.0.1:0",
		Hub:        hub,
		OnActivityConfig: func(mode string, idle int) (activity.Status, error) {
			gotMode, gotIdle = mode, idle
			st := activity.Status{Supported: true, Mode: activity.NormalizeMode(mode), IdleMinutes: idle, UserActive: true, Effective: "auto_paused"}
			hub.SetActivityStatus(st)
			return st, nil
		},
		Logger: quietLogger(),
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	srv.Start()
	defer srv.Shutdown(context.Background())
	base := "http://" + srv.Addr()
	client := &http.Client{Timeout: 5 * time.Second}

	// Invalid mode is rejected.
	bad, err := client.Post(base+"/api/activity", "application/json", bytes.NewBufferString(`{"mode":"turbo","idleMinutes":3}`))
	if err != nil {
		t.Fatal(err)
	}
	bad.Body.Close()
	if bad.StatusCode != http.StatusBadRequest {
		t.Fatalf("invalid mode status = %d, want 400", bad.StatusCode)
	}

	// Valid mode switches and auto-pause is reflected in hub state.
	resp, err := client.Post(base+"/api/activity", "application/json", bytes.NewBufferString(`{"mode":"pause","idleMinutes":5}`))
	if err != nil {
		t.Fatal(err)
	}
	var st activity.Status
	if err := json.NewDecoder(resp.Body).Decode(&st); err != nil {
		t.Fatal(err)
	}
	resp.Body.Close()
	if resp.StatusCode != http.StatusOK || gotMode != "pause" || gotIdle != 5 || st.Effective != "auto_paused" {
		t.Fatalf("unexpected activity response: code=%d mode=%s idle=%d st=%+v", resp.StatusCode, gotMode, gotIdle, st)
	}
	snap := hub.Snapshot()
	if snap.State != webui.StatePaused || snap.Activity.Mode != activity.ModePause {
		t.Fatalf("hub state=%s activity=%+v, want paused + pause mode", snap.State, snap.Activity)
	}

	// PC goes idle -> running again.
	hub.SetActivityStatus(activity.Status{Supported: true, Mode: activity.ModePause, IdleMinutes: 5, Effective: "full"})
	if hub.State() != webui.StateRunning {
		t.Fatalf("hub state after idle = %s, want running", hub.State())
	}
}

func TestServer_ConfigGetAndSave(t *testing.T) {
	saved := types.Config{
		VideoEncoder:  "auto",
		QualityPreset: "auto_vmaf",
		VerifyQuality: true,
		TargetVMAF:    95.0,
		MinVMAF:       92.0,
		ExpressSetup:  true,
		Activity:      types.ActivityConfig{Mode: "eco", IdleMinutes: 3},
		Web:           types.WebConfig{Enabled: true, ListenAddr: "0.0.0.0:8300", AuthToken: "secret"},
	}

	srv, err := webui.NewServer(webui.ServerConfig{
		ListenAddr: "127.0.0.1:0",
		OnGetConfig: func() (types.Config, error) {
			return saved, nil
		},
		OnSaveConfig: func(dto webui.ConfigDTO) (types.Config, bool, error) {
			saved.VideoEncoder = dto.VideoEncoder
			saved.QualityPreset = dto.QualityPreset
			saved.ExpressSetup = dto.ExpressSetup
			saved.DefaultOutputDrive = dto.DefaultOutputDrive
			saved.Activity = types.ActivityConfig{Mode: dto.ActivityMode, IdleMinutes: dto.IdleMinutes}
			return saved, false, nil
		},
		Logger: quietLogger(),
	})
	if err != nil {
		t.Fatalf("NewServer: %v", err)
	}
	srv.Start()
	defer srv.Shutdown(context.Background())
	base := "http://" + srv.Addr()
	client := &http.Client{Timeout: 5 * time.Second}

	// GET must never expose plaintext AuthToken, only hasAuthToken=true.
	r, err := client.Get(base + "/api/config")
	if err != nil {
		t.Fatal(err)
	}
	var got webui.ConfigDTO
	if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
		t.Fatal(err)
	}
	r.Body.Close()
	if !got.HasAuthToken || got.QualityPreset != "auto_vmaf" || !got.ExpressSetup {
		t.Fatalf("unexpected GET /api/config: %+v", got)
	}

	// POST updates saved config.
	got.VideoEncoder = "libsvtav1"
	got.DefaultOutputDrive = "same"
	got.IdleMinutes = 5
	body, _ := json.Marshal(got)
	postResp, err := client.Post(base+"/api/config", "application/json", bytes.NewReader(body))
	if err != nil {
		t.Fatal(err)
	}
	postResp.Body.Close()
	if postResp.StatusCode != http.StatusOK {
		t.Fatalf("POST /api/config status = %d, want 200", postResp.StatusCode)
	}
	if saved.VideoEncoder != "libsvtav1" || saved.DefaultOutputDrive != "same" || saved.Activity.IdleMinutes != 5 {
		t.Fatalf("saved config not updated: %+v", saved)
	}
}

func TestServer_ConcurrencyEndpointAndGzip(t *testing.T) {
	dbPath := filepath.Join(t.TempDir(), "conc.db")
	store, err := database.NewSQLiteStore(dbPath, quietLogger())
	if err != nil {
		t.Fatal(err)
	}
	defer store.Close()

	ctx := context.Background()
	runID, err := store.CreateRun(ctx, database.RunInfo{
		StartedAt:    time.Now().UTC().Format(time.RFC3339),
		Encoder:      "hevc_nvenc",
		ParallelJobs: 3,
	})
	if err != nil {
		t.Fatal(err)
	}
	_ = store.RecordConcurrencySample(ctx, runID, database.ConcurrencySample{
		Timestamp: "2026-11-29T07:00:00Z", ActiveWorkers: 3, MaxWorkers: 3, ActivityState: "full",
	})
	_ = store.RecordConcurrencySample(ctx, runID, database.ConcurrencySample{
		Timestamp: "2026-11-29T07:05:00Z", ActiveWorkers: 1, MaxWorkers: 3, ActivityState: "eco_throttled",
	})

	srv, err := webui.NewServer(webui.ServerConfig{
		ListenAddr:    "127.0.0.1:0",
		StoreProvider: func() (database.Store, func(), error) { return store, nil, nil },
		Logger:        quietLogger(),
	})
	if err != nil {
		t.Fatal(err)
	}
	srv.Start()
	defer srv.Shutdown(context.Background())

	req, _ := http.NewRequest(http.MethodGet, "http://"+srv.Addr()+"/api/runs/1/concurrency", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	resp, err := (&http.Client{Timeout: 5 * time.Second}).Do(req)
	if err != nil {
		t.Fatal(err)
	}
	defer resp.Body.Close()

	if resp.Header.Get("Content-Encoding") != "gzip" {
		t.Fatalf("expected gzip Content-Encoding, got %q", resp.Header.Get("Content-Encoding"))
	}
	gz, err := gzip.NewReader(resp.Body)
	if err != nil {
		t.Fatal(err)
	}
	defer gz.Close()
	raw, err := io.ReadAll(gz)
	if err != nil {
		t.Fatal(err)
	}
	var samples []database.ConcurrencySample
	if err := json.Unmarshal(raw, &samples); err != nil {
		t.Fatal(err)
	}
	if len(samples) != 2 || samples[0].ActiveWorkers != 3 || samples[1].ActivityState != "eco_throttled" {
		t.Fatalf("unexpected concurrency samples: %+v", samples)
	}
}
