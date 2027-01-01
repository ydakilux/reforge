// Package config handles loading, creating, migrating, and validating the JSON configuration file.
package config

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/ydakilux/reforge/internal/types"
)

// ValidEncoders returns the list of accepted encoder names.
// Returned as a fresh slice so callers cannot mutate the canonical list.
func ValidEncoders() []string {
	return []string{
		"auto", "auto_hevc", "auto_av1",
		"hevc_nvenc", "hevc_amf", "hevc_qsv", "libx265",
		"av1_nvenc", "av1_amf", "av1_qsv", "libsvtav1",
	}
}

// ValidQualityPresets returns the list of accepted quality preset names.
func ValidQualityPresets() []string {
	return []string{"auto_vmaf", "high_quality", "balanced", "space_saver"}
}

// ExeName appends ".exe" to name on Windows, returns name unchanged elsewhere.
func ExeName(name string) string {
	if runtime.GOOS == "windows" {
		return name + ".exe"
	}
	return name
}

// legacyConfig captures pre-SeqConfig flat fields so LoadConfig can migrate
// old JSON files transparently.
type legacyConfig struct {
	ServerURL  string `json:"server_url"`
	APIKey     string `json:"api_key"`
	SeqEnabled bool   `json:"seq_enabled"`
}

// LoadConfig reads the JSON configuration from path, applying any pending
// migrations (legacy Seq fields, missing extensions, stale benchmark_cache).
// If path does not exist, a default config is created and returned.
func LoadConfig(path string) (types.Config, error) {
	if _, err := os.Stat(path); os.IsNotExist(err) {
		return CreateDefaultConfig(path)
	}

	data, err := os.ReadFile(path)
	if err != nil {
		return types.Config{}, err
	}
	var cfg types.Config
	if err := json.Unmarshal(data, &cfg); err != nil {
		return types.Config{}, err
	}
	if cfg.VideoEncoder == "" {
		cfg.VideoEncoder = "auto"
	}
	if err := ValidateEncoder(cfg.VideoEncoder); err != nil {
		return types.Config{}, err
	}

	// Default verify_quality, web server, and user-activity settings when omitted
	// from legacy config files, without triggering a file rewrite on their own.
	var rawKeys map[string]json.RawMessage
	if err := json.Unmarshal(data, &rawKeys); err == nil {
		if _, hasVerify := rawKeys["verify_quality"]; !hasVerify {
			cfg.VerifyQuality = true
		}
		if _, hasWeb := rawKeys["web"]; !hasWeb {
			cfg.Web.Enabled = true
			cfg.Web.ListenAddr = DefaultWebListenAddr
		}
		if _, hasActivity := rawKeys["activity"]; !hasActivity {
			cfg.Activity.Mode = "eco"
			cfg.Activity.IdleMinutes = 3
		}
		if _, hasExpress := rawKeys["express_setup"]; !hasExpress {
			cfg.ExpressSetup = true
		}
	}
	ApplyQualityDefaults(&cfg)
	ApplyWebDefaults(&cfg)
	ApplyActivityDefaults(&cfg)

	migrated := migrate(&cfg, data)
	if migrated {
		if err := writeConfig(path, cfg); err != nil {
			// Non-fatal: return the migrated config even if we can't persist it.
			fmt.Fprintf(os.Stderr, "WARNING: could not persist config migration: %v\n", err)
		}
	}

	return cfg, nil
}

// migrate applies any pending in-place migrations to cfg, using the raw JSON
// bytes to detect which legacy fields were present. Returns true if anything
// was changed.
func migrate(cfg *types.Config, raw []byte) bool {
	changed := false

	// ── Migration 1: flat Seq fields → cfg.Seq struct ───────────────────────
	// If the new "seq" object is at its zero value but the old flat keys exist
	// in the JSON, promote them.
	if cfg.Seq == (types.SeqConfig{}) {
		var leg legacyConfig
		if err := json.Unmarshal(raw, &leg); err == nil {
			if leg.ServerURL != "" || leg.APIKey != "" || leg.SeqEnabled {
				cfg.Seq = types.SeqConfig{
					Enabled:   leg.SeqEnabled,
					ServerURL: leg.ServerURL,
					APIKey:    leg.APIKey,
				}
				changed = true
			}
		}
	}

	// ── Migration 2: ensure known extensions are present ────────────────────
	// Add any extension from the canonical default list that is missing from
	// the user's list, preserving their custom entries and order.
	for _, ext := range defaultExtensions() {
		if !containsExt(cfg.FileExtensions, ext) {
			cfg.FileExtensions = append(cfg.FileExtensions, ext)
			changed = true
		}
	}

	// ── Migration 3: strip legacy benchmark_cache key from config file ───────
	// Older versions wrote benchmark results directly into the config JSON.
	// The benchmark subsystem now uses a separate benchmark_cache.json file.
	// Detect the stale key and trigger a rewrite so it disappears.
	var rawMap map[string]json.RawMessage
	if err := json.Unmarshal(raw, &rawMap); err == nil {
		if _, hasBench := rawMap["benchmark_cache"]; hasBench {
			changed = true // rewrite will serialise cfg which has no such field
		}
	}

	return changed
}

// defaultExtensions returns the canonical set of extensions every config
// should have. New entries added here are automatically migrated into old
// config files on next load.
func defaultExtensions() []string {
	return []string{".MOV", ".AVI", ".MKV", ".MP4", ".WMV", ".M4V", ".FLV", ".F4V", ".MPG", ".ASF", ".TS", ".M2TS", ".VID", ".WEBM"}
}

// containsExt reports whether ext (case-insensitive) is in list.
func containsExt(list []string, ext string) bool {
	upper := strings.ToUpper(ext)
	for _, e := range list {
		if strings.ToUpper(e) == upper {
			return true
		}
	}
	return false
}

// CreateDefaultConfig writes a new config file at path with sensible defaults and returns the resulting Config.
func CreateDefaultConfig(path string) (types.Config, error) {
	cfg := types.Config{
		Seq: types.SeqConfig{
			Enabled:   false,
			ServerURL: "http://localhost:5341/",
			APIKey:    "",
		},
		Web: types.WebConfig{
			Enabled:    true,
			ListenAddr: DefaultWebListenAddr,
			AuthToken:  "",
		},
		Activity: types.ActivityConfig{
			Mode:        "eco",
			IdleMinutes: 3,
		},
		UsePartialHash:     true,
		MaxQueueSize:       3,
		MaxParallelJobs:    1,
		ExpressSetup:       true,
		DefaultOutputDrive: "",
		FFmpegPath:         defaultFFmpegPath(),
		FFprobePath:        "",
		TempDirectory:      "",
		VideoEncoder:       "auto",
		QualityPreset:      "auto_vmaf",
		CustomQualitySD:    0,
		CustomQuality720p:  0,
		CustomQuality1080p: 0,
		CustomQuality4K:    0,
		AV1FilmGrain:       0,
		VerifyQuality:      true,
		TargetVMAF:         95.0,
		MinVMAF:            92.0,
		FileExtensions:     defaultExtensions(),
		LogLevel:           "INFO",
	}
	if err := writeConfig(path, cfg); err != nil {
		return types.Config{}, err
	}
	return cfg, nil
}

// defaultFFmpegPath returns the platform-appropriate default ffmpeg path.
// Returns an empty string on non-Windows so the tool falls back to PATH lookup.
func defaultFFmpegPath() string {
	if runtime.GOOS == "windows" {
		return `ffmpeg\bin\ffmpeg.exe`
	}
	return "" // rely on PATH: ffmpeg
}

// SavedLanguage returns the language setting of the config file at path, or ""
// when there is none. Unlike LoadConfig, it never creates or changes the file.
func SavedLanguage(path string) string {
	data, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	var cfg struct {
		Language string `json:"language"`
	}
	if json.Unmarshal(data, &cfg) != nil {
		return ""
	}
	return cfg.Language
}

// SaveConfig serialises cfg to path atomically (write to .tmp then rename).
func SaveConfig(path string, cfg types.Config) error {
	return writeConfig(path, cfg)
}

// writeConfig serialises cfg to path atomically (write to .tmp then rename).
// Only the owner may read the file: it can hold the web token and the Seq API key.
func writeConfig(path string, cfg types.Config) error {
	data, err := json.MarshalIndent(cfg, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, data, 0600); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// ValidateEncoder returns an error if encoder is not in the set returned by ValidEncoders.
func ValidateEncoder(encoder string) error {
	if encoder == "" {
		return nil
	}
	for _, valid := range ValidEncoders() {
		if encoder == valid {
			return nil
		}
	}
	return fmt.Errorf("invalid video encoder %q; valid options: %s", encoder, strings.Join(ValidEncoders(), ", "))
}

// ResolveExecutable resolves the path to an executable. It first checks the
// config-supplied path (absolute or relative to execDir); if not found or empty,
// it falls back to exec.LookPath.
func ResolveExecutable(configPath, exeName, execDir string) string {
	if configPath == "" {
		exe, _ := exec.LookPath(exeName)
		return exe
	}

	var path string
	if filepath.IsAbs(configPath) {
		path = configPath
	} else {
		path = filepath.Join(execDir, configPath)
	}

	if _, err := os.Stat(path); err == nil {
		return path
	}

	exe, _ := exec.LookPath(exeName)
	return exe
}

// ApplyGPUDefaults sets default values for GPU-related config fields.
// Only sets defaults when fields are at their zero value.
func ApplyGPUDefaults(cfg *types.Config) {
	if cfg.MaxEncodesPerGPU == 0 {
		cfg.MaxEncodesPerGPU = 2
	}
	if cfg.MaxParallelJobs == 0 {
		cfg.MaxParallelJobs = 1
	}
}

// DefaultWebListenAddr is the default TCP bind address for the remote Web UI server.
// It is reachable from this machine only; use 0.0.0.0 to open it to the network.
const DefaultWebListenAddr = "127.0.0.1:8300"

// ApplyWebDefaults ensures Web.ListenAddr has a valid default when empty.
func ApplyWebDefaults(cfg *types.Config) {
	if cfg == nil {
		return
	}
	if strings.TrimSpace(cfg.Web.ListenAddr) == "" {
		cfg.Web.ListenAddr = DefaultWebListenAddr
	}
}

// ApplyActivityDefaults normalizes user-activity throttling mode and idle timeout bounds.
func ApplyActivityDefaults(cfg *types.Config) {
	if cfg == nil {
		return
	}
	switch strings.ToLower(strings.TrimSpace(cfg.Activity.Mode)) {
	case "off", "none", "disabled", "full":
		cfg.Activity.Mode = "off"
	case "pause", "auto_pause", "autopause":
		cfg.Activity.Mode = "pause"
	default:
		cfg.Activity.Mode = "eco"
	}
	if cfg.Activity.IdleMinutes <= 0 {
		cfg.Activity.IdleMinutes = 3
	}
	if cfg.Activity.IdleMinutes > 120 {
		cfg.Activity.IdleMinutes = 120
	}
}

// ApplyQualityDefaults sets sensible defaults and bounds for quality/VMAF and AV1 grain settings.
func ApplyQualityDefaults(cfg *types.Config) {
	if cfg.TargetVMAF <= 0 {
		cfg.TargetVMAF = 95.0
	}
	if cfg.TargetVMAF > 99.5 {
		cfg.TargetVMAF = 99.5
	}
	if cfg.MinVMAF <= 0 {
		cfg.MinVMAF = 92.0
	}
	if cfg.AV1FilmGrain < 0 {
		cfg.AV1FilmGrain = 0
	}
	if cfg.AV1FilmGrain > 50 {
		cfg.AV1FilmGrain = 50
	}
}

// CustomQualityForWidth returns the configured custom quality override for the
// resolution band matching width, or 0 when no custom override is set.
func CustomQualityForWidth(cfg *types.Config, width int) int {
	if cfg == nil {
		return 0
	}
	switch {
	case width <= 1024:
		return cfg.CustomQualitySD
	case width <= 1280:
		return cfg.CustomQuality720p
	case width <= 1920:
		return cfg.CustomQuality1080p
	default:
		return cfg.CustomQuality4K
	}
}
