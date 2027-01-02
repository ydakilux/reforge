// Package outcome explains the result codes of the history, such as
// move_failed, in words that do not need technical knowledge.
package outcome

import (
	"strings"

	"github.com/ydakilux/reforge/internal/i18n"
)

type text struct{ label, help string }

var texts = map[string]text{
	"not_beneficial": {i18n.N("No gain"), i18n.N("The new file was not smaller, so Reforge deleted it. The original has not changed. There is nothing to do.")},
	"low_quality":    {i18n.N("Quality too low"), i18n.N("The new file looked less good than the minimum in Settings, so Reforge deleted it. The original has not changed. To try again, choose a higher quality and “Retry only the rejected videos”.")},
	"already_hevc":   {i18n.N("Already H.265"), i18n.N("This video is already in H.265, so this run to H.265 left it as it is. To make it smaller, choose AV1.")},
	"already_av1":    {i18n.N("Already AV1"), i18n.N("This video already has a modern format. There is nothing to do.")},
	"dolby_vision":   {i18n.N("Dolby Vision"), i18n.N("This video has Dolby Vision colors, which a conversion would lose. Reforge leaves it as it is.")},

	"incomplete":          {i18n.N("Part of the video is missing"), i18n.N("The new file was shorter than it should be, so Reforge deleted it. The original has not changed, but it is probably damaged or its download did not finish. Play it to the end to check.")},
	"corrupt_stream":      {i18n.N("Damaged video"), i18n.N("Part of this video is damaged and cannot be converted. The original has not changed. Play it to check, and copy or download it again if you can.")},
	"probe_failed":        {i18n.N("Video cannot be read"), i18n.N("Reforge cannot read this file. It is probably damaged, or its download or copy has not finished. The file has not changed. Check that it plays.")},
	"no_video_track":      {i18n.N("No picture in this file"), i18n.N("This file contains no video, perhaps only sound. It has not changed. There is nothing to do.")},
	"gpu_error":           {i18n.N("Graphics card problem"), i18n.N("The graphics card stopped working during this video. The original has not changed. Convert it again. If it happens often, restart the PC and update the driver of the card.")},
	"move_failed":         {i18n.N("New file could not be saved"), i18n.N("The video was converted, but the new file could not be put in its folder. The original has not changed. Check that the drive is connected and not full, then convert it again.")},
	"mkdir_final_failed":  {i18n.N("Output folder could not be created"), i18n.N("Reforge could not create the folder for the new file. The original has not changed. Check that the drive is connected and that you may write to it, then convert the video again.")},
	"mkdir_temp_failed":   {i18n.N("Working folder could not be created"), i18n.N("Reforge could not create its working folder. The original has not changed. Check that the drive is connected and that you may write to it, then convert the video again.")},
	"empty_output":        {i18n.N("The conversion gave nothing"), i18n.N("The conversion ended without a usable file. The original has not changed. Convert it again. If it fails again, the video is probably damaged.")},
	"stat_temp_failed":    {i18n.N("New file disappeared"), i18n.N("The new file disappeared before it was saved. An antivirus may have removed it, or the drive was disconnected. The original has not changed. Convert it again.")},
	"cpu_encoder_missing": {i18n.N("FFmpeg is incomplete"), i18n.N("The FFmpeg on this PC cannot convert to this format. The original has not changed. Install the full version of FFmpeg.")},
	"stat_failed":         {i18n.N("File not found"), i18n.N("The file was moved, deleted, or its drive was disconnected before its turn.")},
	"hash_failed":         {i18n.N("File cannot be read"), i18n.N("Reforge cannot read this file. Another program may be using it, or its drive was disconnected. The file has not changed.")},
	"disk_full":           {i18n.N("Drive full"), i18n.N("There was no space left for the new file. The original has not changed. Free some space, then convert it again.")},
	"denied":              {i18n.N("Access refused"), i18n.N("Windows does not let Reforge read or write this file. The original has not changed. Check the permissions of the folder.")},
	"memory":              {i18n.N("Not enough memory"), i18n.N("The PC or its graphics card had no memory left. The original has not changed. Lower “Files at once” in Settings, then convert it again.")},
	"failed":              {i18n.N("Conversion failed"), i18n.N("FFmpeg could not convert this video. The original has not changed. Convert it again. If it fails again, the video is probably damaged or of an unusual kind.")},

	"cached":          {i18n.N("Already converted"), i18n.N("An earlier run converted this video. There is nothing to do.")},
	"own_output":      {i18n.N("Made by Reforge"), i18n.N("This file is itself the result of a conversion. There is nothing to do.")},
	"rejected_before": {i18n.N("Rejected by an earlier run"), i18n.N("An earlier conversion gave no gain or not enough quality. To try again, choose “Retry only the rejected videos”.")},
	"not_rejected":    {i18n.N("Not rejected before"), i18n.N("This run only retries the videos that an earlier run rejected, and this is not one of them.")},
	"duplicate":       {i18n.N("Same content as another file"), i18n.N("Another video of this run has exactly the same content, so only that one is converted.")},
}

// codes that FFmpeg messages stand for.
var messages = []struct{ contains, code string }{
	{"no space left", "disk_full"},
	{"permission denied", "denied"},
	{"out of memory", "memory"},
	{"cannot allocate memory", "memory"},
	{"no such file", "stat_failed"},
	{"moov atom not found", "probe_failed"},
	{"invalid data found", "corrupt_stream"},
	{"error while decoding", "corrupt_stream"},
	{"unknown encoder", "cpu_encoder_missing"},
	{"output cannot be read", "empty_output"},
}

// split separates a stored result into its code and a technical detail. Results
// that start with no known code are messages of FFmpeg.
func split(result string) (code, detail string) {
	code, detail, _ = strings.Cut(result, ":")
	if _, ok := texts[code]; ok {
		return code, strings.TrimSpace(detail)
	}
	lower := strings.ToLower(result)
	for _, m := range messages {
		if strings.Contains(lower, m.contains) {
			return m.code, result
		}
	}
	return "failed", result
}

// Code is the result without its technical detail.
func Code(result string) string {
	code, _ := split(result)
	return code
}

// Label names a result in a few words.
func Label(result string) string {
	if result == "" || result == "legacy" {
		return result
	}
	code, _ := split(result)
	return i18n.T(texts[code].label)
}

// Help says what happened, whether the video is safe and what to do, or "" when
// there is nothing to add to the label.
func Help(result string) string {
	if result == "" || result == "legacy" {
		return ""
	}
	code, detail := split(result)
	help := i18n.T(texts[code].help)
	if help != "" && detail != "" {
		help += " " + i18n.T("Technical detail: %s", detail)
	}
	return help
}
