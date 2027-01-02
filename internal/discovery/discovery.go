// Package discovery walks input paths and produces conversion Jobs into the pipeline.
package discovery

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/sirupsen/logrus"

	cfgpkg "github.com/ydakilux/reforge/internal/config"
	"github.com/ydakilux/reforge/internal/converter"
	"github.com/ydakilux/reforge/internal/database"
	"github.com/ydakilux/reforge/internal/encoder"
	"github.com/ydakilux/reforge/internal/ffmpeg"
	"github.com/ydakilux/reforge/internal/fileutil"
	"github.com/ydakilux/reforge/internal/i18n"
	"github.com/ydakilux/reforge/internal/outcome"
	"github.com/ydakilux/reforge/internal/pipeline"
	"github.com/ydakilux/reforge/internal/types"
)

// pathKey normalises a path for duplicate detection (case-insensitive on Windows).
func pathKey(p string) string {
	p = filepath.Clean(p)
	if runtime.GOOS == "windows" {
		return strings.ToLower(p)
	}
	return p
}

// isOutputArtifact reports whether name is the converter's own output folder.
// Walking into it would rediscover converted files and partial __tmp__ files.
func isOutputArtifact(name string) bool {
	return strings.EqualFold(name, converter.OutputDirName)
}

// DiscoverFiles walks paths and returns all matching video files with their
// base directories. The base directory is the user-provided input path.
// The REFORGED output folder is never descended into, and a file reachable
// from several overlapping input paths is returned only once (first base wins).
// It returns nothing when ctx ends first.
func DiscoverFiles(ctx context.Context, paths []string, extensions []string, log *logrus.Logger, onFound ...func(n int)) ([]string, map[string]string) {
	type found struct {
		files []string
		bases map[string]string
	}
	result, err := fileutil.Interruptible(ctx, func() (found, error) {
		files, bases := walkInputs(ctx, paths, extensions, log, onFound)
		return found{files, bases}, ctx.Err()
	})
	if err != nil {
		return nil, nil
	}
	return result.files, result.bases
}

func walkInputs(ctx context.Context, paths []string, extensions []string, log *logrus.Logger, onFound []func(n int)) ([]string, map[string]string) {
	var files []string
	fileToBaseDir := make(map[string]string)
	extMap := make(map[string]bool)
	for _, ext := range extensions {
		extMap[strings.ToLower(ext)] = true
	}

	seen := make(map[string]bool)
	addFile := func(path, baseDir string) {
		key := pathKey(path)
		if seen[key] {
			return
		}
		seen[key] = true
		files = append(files, path)
		for _, report := range onFound {
			report(len(files))
		}
		fileToBaseDir[path] = baseDir
	}

	for _, p := range paths {
		if ctx.Err() != nil {
			break
		}
		absPath, err := filepath.Abs(p)
		if err != nil {
			log.Warn(i18n.T("Reforge cannot open %s: %s. It is left out.", p, fileutil.Reason(err)))
			continue
		}

		info, err := os.Stat(absPath)
		if err != nil {
			log.Warn(i18n.T("Reforge cannot open %s: %s. It is left out.", absPath, fileutil.Reason(err)))
			continue
		}

		if info.IsDir() {
			walkErr := filepath.Walk(absPath, func(path string, info os.FileInfo, err error) error {
				if ctx.Err() != nil {
					return filepath.SkipAll
				}
				if err != nil {
					// Unreadable entry (permissions, vanished file...): keep walking
					// but make the gap visible instead of silently skipping it.
					log.Warn(i18n.T("Reforge cannot open %s: %s. It is left out.", path, fileutil.Reason(err)))
					return nil
				}
				if info.IsDir() {
					if path != absPath && isOutputArtifact(info.Name()) {
						return filepath.SkipDir
					}
					return nil
				}
				if extMap[strings.ToLower(filepath.Ext(path))] {
					addFile(path, absPath)
				}
				return nil
			})
			if walkErr != nil {
				log.Warn(i18n.T("Reforge could not look through all of %s: %s. Some videos may be missing.", absPath, fileutil.Reason(walkErr)))
			}
		} else {
			if extMap[strings.ToLower(filepath.Ext(absPath))] {
				addFile(absPath, filepath.Dir(absPath))
			}
		}
	}

	return files, fileToBaseDir
}

// ProducerConfig holds everything the producer needs to analyse files and
// enqueue jobs — all values are read-only during the run.
type ProducerConfig struct {
	Config      *types.Config
	ExecDir     string
	DB          database.Store
	Stats       *types.Stats
	FFprobePath string // resolved ffprobe path (may be empty → resolves from ffmpeg dir)
	Log         *logrus.Logger
	GPUAssigner *pipeline.GPUAssigner
	// TargetCodec is the codec family being produced ("hevc" or "av1"). Empty defaults to "hevc".
	TargetCodec encoder.CodecFamily
	// ForceAV1 allows re-compressing files that are already encoded in AV1 when TargetCodec == CodecAV1.
	ForceAV1 bool
	// RetryRejected limits the run to files whose earlier conversion was
	// discarded. It takes precedence over bypass, which would redo good ones too.
	RetryRejected bool
	// DoneSince, when set, continues a run that started then: a file with a result
	// since that time is skipped, also with bypass or RetryRejected.
	DoneSince time.Time
	// RunID, when non-zero, is stamped onto every conversion record this
	// producer writes (currently only the "already_hevc" prescan rows).
	// Leaving it zero preserves the pre-runs behaviour of writing run_id
	// NULL — but in that case the next launch's migration will synthesise a
	// "legacy" run for these rows, so callers should always pass the
	// current run id when one exists.
	RunID int64
	// OnFileSkipped is called for every file that will not be encoded, because it
	// needs no conversion or cannot be read, so that callers can take it out of
	// the progress. sizeBytes is the file size (0 if unknown). May be nil.
	OnFileSkipped func(sizeBytes int64)
	// OnFileStatus is an optional observer notified as each numbered file moves
	// through prescan ("analyzing", "ready", "skipped", "error").
	OnFileStatus func(fileNum int, status, detail string, heightP int)
	// OnDuplicate tells which file has the same content as a skipped one. May be nil.
	OnDuplicate func(fileNum int, sameAs string)
	// OnCheck follows the analysis of the files, a few times per second. May be nil.
	OnCheck func(types.Check)
}

// checkInterval is the time between two reports of the analysis.
const checkInterval = 200 * time.Millisecond

// OrderedFolder groups discovered file paths by sorted parent folder name,
// matching the exact traversal order used by [Produce].
type OrderedFolder struct {
	Name  string
	Files []string
}

// OrderFilesByFolder groups and sorts files into the exact deterministic order
// in which [Produce] assigns FileNumber 1..N.
func OrderFilesByFolder(files []string) []OrderedFolder {
	folderMap := make(map[string][]string)
	for _, filePath := range files {
		driveRoot := fileutil.GetDriveRoot(filePath)
		parentFolder := fileutil.GetParentFolderName(filePath, driveRoot)
		folderMap[parentFolder] = append(folderMap[parentFolder], filePath)
	}
	folders := make([]string, 0, len(folderMap))
	for folder := range folderMap {
		folders = append(folders, folder)
	}
	sort.Slice(folders, func(i, j int) bool {
		return strings.ToLower(folders[i]) < strings.ToLower(folders[j])
	})

	out := make([]OrderedFolder, 0, len(folders))
	for _, f := range folders {
		list := folderMap[f]
		sort.Slice(list, func(i, j int) bool {
			return strings.ToLower(list[i]) < strings.ToLower(list[j])
		})
		out = append(out, OrderedFolder{Name: f, Files: list})
	}
	return out
}

// Produce analyses files, filters already-processed ones, and submits Jobs to
// the pipeline. It calls pipe.Wait() when done. Run in a goroutine.
//
// The analysis does not wait for the encoder, so that the number of files to
// encode, and with it the remaining time, is known early.
func Produce(files []string, fileToBaseDir map[string]string, pipe *pipeline.Pipeline, bypass, forceHevc bool, cfg ProducerConfig) {
	defer pipe.Wait()

	ctx, cancel := context.WithCancel(pipe.Controller().Stopping())
	jobs := make(chan types.Job, len(files)) // never full: scanFiles cannot block on it
	go func() {
		defer close(jobs)
		scanFiles(ctx, files, fileToBaseDir, pipe.Controller(), bypass, forceHevc, cfg, jobs)
	}()

	for job := range jobs {
		if pipe.Controller().IsFileSkipped(job.FileNumber) {
			cfg.Log.Info(i18n.T("Skipping %s (removed from queue)", filepath.Base(job.FilePath)))
			continue
		}
		if err := pipe.Submit(job); err != nil {
			cfg.Log.Info(i18n.T("Stopping file scan: %v", err))
			break
		}
	}
	cancel()
	for range jobs { // wait for the scan: it uses the database, which closes after the run
	}
}

// scanFiles analyses files in order and sends those to encode to jobs. It stops
// early when ctx is done or the run is told to stop.
func scanFiles(ctx context.Context, files []string, fileToBaseDir map[string]string, ctrl *pipeline.Controller, bypass, forceHevc bool, cfg ProducerConfig, jobs chan<- types.Job) {
	notifySkipped := func(size int64) {
		if cfg.OnFileSkipped != nil {
			cfg.OnFileSkipped(size)
		}
	}
	notifyStatus := func(num int, status, detail string, heightP int) {
		if cfg.OnFileStatus != nil {
			cfg.OnFileStatus(num, status, detail, heightP)
		}
	}
	skip := func(num int, reason string, heightP int, size int64) {
		cfg.Stats.AddSkipped(reason)
		notifyStatus(num, "skipped", reason, heightP)
		notifySkipped(size)
	}

	var (
		checkMu   sync.Mutex // a read that was given up can still report
		lastCheck time.Time
		ended     bool
	)
	notifyCheck := func(c types.Check) {
		checkMu.Lock()
		defer checkMu.Unlock()
		if !ended && cfg.OnCheck != nil && (c == types.Check{} || time.Since(lastCheck) >= checkInterval) {
			lastCheck = time.Now()
			cfg.OnCheck(c)
		}
	}
	defer func() {
		notifyCheck(types.Check{})
		checkMu.Lock()
		ended = true
		checkMu.Unlock()
	}()
	mediaInfo := func(filePath, ffprobeExe string) (*types.VideoInfo, error) {
		return fileutil.Interruptible(ctx, func() (*types.VideoInfo, error) {
			return ffmpeg.GetMediaInfo(ctx, filePath, ffprobeExe)
		})
	}

	ffprobeExe := ResolveFFprobeExe(cfg.Config, cfg.ExecDir)

	ordered := OrderFilesByFolder(files)

	seenHashes := make(map[string]string) // path of the first file with that content
	totalFolders := len(ordered)
	totalFiles := len(files)
	globalFileNumber := 0
	retried := 0

scan:
	for folderIdx, group := range ordered {
		folderNumber := folderIdx + 1
		folder := group.Name
		filesInFolder := group.Files

		cfg.Log.Info(i18n.T("\nProcessing folder %d/%d: %s (%d files)", folderNumber, totalFolders, folder, len(filesInFolder)))

		for _, filePath := range filesInFolder {
			// Stop scanning as soon as the user asked to stop: otherwise every
			// remaining file would still be hashed/probed (and written to the
			// DB) before the pipeline could drain.
			if !ctrl.WaitWhilePaused() || ctx.Err() != nil {
				cfg.Log.Info(i18n.T("Stop requested — ending file scan"))
				break scan
			}
			globalFileNumber++
			if ctrl.IsFileSkipped(globalFileNumber) {
				cfg.Log.Info(i18n.T("Skipping %s (removed from queue)", filepath.Base(filePath)))
				continue
			}
			notifyStatus(globalFileNumber, "analyzing", "", 0)
			cfg.Log.Debugf("[%d/%d] Analyzing: %s", globalFileNumber, totalFiles, filepath.Base(filePath))

			cfg.Stats.IncrFilesAnalyzed()

			info, err := fileutil.Interruptible(ctx, func() (os.FileInfo, error) { return os.Stat(filePath) })
			if ctx.Err() != nil {
				break scan
			}
			if err != nil {
				cfg.Log.Warn(i18n.T("Reforge cannot open %s: %s. It is left out.", filePath, fileutil.Reason(err)))
				cfg.Stats.IncrFilesErrored()
				notifyStatus(globalFileNumber, "error", "stat_failed", 0)
				notifySkipped(0)
				continue
			}

			driveRoot := fileutil.GetDriveRoot(filePath)
			cfg.Stats.AddTouchedDrive(driveRoot)

			check := types.Check{Done: globalFileNumber - 1, Total: totalFiles, Name: filepath.Base(filePath)}
			notifyCheck(check)

			// The hash reads 48 MB, or the whole file, which takes minutes from a
			// slow network drive. ffprobe reads much less, so ask it first whether
			// the format alone makes a conversion pointless.
			var videoInfo *types.VideoInfo
			if cfg.DB != nil && !cfg.RetryRejected && knownHash(ctx, filePath, cfg) == "" {
				videoInfo, _ = mediaInfo(filePath, ffprobeExe) // an error comes back below
				if ctx.Err() != nil {
					break scan
				}
				if reason := leaveAsIs(videoInfo, cfg.TargetCodec == encoder.CodecAV1, forceHevc, cfg.ForceAV1); reason != "" {
					key, err := cfg.DB.RecordedHash(context.Background(), filePath, info.Size())
					if err != nil || key == "" {
						key = fileutil.PathKey(filePath, info)
					}
					recordSkip(filePath, driveRoot, key, reason, videoInfo, info, cfg)
					skip(globalFileNumber, reason, videoInfo.Height, info.Size())
					continue
				}
			}

			fileHash, err := fileHashOf(ctx, filePath, cfg, func(read, total int64) error {
				check.Read, check.Size = read, total
				notifyCheck(check)
				return ctx.Err()
			})
			if ctx.Err() != nil {
				break scan
			}
			if err != nil {
				cfg.Log.Warn(i18n.T("Reforge cannot read %s: %s. It is left out.", filePath, fileutil.Reason(err)))
				cfg.Stats.IncrFilesErrored()
				notifyStatus(globalFileNumber, "error", "hash_failed", 0)
				notifySkipped(info.Size())
				continue
			}

			// Identical content already handled in this run: converting it again
			// is redundant and would share a temp file name.
			dupKey := driveRoot + "|" + fileHash
			if first, seen := seenHashes[dupKey]; seen {
				cfg.Log.Info(i18n.T("%s is left out: it has the same content as %s.", filePath, first))
				saveDuplicate(filePath, first, driveRoot, fileHash, info.Size(), cfg)
				if cfg.OnDuplicate != nil {
					cfg.OnDuplicate(globalFileNumber, first)
				}
				skip(globalFileNumber, "duplicate", 0, info.Size())
				continue
			}
			seenHashes[dupKey] = filePath

			// A converted file that took the place of its original.
			if cfg.DB != nil && !bypass {
				own, err := cfg.DB.IsOwnOutput(context.Background(), fileHash)
				if err != nil {
					cfg.Log.Warn(i18n.T("Reforge could not look up %s in the history: %s. It may convert this video again.", filePath, fileutil.Reason(err)))
				}
				if own {
					cfg.Log.Debugf("Skipping %s (made by Reforge)", filePath)
					skip(globalFileNumber, "own_output", 0, info.Size())
					continue
				}
			}

			targetAV1 := cfg.TargetCodec == encoder.CodecAV1
			forceHevc, forceAV1 := forceHevc, cfg.ForceAV1
			if (bypass || cfg.RetryRejected) && doneSince(cfg.DoneSince, driveRoot, fileHash, cfg) {
				cfg.Log.Debugf("Skipping %s (done before the restart)", filePath)
				skip(globalFileNumber, "cached", 0, info.Size())
				continue
			}
			if cfg.RetryRejected {
				if !rejectedEarlier(driveRoot, fileHash, filePath, cfg) {
					cfg.Log.Debugf("Skipping %s (not rejected by an earlier run)", filePath)
					skip(globalFileNumber, "not_rejected", 0, info.Size())
					continue
				}
				// A source that is already HEVC or AV1 was only tried because it
				// was forced then; asking for a retry covers it.
				forceHevc, forceAV1 = true, true
			} else if !bypass {
				rec, err := cfg.DB.GetRecord(context.Background(), driveRoot, fileHash)
				if err != nil {
					cfg.Log.Warn(i18n.T("Reforge could not look up %s in the history: %s. It may convert this video again.", filePath, fileutil.Reason(err)))
				}
				// An "already_hevc" note only means "skipped because HEVC"; it must not
				// block a run to AV1, or one that forces HEVC again.
				alreadyHEVCSkip := rec != nil && rec.Note == "already_hevc" && !targetAV1 && !forceHevc
				alreadyAV1Skip := rec != nil && rec.Note == "already_av1" && !(targetAV1 && forceAV1)
				dolbyVisionSkip := rec != nil && rec.Note == "dolby_vision"
				if rec != nil && (alreadyConverted(rec, driveRoot, fileHash, cfg) || alreadyHEVCSkip || alreadyAV1Skip || dolbyVisionSkip) {
					cfg.Log.Debugf("Skipping %s (already processed)", filePath)
					// A copy of a video that an earlier run converted.
					if rec.SourcePath != "" && pathKey(rec.SourcePath) != pathKey(filePath) {
						saveDuplicate(filePath, rec.SourcePath, driveRoot, fileHash, info.Size(), cfg)
					}
					reason := "cached"
					if database.IsSkipNote(rec.Note) {
						reason = rec.Note
					} else if database.IsDiscardNote(rec.Note) {
						reason = "rejected_before"
					}
					skip(globalFileNumber, reason, rec.Height, info.Size())
					continue
				}
			}

			if videoInfo == nil {
				videoInfo, err = mediaInfo(filePath, ffprobeExe)
			}
			if ctx.Err() != nil {
				break scan
			}
			if err != nil {
				cfg.Log.Error(filepath.Base(filePath) + ": " + outcome.Help("probe_failed"))
				if cfg.DB != nil {
					if dbErr := cfg.DB.UpdateRecord(context.Background(), driveRoot, fileHash, types.Record{
						OriginalSize: info.Size(),
						Error:        "probe_failed",
						SourcePath:   filePath,
						ConvertedAt:  time.Now().UTC().Format(time.RFC3339),
						RunID:        cfg.RunID,
					}); dbErr != nil {
						cfg.Log.Error(i18n.T("The result of %s could not be saved in the history: %s. The video itself is not affected.", filePath, fileutil.Reason(dbErr)))
					}
				}
				cfg.Stats.IncrFilesErrored()
				notifyStatus(globalFileNumber, "error", "probe_failed", 0)
				notifySkipped(info.Size())
				continue
			}
			if videoInfo == nil {
				cfg.Log.Error(filepath.Base(filePath) + ": " + outcome.Help("no_video_track"))
				if cfg.DB != nil {
					if dbErr := cfg.DB.UpdateRecord(context.Background(), driveRoot, fileHash, types.Record{
						OriginalSize: info.Size(),
						Error:        "no_video_track",
						SourcePath:   filePath,
						ConvertedAt:  time.Now().UTC().Format(time.RFC3339),
						RunID:        cfg.RunID,
					}); dbErr != nil {
						cfg.Log.Error(i18n.T("The result of %s could not be saved in the history: %s. The video itself is not affected.", filePath, fileutil.Reason(dbErr)))
					}
				}
				cfg.Stats.IncrFilesErrored()
				notifyStatus(globalFileNumber, "error", "no_video_track", 0)
				notifySkipped(info.Size())
				continue
			}

			if reason := leaveAsIs(videoInfo, targetAV1, forceHevc, forceAV1); reason != "" {
				recordSkip(filePath, driveRoot, fileHash, reason, videoInfo, info, cfg)
				skip(globalFileNumber, reason, videoInfo.Height, info.Size())
				continue
			}

			duration, _ := fileutil.Interruptible(ctx, func() (float64, error) {
				return ffmpeg.GetDuration(ctx, filePath, ffprobeExe, cfg.Log), nil
			})
			if ctx.Err() != nil {
				break scan
			}
			notifyStatus(globalFileNumber, "ready", strings.ToUpper(videoInfo.Format), videoInfo.Height)

			retried++
			jobs <- types.Job{
				FilePath:        filePath,
				BaseDir:         fileToBaseDir[filePath],
				DriveRoot:       driveRoot,
				FileHash:        fileHash,
				OriginalSize:    info.Size(),
				Width:           videoInfo.Width,
				Height:          videoInfo.Height,
				Format:          videoInfo.Format,
				CodecID:         videoInfo.CodecID,
				DurationSeconds: duration,
				FileNumber:      globalFileNumber,
				TotalFiles:      totalFiles,
				FolderNumber:    folderNumber,
				TotalFolders:    totalFolders,
				VideoInfo:       videoInfo,
				GPUIndex:        cfg.GPUAssigner.Next(),
			}
		}
	}
	if cfg.RetryRejected {
		cfg.Log.Info(i18n.T("Files rejected by an earlier run to try again: %d", retried))
	}
}

// saveDuplicate remembers a copy, so that the user can remove it later.
func saveDuplicate(path, sameAs, driveRoot, fileHash string, size int64, cfg ProducerConfig) {
	if cfg.DB == nil {
		return
	}
	if err := cfg.DB.SaveDuplicate(context.Background(), database.Duplicate{
		Path: path, SameAs: sameAs, FileHash: fileHash, DriveRoot: driveRoot, Size: size, RunID: cfg.RunID,
	}); err != nil {
		cfg.Log.Warnf("Duplicate %s not saved: %v", path, err)
	}
}

// rejectedEarlier reports whether an earlier run converted the file but did not
// keep the result, so that a retry with the target codec of cfg makes sense.
func rejectedEarlier(driveRoot, fileHash, filePath string, cfg ProducerConfig) bool {
	rec, err := cfg.DB.GetRecord(context.Background(), driveRoot, fileHash)
	if err != nil {
		cfg.Log.Warn(i18n.T("Reforge could not look up %s in the history: %s. It may convert this video again.", filePath, fileutil.Reason(err)))
	}
	if rec == nil {
		return false
	}
	targetAV1 := cfg.TargetCodec == encoder.CodecAV1
	if !targetAV1 && ffmpeg.IsAV1(rec.SourceCodec, rec.SourceCodec) {
		return false // AV1 is never converted to HEVC
	}
	if database.IsDiscardNote(rec.Note) {
		return true
	}
	// A discarded AV1 attempt does not replace the record of a kept HEVC output.
	if rec.Output == "" || !targetAV1 || rec.TargetCodec == string(encoder.CodecAV1) {
		return false
	}
	rejected, err := cfg.DB.WasRejectedWithCodec(context.Background(), driveRoot, fileHash, string(encoder.CodecAV1))
	if err != nil {
		cfg.Log.Warn(i18n.T("Reforge could not look up %s in the history: %s. It may convert this video again.", filePath, fileutil.Reason(err)))
	}
	return rejected
}

// alreadyConverted reports whether an earlier conversion makes a new one
// pointless. It does, unless the run targets a more efficient codec that was not
// tried yet: a file converted to HEVC is converted again to AV1, from the
// original, but never the other way round.
func alreadyConverted(rec *types.Record, driveRoot, fileHash string, cfg ProducerConfig) bool {
	if rec.Output == "" && !database.IsDiscardNote(rec.Note) {
		return false
	}
	// Records without a codec date from before AV1 support: they are HEVC.
	if cfg.TargetCodec != encoder.CodecAV1 || rec.TargetCodec == string(encoder.CodecAV1) {
		return true
	}
	// A discarded AV1 attempt does not replace the record of a kept HEVC output,
	// so look for it in the history too.
	tried, err := cfg.DB.WasTriedWithCodec(context.Background(), driveRoot, fileHash, string(encoder.CodecAV1))
	if err != nil {
		cfg.Log.Warn(i18n.T("Reforge could not look up %s in the history: %s. It may convert this video again.", rec.SourcePath, fileutil.Reason(err)))
	}
	return tried
}

// leaveAsIs returns why the format of a video alone makes a conversion
// pointless, as a result code, or "".
func leaveAsIs(v *types.VideoInfo, targetAV1, forceHevc, forceAV1 bool) string {
	switch {
	case v == nil:
		return ""
	case v.HasDolbyVision:
		return "dolby_vision"
	// AV1 to HEVC would be a step back.
	case ffmpeg.IsAV1(v.Format, v.CodecID) && (!targetAV1 || !forceAV1):
		return "already_av1"
	case ffmpeg.IsHEVC(v.Format, v.CodecID) && !targetAV1 && !forceHevc:
		return "already_hevc"
	}
	return ""
}

// recordSkip logs a video that leaveAsIs holds back and adds it to the history.
func recordSkip(filePath, driveRoot, fileHash, reason string, v *types.VideoInfo, info os.FileInfo, cfg ProducerConfig) {
	switch reason {
	case "dolby_vision":
		cfg.Log.Info(i18n.T("%s is left as it is: a conversion would lose its Dolby Vision colors.", filePath))
	case "already_av1":
		cfg.Log.Info(i18n.T("Skipping %s (already AV1)", filePath))
	default:
		cfg.Log.Info(i18n.T("Skipping %s (already HEVC)", filePath))
	}
	if err := cfg.DB.UpdateRecord(context.Background(), driveRoot, fileHash, types.Record{
		OriginalSize:    info.Size(),
		ConvertedSize:   info.Size(),
		Note:            reason,
		SourceCodec:     ffmpeg.ReadableCodec(v.Format, v.CodecID),
		SourceContainer: strings.ToLower(filepath.Ext(filePath)),
		SourcePath:      filePath,
		Width:           v.Width,
		Height:          v.Height,
		ConvertedAt:     time.Now().UTC().Format(time.RFC3339),
		RunID:           cfg.RunID,
	}); err != nil {
		cfg.Log.Warn(i18n.T("The result of %s could not be saved in the history: %s. The video itself is not affected.", filePath, fileutil.Reason(err)))
	}
}

// knownHash is the hash saved for a file that has not changed since, or "".
func knownHash(ctx context.Context, filePath string, cfg ProducerConfig) string {
	stamp, reliable := stampOf(ctx, filePath)
	if !reliable {
		return ""
	}
	known, err := cfg.DB.KnownHash(context.Background(), filePath, cfg.Config.UsePartialHash, stamp)
	if err != nil {
		cfg.Log.Debugf("No saved hash for %s: %v", filePath, err)
	}
	return known
}

// stampOf is fileutil.GetStamp, given up when ctx ends.
func stampOf(ctx context.Context, filePath string) (fileutil.Stamp, bool) {
	stamp, err := fileutil.Interruptible(ctx, func() (fileutil.Stamp, error) {
		stamp, ok := fileutil.GetStamp(filePath)
		if !ok {
			return stamp, errors.New("no reliable stamp")
		}
		return stamp, nil
	})
	return stamp, err == nil
}

// fileHashOf returns the hash of a file, without reading the file when it has
// not changed since its hash was saved.
func fileHashOf(ctx context.Context, filePath string, cfg ProducerConfig, onRead func(read, total int64) error) (string, error) {
	partial := cfg.Config.UsePartialHash
	read := func() (string, error) { return fileutil.GetFileHashProgress(filePath, partial, onRead) }
	if cfg.DB == nil {
		return fileutil.Interruptible(ctx, read)
	}
	stamp, reliable := stampOf(ctx, filePath)
	if reliable {
		known, err := cfg.DB.KnownHash(ctx, filePath, partial, stamp)
		if err != nil {
			cfg.Log.Debugf("No saved hash for %s: %v", filePath, err)
		}
		if known != "" {
			return known, nil
		}
	}
	hash, err := fileutil.Interruptible(ctx, read)
	if err != nil || !reliable {
		return hash, err
	}
	// Save the hash only if the file did not change while it was read.
	if after, ok := stampOf(ctx, filePath); ok && after == stamp {
		if err := cfg.DB.SaveHash(ctx, filePath, partial, stamp, hash); err != nil {
			cfg.Log.Debugf("Hash of %s not saved: %v", filePath, err)
		}
	}
	return hash, nil
}

// ResolveFFprobeExe finds the ffprobe executable from config or by locating it
// beside ffmpeg.
func ResolveFFprobeExe(cfg *types.Config, execDir string) string {
	ffprobeExe := cfgpkg.ResolveExecutable(cfg.FFprobePath, cfgpkg.ExeName("ffprobe"), execDir)
	if ffprobeExe == "" {
		ffmpegExe := cfgpkg.ResolveExecutable(cfg.FFmpegPath, cfgpkg.ExeName("ffmpeg"), execDir)
		ffprobeExe = filepath.Join(filepath.Dir(ffmpegExe), cfgpkg.ExeName("ffprobe"))
		if _, err := os.Stat(ffprobeExe); err != nil {
			ffprobeExe, _ = exec.LookPath(cfgpkg.ExeName("ffprobe"))
		}
	}
	return ffprobeExe
}

// doneSince reports whether the file has a result, other than an error, from
// start or later.
func doneSince(start time.Time, driveRoot, fileHash string, cfg ProducerConfig) bool {
	if start.IsZero() {
		return false
	}
	rec, err := cfg.DB.GetRecord(context.Background(), driveRoot, fileHash)
	if err != nil || rec == nil || rec.Error != "" {
		return false
	}
	done, err := time.Parse(time.RFC3339, rec.ConvertedAt)
	return err == nil && !done.Before(start)
}
