package app

import (
	"strings"
	"sync"

	"github.com/ydakilux/reforge/internal/activity"
	cfgpkg "github.com/ydakilux/reforge/internal/config"
	"github.com/ydakilux/reforge/internal/i18n"
	"github.com/ydakilux/reforge/internal/types"
	"github.com/ydakilux/reforge/internal/webui"
)

// liveConfigStore manages thread-safe reads and atomic disk persistence of
// reforge.json from the embedded Web UI.
type liveConfigStore struct {
	mu     sync.RWMutex
	path   string
	cfg    types.Config
	bridge *activityBridge
}

func newLiveConfigStore(path string, initial types.Config, bridge *activityBridge) *liveConfigStore {
	return &liveConfigStore{
		path:   path,
		cfg:    initial,
		bridge: bridge,
	}
}

func (s *liveConfigStore) get() (types.Config, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	return s.cfg, nil
}

func (s *liveConfigStore) save(dto webui.ConfigDTO) (types.Config, bool, error) {
	s.mu.Lock()
	next := s.cfg
	prevAddr := next.Web.ListenAddr
	prevEnabled := next.Web.Enabled
	prevToken := next.Web.AuthToken

	if dto.VideoEncoder != "" {
		next.VideoEncoder = dto.VideoEncoder
	}
	if dto.QualityPreset != "" {
		next.QualityPreset = strings.ToLower(dto.QualityPreset)
	}
	next.AV1FilmGrain = dto.AV1FilmGrain
	if dto.MaxParallelJobs > 0 {
		next.MaxParallelJobs = clampParallelJobs(dto.MaxParallelJobs)
	}
	if dto.MaxEncodesPerGPU > 0 {
		next.MaxEncodesPerGPU = dto.MaxEncodesPerGPU
	}
	next.VerifyQuality = dto.VerifyQuality
	next.TargetVMAF = dto.TargetVMAF
	next.MinVMAF = dto.MinVMAF
	next.ExpressSetup = dto.ExpressSetup
	next.DefaultOutputDrive = strings.TrimSpace(dto.DefaultOutputDrive)
	next.BypassByDefault = dto.BypassByDefault
	next.ForceHevcByDefault = dto.ForceHevcByDefault
	next.ForceAV1ByDefault = dto.ForceAV1ByDefault
	next.UsePartialHash = dto.UsePartialHash
	next.DisableHWDecode = dto.DisableHWDecode
	next.Activity.Mode = string(activity.NormalizeMode(dto.ActivityMode))
	next.Activity.IdleMinutes = dto.IdleMinutes
	next.Web.Enabled = dto.WebEnabled
	if addr := strings.TrimSpace(dto.WebListenAddr); addr != "" {
		next.Web.ListenAddr = addr
	}
	next.Web.NoPINLocal = dto.NoPINLocal
	next.Web.NoPINTailscale = dto.NoPINTailscale
	next.Notify.Enabled = dto.NotifyEnabled
	next.Notify.Topic = dto.NotifyTopic
	if dto.ClearAuthToken {
		next.Web.AuthToken = ""
	} else if dto.NewAuthToken != "" {
		next.Web.AuthToken = dto.NewAuthToken
	}

	cfgpkg.ApplyGPUDefaults(&next)
	cfgpkg.ApplyQualityDefaults(&next)
	cfgpkg.ApplyWebDefaults(&next)
	cfgpkg.ApplyActivityDefaults(&next)

	if err := cfgpkg.SaveConfig(s.path, next); err != nil {
		s.mu.Unlock()
		return types.Config{}, false, err
	}
	s.cfg = next
	bridge := s.bridge
	s.mu.Unlock()

	if bridge != nil {
		_, _ = bridge.configure(next.Activity.Mode, next.Activity.IdleMinutes)
	}
	restartReq := next.Web.ListenAddr != prevAddr || next.Web.Enabled != prevEnabled || next.Web.AuthToken != prevToken
	return next, restartReq, nil
}

// setLanguage saves the display language and applies it at once.
func (s *liveConfigStore) setLanguage(lang string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := s.cfg
	next.Language = lang
	if err := cfgpkg.SaveConfig(s.path, next); err != nil {
		return err
	}
	s.cfg = next
	i18n.Set(lang)
	return nil
}
