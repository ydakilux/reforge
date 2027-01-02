// Package webui provides an embedded HTTP + Server-Sent Events (SSE) server
// and responsive single-page Web UI for monitoring, controlling, and launching
// Reforge video conversion runs remotely (over LAN or behind a reverse proxy).
package webui

import (
	"cmp"
	"fmt"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/ydakilux/reforge/internal/activity"
	"github.com/ydakilux/reforge/internal/database"
	"github.com/ydakilux/reforge/internal/fileutil"
	"github.com/ydakilux/reforge/internal/i18n"
	"github.com/ydakilux/reforge/internal/outcome"
	"github.com/ydakilux/reforge/internal/progress"
	"github.com/ydakilux/reforge/internal/tui"
	"github.com/ydakilux/reforge/internal/types"
)

const (
	maxWebLogLines   = 300
	maxSSEQueueItems = 150
)

// QueueFileItem represents one file in the current run's queue.
type QueueFileItem struct {
	FileNum   int    `json:"fileNum"`
	Name      string `json:"name"`
	Folder    string `json:"folder"`
	SizeBytes int64  `json:"sizeBytes"`
	HeightP   int    `json:"heightP,omitempty"`
	Status    string `json:"status"` // "pending", "analyzing", "ready", "active", "kept", "discard", "skipped", "error"
	Detail    string `json:"detail,omitempty"`
	Pct       int    `json:"pct,omitempty"`
	Stage     string `json:"stage,omitempty"`
	SameAs    string `json:"sameAs,omitempty"` // path of the video with the same content
}

// QueuedBatch represents a follow-up conversion batch queued while a run is active.
type QueuedBatch struct {
	ID      uint64          `json:"id"`
	AddedAt string          `json:"addedAt"`
	Request StartRunRequest `json:"request"`
}

// RunState represents the high-level lifecycle state of the conversion engine.
type RunState string

const (
	StateIdle                 RunState = "idle"
	StateSetup                RunState = "setup"
	StateRunning              RunState = "running"
	StatePaused               RunState = "paused"
	StateStoppingAfterCurrent RunState = "stopping_after_current"
	StateStoppingNow          RunState = "stopping_now"
	StateCompleted            RunState = "completed"
)

// RunMeta describes the configuration of the active (or most recent) conversion run.
type RunMeta struct {
	RunID         int64    `json:"runId"`
	Encoder       string   `json:"encoder"`
	CodecFamily   string   `json:"codecFamily"`
	QualityPreset string   `json:"qualityPreset"`
	FilmGrain     int      `json:"filmGrain"`
	ParallelJobs  int      `json:"parallelJobs"`
	SourcePaths   []string `json:"sourcePaths"`
	OutputDrive   string   `json:"outputDrive"`
	VerifyQuality bool     `json:"verifyQuality"`
	TargetVMAF    float64  `json:"targetVmaf"`
	MinVMAF       float64  `json:"minVmaf"`
	DryRun        bool     `json:"dryRun"`
}

// CapabilitiesInfo describes detected encoders and FFmpeg quality filters on the host.
type CapabilitiesInfo struct {
	BestHEVC string   `json:"bestHevc"`
	BestAV1  string   `json:"bestAv1"`
	HasVMAF  bool     `json:"hasVmaf"`
	HasSSIM  bool     `json:"hasSsim"`
	Encoders []string `json:"encoders"`
}

// JobSnapshot describes one currently-executing conversion worker.
type JobSnapshot struct {
	ID          uint64 `json:"id"`
	Label       string `json:"label"`
	Stage       string `json:"stage"`
	FileNum     int    `json:"fileNum"`
	TotalFiles  int    `json:"totalFiles"`
	HeightP     int    `json:"heightP"`
	Pct         int    `json:"pct"`
	ElapsedText string `json:"elapsedText"`
	ETAText     string `json:"etaText"`
	ElapsedSecs int64  `json:"elapsedSecs"`
	ETASecs     int64  `json:"etaSecs"` // 0 while unknown
}

// LiveStats mirrors types.Stats in JSON-friendly form for the live run.
type LiveStats struct {
	FilesAnalyzed   int     `json:"filesAnalyzed"`
	FilesProcessed  int     `json:"filesProcessed"`
	FilesImproved   int     `json:"filesImproved"`
	FilesDiscarded  int     `json:"filesDiscarded"`
	FilesLowQuality int     `json:"filesLowQuality"`
	FilesSkipped    int     `json:"filesSkipped"`
	FilesErrored    int     `json:"filesErrored"`
	OriginalBytes   int64   `json:"originalBytes"`
	FinalBytes      int64   `json:"finalBytes"`
	SavedBytes      int64   `json:"savedBytes"`
	SavedPct        float64 `json:"savedPct"`
	AvgVMAF         float64 `json:"avgVmaf"`
	MinVMAF         float64 `json:"minVmaf"`
	VMAFCount       int     `json:"vmafCount"`
}

// LogEntry represents one line in the live log stream.
type LogEntry struct {
	Seq  uint64 `json:"seq"`
	Time string `json:"time"`
	Text string `json:"text"`
	Kind string `json:"kind"`
}

// Snapshot is the complete real-time state payload sent over GET /api/status and SSE.
type Snapshot struct {
	Version       string                       `json:"version"`
	Language      string                       `json:"language"`
	Mode          string                       `json:"mode"` // "companion" or "serve"
	State         RunState                     `json:"state"`
	Measuring     bool                         `json:"measuring"` // the graphics card is measured before the run
	Check         types.Check                  `json:"check"`
	Preparing     bool                         `json:"preparing"`  // a web run is about to start
	WaitingFor    string                       `json:"waitingFor"` // the folder that it waits for
	CanControl    bool                         `json:"canControl"`
	CanStop       bool                         `json:"canStop"`
	CanStartRun   bool                         `json:"canStartRun"`
	Activity      activity.Status              `json:"activity"`
	RunMeta       RunMeta                      `json:"runMeta"`
	Capabilities  CapabilitiesInfo             `json:"capabilities"`
	ElapsedSecs   int64                        `json:"elapsedSecs"`
	ElapsedText   string                       `json:"elapsedText"`
	GlobalETAText string                       `json:"globalEtaText"`
	ETASecs       int64                        `json:"etaSecs"` // 0 while unknown
	TotalFiles    int                          `json:"totalFiles"`
	DoneFiles     int                          `json:"doneFiles"`
	TotalBytes    int64                        `json:"totalBytes"`
	DoneBytes     int64                        `json:"doneBytes"`
	Jobs          []JobSnapshot                `json:"jobs"`
	QueueCount    int                          `json:"queueCount"`
	QueueBytes    int64                        `json:"queueBytes"`
	NotConverted  map[string]int               `json:"notConverted"` // number of files by status, see QueueFileItem.notConverted
	QueueFiles    []QueueFileItem              `json:"queueFiles"`
	QueuedBatches []QueuedBatch                `json:"queuedBatches"`
	Concurrency   []database.ConcurrencySample `json:"concurrency"`
	Stats         LiveStats                    `json:"stats"`
	Logs          []LogEntry                   `json:"logs"`
}

type liveJob struct {
	id           uint64
	label        string
	stage        string
	fileNum      int
	totalFiles   int
	heightP      int
	pct          int
	startedAt    time.Time
	totalSeconds float64
}

type pauseInterval struct {
	from time.Time
	to   time.Time
}

// Hub aggregates live conversion state and broadcasts updates to SSE clients.
// It implements [tui.Observer] so both interactive TUI runs and headless
// `reforge serve` runs feed it identically.
type Hub struct {
	mu           sync.RWMutex
	version      string
	mode         string
	state        RunState
	hasStartHook bool
	hasCtrlHook  bool

	meta         RunMeta
	caps         CapabilitiesInfo
	activity     activity.Status
	manualPaused bool
	measuring    bool
	check        types.Check
	preparing    bool
	waitingFor   string
	stats        *types.Stats

	timerStart    time.Time
	timerStopped  time.Time
	pauses        []pauseInterval
	totalFiles    int
	doneFiles     int
	totalBytes    int64
	doneBytes     int64
	firstJobStart time.Time

	jobs          []*liveJob
	jobIndex      map[uint64]*liveJob
	fileQueue     []QueueFileItem // indexed by fileNum-1
	queuedBatches []QueuedBatch
	nextBatchID   uint64
	currentBatch  *StartRunRequest // the running batch, nil during a terminal run
	onQueue       func([]StartRunRequest)

	logs               []LogEntry
	logSeq             uint64
	concurrencyHistory []database.ConcurrencySample
	onSample           func(runID int64, s database.ConcurrencySample)

	subsMu sync.Mutex
	subs   map[chan struct{}]struct{}
}

// NewHub creates a new telemetry Hub. mode should be "companion" or "serve".
func NewHub(version, mode string) *Hub {
	initialState := StateIdle
	if mode == "companion" {
		initialState = StateSetup
	}
	return &Hub{
		version:  version,
		mode:     mode,
		state:    initialState,
		jobIndex: make(map[uint64]*liveJob),
		subs:     make(map[chan struct{}]struct{}),
	}
}

// SetHooks records whether remote control and remote start-run callbacks are wired.
func (h *Hub) SetHooks(canControl, canStart bool) {
	h.mu.Lock()
	h.hasCtrlHook = canControl
	h.hasStartHook = canStart
	h.mu.Unlock()
	h.notifySubscribers()
}

// SetCapabilities updates detected hardware/filter capabilities shown in the Web UI.
func (h *Hub) SetCapabilities(caps CapabilitiesInfo) {
	h.mu.Lock()
	h.caps = caps
	h.mu.Unlock()
	h.notifySubscribers()
}

// SetConcurrencyRecorder registers a callback to persist concurrency samples to SQLite.
func (h *Hub) SetConcurrencyRecorder(fn func(runID int64, s database.ConcurrencySample)) {
	h.mu.Lock()
	h.onSample = fn
	h.mu.Unlock()
}

func (h *Hub) recordConcurrencyLocked(force bool) {
	active := len(h.jobs)
	if h.manualPaused || h.activity.Effective == "auto_paused" {
		active = 0
	}
	maxW := h.meta.ParallelJobs
	if maxW <= 0 {
		maxW = 1
	}
	actState := h.activity.Effective
	if h.manualPaused {
		actState = "manual_paused"
	} else if actState == "" {
		actState = "full"
	}
	now := time.Now().UTC()
	if !force && len(h.concurrencyHistory) > 0 {
		last := h.concurrencyHistory[len(h.concurrencyHistory)-1]
		if last.ActiveWorkers == active && last.MaxWorkers == maxW && last.ActivityState == actState {
			return
		}
	}
	sample := database.ConcurrencySample{
		Timestamp:     now.Format(time.RFC3339),
		ActiveWorkers: active,
		MaxWorkers:    maxW,
		ActivityState: actState,
	}
	h.concurrencyHistory = append(h.concurrencyHistory, sample)
	cutoff := now.Add(-30 * time.Minute).Format(time.RFC3339)
	pruneIdx := 0
	for pruneIdx < len(h.concurrencyHistory)-1 && h.concurrencyHistory[pruneIdx].Timestamp < cutoff {
		pruneIdx++
	}
	if pruneIdx > 0 {
		h.concurrencyHistory = h.concurrencyHistory[pruneIdx:]
	}
	if len(h.concurrencyHistory) > 600 {
		h.concurrencyHistory = h.concurrencyHistory[len(h.concurrencyHistory)-600:]
	}
	if h.onSample != nil && h.meta.RunID > 0 {
		cb := h.onSample
		rid := h.meta.RunID
		go cb(rid, sample)
	}
}

// SetActivityStatus updates the live PC user-activity status, syncs auto-pause
// timers/state, and broadcasts an update to SSE clients.
func (h *Hub) SetActivityStatus(st activity.Status) {
	h.mu.Lock()
	prevEff := h.activity.Effective
	h.activity = st

	effPaused := h.manualPaused || st.Effective == "auto_paused"
	if h.state == StateRunning || h.state == StatePaused {
		now := time.Now()
		wasPaused := len(h.pauses) > 0 && h.pauses[len(h.pauses)-1].to.IsZero()
		if effPaused && !wasPaused {
			h.pauses = append(h.pauses, pauseInterval{from: now})
		} else if !effPaused && wasPaused {
			h.pauses[len(h.pauses)-1].to = now
		}
		if effPaused {
			h.state = StatePaused
		} else {
			h.state = StateRunning
		}
		if prevEff != "" && prevEff != st.Effective {
			switch st.Effective {
			case "eco_throttled":
				h.appendLogLocked(i18n.T("🌙 PC in use — switching to quiet Eco mode (low priority, 1 job)"), "info")
			case "auto_paused":
				h.appendLogLocked(i18n.T("⏸ PC in use — paused automatically (resumes after %dm idle)", st.IdleMinutes), "info")
			case "full":
				h.appendLogLocked(i18n.T("⚡ PC idle — encoding again at full power"), "info")
			}
		}
		h.recordConcurrencyLocked(false)
	}
	h.mu.Unlock()
	h.notifySubscribers()
}

// BeginPreparing shows that a run is about to start, or that it waits for a
// folder whose drive is not there yet. BeginRun ends it.
func (h *Hub) BeginPreparing(waitingFor string) {
	h.mu.Lock()
	h.resetRunLocked(RunMeta{}, nil, time.Now())
	h.state = StateSetup
	h.preparing, h.waitingFor = true, waitingFor
	h.mu.Unlock()
	h.notifySubscribers()
}

// BeginMeasuring shows that the graphics card is measured before the next run.
// BeginRun ends it.
func (h *Hub) BeginMeasuring() {
	h.mu.Lock()
	h.resetRunLocked(RunMeta{}, nil, time.Now())
	h.state = StateSetup
	h.measuring = true
	h.mu.Unlock()
	h.notifySubscribers()
}

// BeginRun resets per-run counters and marks a new conversion run as active.
func (h *Hub) BeginRun(meta RunMeta, stats *types.Stats) {
	h.mu.Lock()
	now := time.Now()
	h.resetRunLocked(meta, stats, now)
	if h.activity.Effective == "auto_paused" {
		h.state = StatePaused
		h.pauses = []pauseInterval{{from: now}}
	} else {
		h.state = StateRunning
	}
	h.mu.Unlock()
	h.notifySubscribers()
}

func (h *Hub) resetRunLocked(meta RunMeta, stats *types.Stats, now time.Time) {
	h.meta = meta
	h.stats = stats
	h.measuring, h.preparing, h.waitingFor = false, false, ""
	h.check = types.Check{}
	h.manualPaused = false
	h.timerStart = now
	h.timerStopped = time.Time{}
	h.pauses = nil
	h.totalFiles = 0
	h.doneFiles = 0
	h.totalBytes = 0
	h.doneBytes = 0
	h.firstJobStart = time.Time{}
	h.jobs = nil
	h.jobIndex = make(map[uint64]*liveJob)
	h.fileQueue = nil
	h.concurrencyHistory = nil
}

// SetFileQueue initializes the ordered per-file waiting list (FileNum 1..N) for the active run.
func (h *Hub) SetFileQueue(items []QueueFileItem) {
	h.mu.Lock()
	cp := make([]QueueFileItem, len(items))
	copy(cp, items)
	for i := range cp {
		if cp[i].Status == "" {
			cp[i].Status = "pending"
		}
	}
	h.fileQueue = cp
	h.mu.Unlock()
	h.notifySubscribers()
}

// UpdateFileStatus updates the status ("analyzing", "ready", "skipped", "error") of FileNum (1-based).
func (h *Hub) UpdateFileStatus(fileNum int, status, detail string, heightP int) {
	h.mu.Lock()
	if fileNum >= 1 && fileNum <= len(h.fileQueue) {
		it := &h.fileQueue[fileNum-1]
		// Do not overwrite "active", completed, or user-removed items if the
		// producer's status callback completes after a state change.
		if it.Status != "active" && it.Status != "kept" && it.Status != "discard" && it.Status != "removed" {
			it.Status = status
			if detail != "" {
				it.Detail = detail
			}
		}
		if heightP > 0 {
			it.HeightP = heightP
		}
	}
	h.mu.Unlock()
	h.notifySubscribers()
}

// SetSameAs tells which video has the same content as FileNum (1-based).
func (h *Hub) SetSameAs(fileNum int, path string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	if fileNum >= 1 && fileNum <= len(h.fileQueue) {
		h.fileQueue[fileNum-1].SameAs = path
	}
}

// AllWaitingFiles returns every file in the current run that is currently
// active or still waiting ("active", "pending", "analyzing", or "ready").
func (h *Hub) AllWaitingFiles() []QueueFileItem {
	h.mu.RLock()
	defer h.mu.RUnlock()
	out := make([]QueueFileItem, 0)
	for _, it := range h.fileQueue {
		if it.Status == "active" || isWaitingFileStatus(it.Status) {
			out = append(out, it)
		}
	}
	return out
}

// notConverted tells whether the file is done and its original stays. A file
// whose conversion was stopped has no result.
func (it QueueFileItem) notConverted() bool {
	return it.Status == "skipped" || (it.Status == "discard" || it.Status == "error") && it.Detail != ""
}

// FileGroup is the files that were not converted for one reason.
type FileGroup struct {
	Status string          `json:"status"` // "skipped", "discard" or "error"
	Label  string          `json:"label"`
	Help   string          `json:"help"`
	Files  []QueueFileItem `json:"files"`
}

// NotConverted returns the files of the run that were not converted, by reason:
// first the failures, then the rejected and the skipped ones.
func (h *Hub) NotConverted() []FileGroup {
	h.mu.RLock()
	defer h.mu.RUnlock()
	groups, at := []FileGroup{}, map[string]int{}
	for _, it := range h.fileQueue {
		if !it.notConverted() {
			continue
		}
		code := outcome.Code(it.Detail)
		i, known := at[it.Status+code]
		if !known {
			i = len(groups)
			at[it.Status+code] = i
			groups = append(groups, FileGroup{Status: it.Status, Label: outcome.Label(code), Help: outcome.Help(code)})
		}
		groups[i].Files = append(groups[i].Files, it)
	}
	slices.SortStableFunc(groups, func(a, b FileGroup) int {
		return cmp.Or(strings.Compare(groupOrder[a.Status], groupOrder[b.Status]), len(b.Files)-len(a.Files))
	})
	return groups
}

var groupOrder = map[string]string{"error": "1", "discard": "2", "skipped": "3"}

func isWaitingFileStatus(st string) bool {
	return st == "pending" || st == "analyzing" || st == "ready"
}

// RemoveQueueFile removes a single waiting file (1-based fileNum) from the
// active run's queue. Active (currently encoding) or already-finished files
// are never removed. Returns the removed file number slice (len 0 or 1).
func (h *Hub) RemoveQueueFile(fileNum int) []int {
	h.mu.Lock()
	var removed []int
	var removedName string
	var removedBytes int64
	if fileNum >= 1 && fileNum <= len(h.fileQueue) {
		it := &h.fileQueue[fileNum-1]
		if isWaitingFileStatus(it.Status) {
			it.Status = "removed"
			removed = []int{it.FileNum}
			removedName = it.Name
			removedBytes = it.SizeBytes
			h.totalFiles--
			if h.totalFiles < h.doneFiles {
				h.totalFiles = h.doneFiles
			}
			h.totalBytes -= removedBytes
			if h.totalBytes < h.doneBytes {
				h.totalBytes = h.doneBytes
			}
			h.appendLogLocked(i18n.T("🗑 Removed from queue: %s", removedName), "info")
		}
	}
	h.mu.Unlock()
	if len(removed) > 0 {
		h.notifySubscribers()
	}
	return removed
}

// RemoveQueueFolder removes every waiting file belonging to folder from the
// active run's queue, leaving any currently encoding files untouched.
func (h *Hub) RemoveQueueFolder(folder string) []int {
	h.mu.Lock()
	var removed []int
	var removedBytes int64
	for i := range h.fileQueue {
		it := &h.fileQueue[i]
		if it.Folder == folder && isWaitingFileStatus(it.Status) {
			it.Status = "removed"
			removed = append(removed, it.FileNum)
			removedBytes += it.SizeBytes
		}
	}
	if len(removed) > 0 {
		h.totalFiles -= len(removed)
		if h.totalFiles < h.doneFiles {
			h.totalFiles = h.doneFiles
		}
		h.totalBytes -= removedBytes
		if h.totalBytes < h.doneBytes {
			h.totalBytes = h.doneBytes
		}
		label := folder
		if label == "" {
			label = i18n.T("(Root)")
		}
		h.appendLogLocked(i18n.T("🗑 Removed folder from queue: %s (%d file(s))", label, len(removed)), "info")
	}
	h.mu.Unlock()
	if len(removed) > 0 {
		h.notifySubscribers()
	}
	return removed
}

// EnqueueBatch appends a new conversion batch to the pending run queue.
func (h *Hub) EnqueueBatch(req StartRunRequest) QueuedBatch {
	h.mu.Lock()
	h.nextBatchID++
	b := QueuedBatch{
		ID:      h.nextBatchID,
		AddedAt: time.Now().Format("15:04:05"),
		Request: req,
	}
	h.queuedBatches = append(h.queuedBatches, b)
	h.recordQueueLocked()
	h.appendLogLocked(i18n.T("⏳ Batch #%d queued (%d folder/file path(s), encoder=%s)", b.ID, len(req.Paths), req.Encoder), "info")
	h.mu.Unlock()
	h.notifySubscribers()
	return b
}

// PopNextBatch removes and returns the oldest queued batch, or (zero, false) if empty.
func (h *Hub) PopNextBatch() (QueuedBatch, bool) {
	h.mu.Lock()
	if len(h.queuedBatches) == 0 {
		h.mu.Unlock()
		return QueuedBatch{}, false
	}
	b := h.queuedBatches[0]
	h.queuedBatches = h.queuedBatches[1:]
	h.setCurrentLocked(&b.Request)
	h.recordQueueLocked()
	h.mu.Unlock()
	h.notifySubscribers()
	return b, true
}

// RemoveQueuedBatch deletes a queued batch by ID if it has not started yet.
func (h *Hub) RemoveQueuedBatch(id uint64) bool {
	h.mu.Lock()
	removed := false
	for i, b := range h.queuedBatches {
		if b.ID == id {
			h.queuedBatches = append(h.queuedBatches[:i], h.queuedBatches[i+1:]...)
			h.recordQueueLocked()
			removed = true
			break
		}
	}
	h.mu.Unlock()
	if removed {
		h.notifySubscribers()
	}
	return removed
}

// ClearQueuedBatches discards all pending batches (e.g. on StopNow).
func (h *Hub) ClearQueuedBatches() {
	h.mu.Lock()
	h.queuedBatches = nil
	h.recordQueueLocked()
	h.mu.Unlock()
	h.notifySubscribers()
}

// SetQueueRecorder makes the hub call fn with the current and the waiting
// batches at each change. fn must not call the hub. The first call comes at once.
func (h *Hub) SetQueueRecorder(fn func([]StartRunRequest)) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.onQueue = fn
	h.recordQueueLocked()
}

// SetCurrentBatch names the batch that runs now, or nil when it ended.
func (h *Hub) SetCurrentBatch(req *StartRunRequest) {
	h.mu.Lock()
	defer h.mu.Unlock()
	h.setCurrentLocked(req)
	h.recordQueueLocked()
}

func (h *Hub) setCurrentLocked(req *StartRunRequest) {
	if req != nil {
		current := *req
		if current.DoneSince.IsZero() {
			current.DoneSince = time.Now().UTC().Truncate(time.Second)
		}
		req = &current
	}
	h.currentBatch = req
}

func (h *Hub) recordQueueLocked() {
	if h.onQueue == nil {
		return
	}
	var reqs []StartRunRequest
	if h.currentBatch != nil {
		reqs = append(reqs, *h.currentBatch)
	}
	for _, b := range h.queuedBatches {
		reqs = append(reqs, b.Request)
	}
	h.onQueue(reqs)
}

// KeepQueue stops the recording, so that the batches which the end of the
// process interrupts are still there at the next start.
func (h *Hub) KeepQueue() {
	h.mu.Lock()
	h.onQueue = nil
	h.mu.Unlock()
}

// UpdateRunID attaches the SQLite run ID once created.
func (h *Hub) UpdateRunID(runID int64) {
	h.mu.Lock()
	h.meta.RunID = runID
	h.recordConcurrencyLocked(true)
	h.mu.Unlock()
	h.notifySubscribers()
}

// FinishRun marks the current conversion run as completed (or idle if cancelled).
func (h *Hub) FinishRun(cancelled bool) {
	h.mu.Lock()
	now := time.Now()
	for i := range h.pauses {
		if h.pauses[i].to.IsZero() {
			h.pauses[i].to = now
		}
	}
	h.timerStopped = now
	h.jobs = nil
	h.jobIndex = make(map[uint64]*liveJob)
	h.recordConcurrencyLocked(true)
	h.fileQueue = nil
	if cancelled {
		h.queuedBatches = nil
		h.recordQueueLocked()
		h.state = StateIdle
	} else {
		h.state = StateCompleted
	}
	h.mu.Unlock()
	h.notifySubscribers()
}

// State returns the current RunState.
func (h *Hub) State() RunState {
	h.mu.RLock()
	defer h.mu.RUnlock()
	return h.state
}

// IsBusy reports whether a conversion or setup is currently in progress.
func (h *Hub) IsBusy() bool {
	h.mu.RLock()
	defer h.mu.RUnlock()
	switch h.state {
	case StateSetup, StateRunning, StatePaused, StateStoppingAfterCurrent, StateStoppingNow:
		return true
	default:
		return false
	}
}

// Subscribe returns a notification channel signaled whenever Hub state mutates,
// plus an unsubscribe function.
func (h *Hub) Subscribe() (<-chan struct{}, func()) {
	ch := make(chan struct{}, 1)
	h.subsMu.Lock()
	h.subs[ch] = struct{}{}
	h.subsMu.Unlock()
	return ch, func() {
		h.subsMu.Lock()
		delete(h.subs, ch)
		h.subsMu.Unlock()
	}
}

func (h *Hub) notifySubscribers() {
	h.subsMu.Lock()
	for ch := range h.subs {
		select {
		case ch <- struct{}{}:
		default:
		}
	}
	h.subsMu.Unlock()
}

// ── tui.Observer implementation ───────────────────────────────────────────────

func (h *Hub) OnStartTimer() {
	h.mu.Lock()
	h.timerStart = time.Now()
	h.timerStopped = time.Time{}
	if h.state == StateSetup || h.state == StateIdle || h.state == StateCompleted {
		h.state = StateRunning
	}
	h.mu.Unlock()
	h.notifySubscribers()
}

func (h *Hub) OnConversionStats(totalFiles int, totalBytes int64) {
	h.mu.Lock()
	h.totalFiles = totalFiles
	h.totalBytes = totalBytes
	h.mu.Unlock()
	h.notifySubscribers()
}

func (h *Hub) OnFileFinished(sizeBytes int64) {
	h.mu.Lock()
	h.doneFiles++
	h.doneBytes += sizeBytes
	h.mu.Unlock()
	h.notifySubscribers()
}

// OnCheck shows what happens before the conversions.
func (h *Hub) OnCheck(c types.Check) {
	h.mu.Lock()
	h.check = c
	h.mu.Unlock()
	h.notifySubscribers()
}

// OnFileSkipped takes a file that needs no encoding out of the progress.
func (h *Hub) OnFileSkipped(sizeBytes int64) {
	h.mu.Lock()
	h.totalFiles = max(h.doneFiles, h.totalFiles-1)
	h.totalBytes = max(h.doneBytes, h.totalBytes-sizeBytes)
	h.mu.Unlock()
	h.notifySubscribers()
}

func (h *Hub) OnJobStart(id uint64, label string, fileNum, totalFiles, heightP int, totalSeconds float64) {
	h.mu.Lock()
	if h.state == StateSetup || h.state == StateIdle {
		h.state = StateRunning
	}
	if h.firstJobStart.IsZero() {
		h.firstJobStart = time.Now()
	}
	lj := &liveJob{
		id:           id,
		label:        label,
		fileNum:      fileNum,
		totalFiles:   totalFiles,
		heightP:      heightP,
		startedAt:    time.Now(),
		totalSeconds: totalSeconds,
	}
	h.jobs = append(h.jobs, lj)
	h.jobIndex[id] = lj
	if fileNum >= 1 && fileNum <= len(h.fileQueue) {
		h.fileQueue[fileNum-1].Status = "active"
		if heightP > 0 {
			h.fileQueue[fileNum-1].HeightP = heightP
		}
	}
	h.recordConcurrencyLocked(false)
	h.mu.Unlock()
	h.notifySubscribers()
}

func (h *Hub) OnJobProgress(id uint64, pct int) {
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	h.mu.Lock()
	if lj, ok := h.jobIndex[id]; ok {
		lj.pct = pct
		if lj.fileNum >= 1 && lj.fileNum <= len(h.fileQueue) {
			h.fileQueue[lj.fileNum-1].Pct = pct
		}
	}
	h.mu.Unlock()
	h.notifySubscribers()
}

func (h *Hub) OnJobStage(id uint64, stage string, resetStart bool) {
	h.mu.Lock()
	if lj, ok := h.jobIndex[id]; ok {
		lj.stage = stage
		if resetStart {
			lj.startedAt = time.Now()
			lj.pct = 0
		}
		if lj.fileNum >= 1 && lj.fileNum <= len(h.fileQueue) {
			h.fileQueue[lj.fileNum-1].Stage = stage
			if resetStart {
				h.fileQueue[lj.fileNum-1].Pct = 0
			}
		}
		h.recordConcurrencyLocked(false)
	}
	h.mu.Unlock()
	h.notifySubscribers()
}

func (h *Hub) OnJobComplete(id uint64, result, summary, kind string) {
	h.mu.Lock()
	if lj, ok := h.jobIndex[id]; ok {
		if lj.fileNum >= 1 && lj.fileNum <= len(h.fileQueue) {
			h.fileQueue[lj.fileNum-1].Status = kind
			h.fileQueue[lj.fileNum-1].Detail = result
		}
		delete(h.jobIndex, id)
		for i, item := range h.jobs {
			if item == lj {
				h.jobs = append(h.jobs[:i], h.jobs[i+1:]...)
				break
			}
		}
	}
	h.appendLogLocked(summary, kind)
	h.recordConcurrencyLocked(false)
	h.mu.Unlock()
	h.notifySubscribers()
}

func (h *Hub) OnLog(line string) {
	h.mu.Lock()
	h.appendLogLocked(line, "info")
	h.mu.Unlock()
	h.notifySubscribers()
}

func (h *Hub) OnControlState(paused bool, stopping tui.StopKind) {
	h.mu.Lock()
	h.manualPaused = paused
	if !paused && h.activity.Effective == "auto_paused" && stopping == tui.StopKindNone {
		// Explicit manual resume clears auto_paused display until next idle->active transition.
		h.activity.Effective = "full"
	}
	effPaused := (h.manualPaused || h.activity.Effective == "auto_paused") && stopping == tui.StopKindNone
	now := time.Now()
	wasPaused := len(h.pauses) > 0 && h.pauses[len(h.pauses)-1].to.IsZero()
	if effPaused && !wasPaused {
		h.pauses = append(h.pauses, pauseInterval{from: now})
	} else if !effPaused && wasPaused {
		h.pauses[len(h.pauses)-1].to = now
	}
	switch {
	case stopping == tui.StopKindNow:
		h.state = StateStoppingNow
	case stopping == tui.StopKindAfterCurrent:
		h.state = StateStoppingAfterCurrent
	case effPaused:
		h.state = StatePaused
	default:
		if h.state != StateCompleted && h.state != StateIdle {
			h.state = StateRunning
		}
	}
	h.recordConcurrencyLocked(false)
	h.mu.Unlock()
	h.notifySubscribers()
}

func (h *Hub) OnSummary(lines []string) {
	h.mu.Lock()
	for _, l := range lines {
		if l != "" {
			h.appendLogLocked(l, "summary")
		}
	}
	now := time.Now()
	if h.timerStopped.IsZero() {
		h.timerStopped = now
	}
	h.state = StateCompleted
	h.mu.Unlock()
	h.notifySubscribers()
}

func (h *Hub) appendLogLocked(text, kind string) {
	h.logSeq++
	h.logs = append(h.logs, LogEntry{
		Seq:  h.logSeq,
		Time: time.Now().Format("15:04:05"),
		Text: text,
		Kind: kind,
	})
	if len(h.logs) > maxWebLogLines {
		h.logs = h.logs[len(h.logs)-maxWebLogLines:]
	}
}

func (h *Hub) activeDurationLocked(from, to time.Time) time.Duration {
	if from.IsZero() || !to.After(from) {
		return 0
	}
	total := to.Sub(from)
	for _, p := range h.pauses {
		s, e := p.from, p.to
		if e.IsZero() || e.After(to) {
			e = to
		}
		if s.Before(from) {
			s = from
		}
		if e.After(s) {
			total -= e.Sub(s)
		}
	}
	if total < 0 {
		return 0
	}
	return total
}

// Snapshot builds a thread-safe point-in-time Snapshot of all live telemetry.
func (h *Hub) Snapshot() Snapshot {
	h.mu.RLock()
	state := h.state
	measuring := h.measuring
	check, preparing, waitingFor := h.check, h.preparing, h.waitingFor
	meta := h.meta
	caps := h.caps
	act := h.activity
	statsPtr := h.stats
	totalFiles := h.totalFiles
	doneFiles := h.doneFiles
	totalBytes := h.totalBytes
	doneBytes := h.doneBytes
	hasCtrl := h.hasCtrlHook
	hasStart := h.hasStartHook

	now := time.Now()
	endRef := now
	if !h.timerStopped.IsZero() {
		endRef = h.timerStopped
	}
	elapsed := h.activeDurationLocked(h.timerStart, endRef)

	jobsOut := make([]JobSnapshot, 0, len(h.jobs))
	active := make([]progress.Job, 0, len(h.jobs))

	for _, j := range h.jobs {
		jElapsed := h.activeDurationLocked(j.startedAt, now)
		etaTxt := "—"
		var etaSecs int64
		if j.pct > 0 && jElapsed > 0 {
			rem := time.Duration(float64(jElapsed) * float64(100-j.pct) / float64(j.pct))
			etaTxt = "~" + fmtShortDuration(rem.Round(time.Second))
			etaSecs = int64(rem.Seconds())
		}
		active = append(active, progress.Job{Pct: j.pct, Elapsed: jElapsed})
		jobsOut = append(jobsOut, JobSnapshot{
			ID:          j.id,
			Label:       j.label,
			Stage:       j.stage,
			FileNum:     j.fileNum,
			TotalFiles:  j.totalFiles,
			HeightP:     j.heightP,
			Pct:         j.pct,
			ElapsedText: fmtShortDuration(jElapsed.Round(time.Second)),
			ETAText:     etaTxt,
			ElapsedSecs: int64(jElapsed.Seconds()),
			ETASecs:     etaSecs,
		})
	}

	var (
		globalETA     string
		globalETASecs int64
	)
	if (state == StateRunning || state == StatePaused) && totalFiles > 0 && !h.firstJobStart.IsZero() {
		run := progress.Run{
			Elapsed:    h.activeDurationLocked(h.firstJobStart, now),
			TotalFiles: totalFiles,
			DoneFiles:  doneFiles,
			TotalBytes: totalBytes,
			DoneBytes:  doneBytes,
			Active:     active,
		}
		if rem, ok := progress.Remaining(run); ok && rem > 0 {
			globalETA = "~" + fmtShortDuration(rem.Round(time.Second))
			globalETASecs = int64(rem.Seconds())
		}
	}

	var (
		queueCount int
		queueBytes int64
		queueFiles []QueueFileItem
	)
	notConverted := map[string]int{}
	for _, it := range h.fileQueue {
		isWaiting := isWaitingFileStatus(it.Status)
		if it.notConverted() {
			notConverted[it.Status]++
		}
		if isWaiting {
			queueCount++
			queueBytes += it.SizeBytes
		}
		if (it.Status == "active" || isWaiting) && len(queueFiles) < maxSSEQueueItems {
			queueFiles = append(queueFiles, it)
		}
	}
	if queueFiles == nil {
		queueFiles = []QueueFileItem{}
	}
	batchesCopy := make([]QueuedBatch, len(h.queuedBatches))
	copy(batchesCopy, h.queuedBatches)

	logsCopy := make([]LogEntry, len(h.logs))
	copy(logsCopy, h.logs)
	concCopy := make([]database.ConcurrencySample, len(h.concurrencyHistory))
	copy(concCopy, h.concurrencyHistory)
	version := h.version
	mode := h.mode
	hasBatch := h.currentBatch != nil
	h.mu.RUnlock()

	var ls LiveStats
	if statsPtr != nil {
		statsPtr.Mu.Lock()
		ls = LiveStats{
			FilesAnalyzed:   statsPtr.FilesAnalyzed,
			FilesProcessed:  statsPtr.FilesProcessed,
			FilesImproved:   statsPtr.FilesImproved,
			FilesDiscarded:  statsPtr.FilesDiscarded,
			FilesLowQuality: statsPtr.FilesLowQuality,
			FilesSkipped:    statsPtr.FilesSkipped,
			FilesErrored:    statsPtr.FilesErrored,
			OriginalBytes:   statsPtr.OriginalBytes,
			FinalBytes:      statsPtr.FinalBytes,
			VMAFCount:       statsPtr.VMAFCount,
			MinVMAF:         statsPtr.VMAFMin,
		}
		if ls.VMAFCount > 0 {
			ls.AvgVMAF = statsPtr.VMAFSum / float64(ls.VMAFCount)
		}
		if ls.OriginalBytes > 0 {
			ls.SavedBytes = ls.OriginalBytes - ls.FinalBytes
			ls.SavedPct = float64(ls.SavedBytes) / float64(ls.OriginalBytes) * 100
		}
		statsPtr.Mu.Unlock()
	}

	canControl := hasCtrl && (state == StateRunning || state == StatePaused || state == StateStoppingAfterCurrent)
	canStart := hasStart

	elapsedRounded := elapsed.Round(time.Second)
	return Snapshot{
		Version:       version,
		Language:      i18n.Current(),
		Mode:          mode,
		State:         state,
		Measuring:     measuring,
		Check:         check,
		Preparing:     preparing,
		WaitingFor:    waitingFor,
		CanControl:    canControl,
		CanStop:       canControl || hasCtrl && state == StateSetup && hasBatch,
		CanStartRun:   canStart,
		Activity:      act,
		RunMeta:       meta,
		Capabilities:  caps,
		ElapsedSecs:   int64(elapsedRounded.Seconds()),
		ElapsedText:   fileutil.FmtElapsed(elapsedRounded),
		GlobalETAText: globalETA,
		ETASecs:       globalETASecs,
		TotalFiles:    totalFiles,
		DoneFiles:     doneFiles,
		TotalBytes:    totalBytes,
		DoneBytes:     doneBytes,
		Jobs:          jobsOut,
		QueueCount:    queueCount,
		QueueBytes:    queueBytes,
		NotConverted:  notConverted,
		QueueFiles:    queueFiles,
		QueuedBatches: batchesCopy,
		Concurrency:   concCopy,
		Stats:         ls,
		Logs:          logsCopy,
	}
}

func fmtShortDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	secs := int(d.Seconds())
	h := secs / 3600
	m := (secs % 3600) / 60
	s := secs % 60
	if h > 0 {
		return fmt.Sprintf("%d:%02d:%02d", h, m, s)
	}
	return fmt.Sprintf("%d:%02d", m, s)
}
