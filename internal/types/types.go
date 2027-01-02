package types

import (
	"maps"
	"sync"
)

// SeqConfig holds all settings for optional Seq structured-log forwarding.
type SeqConfig struct {
	Enabled   bool   `json:"enabled"`
	ServerURL string `json:"server_url"`
	APIKey    string `json:"api_key"`
}

// WebConfig holds settings for the built-in HTTP/SSE remote monitoring and control server.
type WebConfig struct {
	Enabled    bool   `json:"enabled"`
	ListenAddr string `json:"listen_addr"`
	AuthToken  string `json:"auth_token,omitempty"`
	// Networks that may open the Web UI without the token.
	NoPINLocal     bool `json:"no_pin_local"`     // this PC and its own local network
	NoPINTailscale bool `json:"no_pin_tailscale"` // devices of the Tailscale network
}

// ActivityConfig controls automatic CPU/GPU throttling or auto-pause when someone uses the PC.
type ActivityConfig struct {
	Mode        string `json:"mode"`         // "eco", "pause", or "off"
	IdleMinutes int    `json:"idle_minutes"` // minutes of inactivity before restoring 100% speed
}

// NotifyConfig holds the settings of the messages sent to the user's phone through ntfy.
type NotifyConfig struct {
	Enabled bool   `json:"enabled"`
	Server  string `json:"server,omitempty"` // "" = the public server, https://ntfy.sh
	Topic   string `json:"topic,omitempty"`  // channel name: whoever knows it can read the messages
}

// Config holds application configuration
type Config struct {
	Seq                SeqConfig      `json:"seq"`
	Web                WebConfig      `json:"web"`
	Activity           ActivityConfig `json:"activity"`
	Notify             NotifyConfig   `json:"notify"`
	UsePartialHash     bool           `json:"use_partial_hash"`
	MaxQueueSize       int            `json:"max_queue_size"`
	FFmpegPath         string         `json:"ffmpeg_path"`
	FFprobePath        string         `json:"ffprobe_path"`
	TempDirectory      string         `json:"temp_directory"`
	VideoEncoder       string         `json:"video_encoder"`
	QualityPreset      string         `json:"quality_preset"`
	CustomQualitySD    int            `json:"custom_quality_sd,omitempty"`
	CustomQuality720p  int            `json:"custom_quality_720p,omitempty"`
	CustomQuality1080p int            `json:"custom_quality_1080p,omitempty"`
	CustomQuality4K    int            `json:"custom_quality_4k,omitempty"`
	FileExtensions     []string       `json:"file_extensions"`
	LogLevel           string         `json:"log_level"`
	Language           string         `json:"language,omitempty"` // "en", "fr", or "" for the system language
	// GPU-related fields
	MaxEncodesPerGPU int  `json:"max_encodes_per_gpu,omitempty"`
	DisableHWDecode  bool `json:"disable_hw_decode,omitempty"`
	NonInteractive   bool `json:"-"` // runtime-only, NOT persisted
	Rebenchmark      bool `json:"-"` // runtime-only, NOT persisted
	// Parallelism & Setup defaults
	MaxParallelJobs    int    `json:"max_parallel_jobs,omitempty"`
	ExpressSetup       bool   `json:"express_setup"`
	DefaultOutputDrive string `json:"default_output_drive,omitempty"` // "", "same", or drive root e.g. "D:\\"
	BypassByDefault    bool   `json:"bypass_by_default,omitempty"`
	ForceHevcByDefault bool   `json:"force_hevc_by_default,omitempty"`
	ForceAV1ByDefault  bool   `json:"force_av1_by_default,omitempty"`
	// AV1 & objective quality settings
	AV1FilmGrain    int     `json:"av1_film_grain,omitempty"`
	VerifyQuality   bool    `json:"verify_quality"`
	TargetVMAF      float64 `json:"target_vmaf,omitempty"`
	MinVMAF         float64 `json:"min_vmaf,omitempty"`
	NoVerifyQuality bool    `json:"-"` // runtime-only CLI override (--no-verify)
}

// Record represents a cache entry
type Record struct {
	OriginalSize  int64  `json:"original_size"`
	ConvertedSize int64  `json:"converted_size,omitempty"`
	Output        string `json:"output,omitempty"`
	Note          string `json:"note,omitempty"`
	Error         string `json:"error,omitempty"`

	SourceCodec            string  `json:"source_codec,omitempty"`
	TargetCodec            string  `json:"target_codec,omitempty"`
	SourceContainer        string  `json:"source_container,omitempty"`
	SourcePath             string  `json:"source_path,omitempty"`
	Width                  int     `json:"width,omitempty"`
	Height                 int     `json:"height,omitempty"`
	DurationSecs           float64 `json:"duration_secs,omitempty"`
	ConvertedAt            string  `json:"converted_at,omitempty"`
	ConversionDurationSecs float64 `json:"conversion_duration_secs,omitempty"`
	EffectiveCRF           int     `json:"effective_crf,omitempty"`
	VMAFScore              float64 `json:"vmaf_score,omitempty"`
	VMAFMin                float64 `json:"vmaf_min,omitempty"`
	QualityMetric          string  `json:"quality_metric,omitempty"`

	// RunID associates this record with a row in the runs table. Zero means
	// "not part of a run" (e.g. discovery prescan or legacy data prior to
	// the runs feature). When non-zero it is persisted as conversions.run_id.
	RunID int64 `json:"run_id,omitempty"`
}

// Job represents a conversion job
type Job struct {
	FilePath        string
	BaseDir         string // User-provided input directory (dropped folder)
	DriveRoot       string
	FileHash        string
	OriginalSize    int64
	Width           int
	Height          int
	Format          string
	CodecID         string
	DurationSeconds float64
	FileNumber      int        // Current file number
	TotalFiles      int        // Total files to process
	FolderNumber    int        // Current folder number
	TotalFolders    int        // Total folders
	GPUIndex        int        // GPU index for multi-GPU encoding
	VideoInfo       *VideoInfo // Full stream info for smart codec decisions (may be nil)
}

// Stats tracks conversion statistics
type Stats struct {
	Mu              sync.Mutex
	FilesAnalyzed   int
	FilesProcessed  int
	FilesImproved   int
	FilesDiscarded  int
	FilesLowQuality int
	FilesSkipped    int
	SkipReasons     map[string]int // FilesSkipped by result code, see package outcome
	FilesErrored    int
	OriginalBytes   int64
	FinalBytes      int64
	VMAFSum         float64
	VMAFMin         float64
	VMAFCount       int
	TouchedDrives   map[string]bool
}

// IncrFilesAnalyzed safely increments FilesAnalyzed by 1.
func (s *Stats) IncrFilesAnalyzed() {
	s.Mu.Lock()
	s.FilesAnalyzed++
	s.Mu.Unlock()
}

// Check is how far Reforge is with what comes before the conversions: it looks
// for the videos, then reads each one to know whether it needs a conversion.
// The zero value means that this is over.
type Check struct {
	Searching bool   `json:"searching"` // still looking for videos: Done is the number found
	Done      int    `json:"done"`
	Total     int    `json:"total"`
	Name      string `json:"name"` // the video being read
	Read      int64  `json:"read"` // bytes of it read so far, 0 when only parts are read
	Size      int64  `json:"size"`
}

// AddSkipped counts a file that needs no conversion, for this reason.
func (s *Stats) AddSkipped(reason string) {
	s.Mu.Lock()
	s.FilesSkipped++
	if s.SkipReasons == nil {
		s.SkipReasons = map[string]int{}
	}
	s.SkipReasons[reason]++
	s.Mu.Unlock()
}

// NotConverted returns how many files were left as they were, and why.
func (s *Stats) NotConverted() (skipped map[string]int, rejected, failed int) {
	s.Mu.Lock()
	defer s.Mu.Unlock()
	return maps.Clone(s.SkipReasons), s.FilesDiscarded, s.FilesErrored
}

// IncrFilesErrored safely increments FilesErrored by 1.
func (s *Stats) IncrFilesErrored() {
	s.Mu.Lock()
	s.FilesErrored++
	s.Mu.Unlock()
}

// AddConverted records a completed conversion outcome.
// improved=true means the output was smaller than the input (kept);
// false means it was discarded.
func (s *Stats) AddConverted(improved bool, origBytes, finalBytes int64) {
	s.Mu.Lock()
	s.FilesProcessed++
	if improved {
		s.FilesImproved++
	} else {
		s.FilesDiscarded++
	}
	s.OriginalBytes += origBytes
	s.FinalBytes += finalBytes
	s.Mu.Unlock()
}

// AddTouchedDrive records that a drive root has been written to.
func (s *Stats) AddTouchedDrive(driveRoot string) {
	s.Mu.Lock()
	s.TouchedDrives[driveRoot] = true
	s.Mu.Unlock()
}

// AddQualityScore records a verified VMAF score for a kept conversion.
func (s *Stats) AddQualityScore(score, minScore float64) {
	if score <= 0 {
		return
	}
	s.Mu.Lock()
	s.VMAFSum += score
	if s.VMAFCount == 0 || (minScore > 0 && minScore < s.VMAFMin) {
		if minScore > 0 {
			s.VMAFMin = minScore
		} else {
			s.VMAFMin = score
		}
	}
	s.VMAFCount++
	s.Mu.Unlock()
}

// AddLowQuality records a conversion discarded because its VMAF score fell below min_vmaf.
func (s *Stats) AddLowQuality(origBytes int64) {
	s.Mu.Lock()
	s.FilesProcessed++
	s.FilesDiscarded++
	s.FilesLowQuality++
	s.OriginalBytes += origBytes
	s.FinalBytes += origBytes
	s.Mu.Unlock()
}

// AudioStream holds information about a single audio stream in a video file.
type AudioStream struct {
	CodecName string
	Channels  int
}

// SubtitleStream holds information about a single subtitle stream in a video file.
type SubtitleStream struct {
	CodecName string
}

// ColorInfo holds HDR/colour-space metadata from the primary video stream.
type ColorInfo struct {
	ColorPrimaries string // e.g. "bt2020", "bt709"
	ColorTransfer  string // e.g. "smpte2084", "arib-std-b67", "bt709"
	ColorSpace     string // e.g. "bt2020nc", "bt709"
	ColorRange     string // "tv" or "pc", empty when unknown
}

// VideoInfo holds media information about a video file
type VideoInfo struct {
	Format          string
	ContainerFormat string // FFprobe format.format_name (e.g. "mpegts", "mov,mp4,m4a,3gp,3g2,mj2")
	Width           int
	Height          int
	CodecID         string
	PixelFormat     string // e.g. "yuv420p", "yuv420p10le"
	VideoStreams    int    // number of video streams, cover art included
	HasRotation     bool   // the primary video stream carries a display matrix
	HasDolbyVision  bool
	Color           ColorInfo
	AudioStreams    []AudioStream
	SubtitleStreams []SubtitleStream
}
