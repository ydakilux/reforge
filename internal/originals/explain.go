package originals

import (
	"path/filepath"

	"github.com/ydakilux/reforge/internal/fileutil"
	"github.com/ydakilux/reforge/internal/i18n"
)

// explain tells the user why an original was not moved, whether the videos are
// safe, and what to do next.
func explain(res Result) string {
	switch res.Reason {
	case "":
		return ""
	case ReasonBinFull:
		if !res.bin.Available {
			return explain(Result{Reason: ReasonNoBin})
		}
		return i18n.T("This video needs %s in the Recycle Bin of %s, which has %s left. Windows would delete it for good, so nothing was moved.",
			fileutil.FormatBytes(res.need), res.bin.Drive, fileutil.FormatBytes(res.bin.Room)) + " " + binTip(res.bin, res.need)
	case ReasonNoBin:
		return i18n.T("The drive of this original has no Recycle Bin, as on network drives and USB sticks, or it is turned off. The original could not be restored, so nothing was moved. Replace this video by hand, or turn the bin on in its Properties.")
	case ReasonInUse:
		return i18n.T("The original or the new file is open in another program, often a video player. Nothing was moved. Close that program, then try again.")
	case ReasonTaken:
		return i18n.T("Another file is already called %s in the folder of the original. Nothing was moved or overwritten. Rename or move that file, then try again.", res.Detail)
	case ReasonNoRoom:
		return i18n.T("The drive of the original has no room for the new file. Nothing was moved. Free some space on it, then try again.")
	case ReasonGone:
		return i18n.T("The original is no longer in its folder. There is nothing left to move.")
	case ReasonChanged:
		return i18n.T("The original was changed after the conversion, so the new file may not be the same video. Nothing was moved. Convert it again to replace it.")
	case ReasonCopyMissing:
		return i18n.T("The new file is no longer where Reforge saved it. The original was not touched. Put the new file back, or convert the video again.")
	case ReasonCopyChanged:
		return i18n.T("The new file was changed after the conversion. Nothing was moved. Watch it, and convert the video again if in doubt.")
	case ReasonLowQuality:
		return i18n.T("The quality of the new file is below the minimum in Settings. Nothing was moved. Convert the video again with a higher quality, or lower that minimum.")
	case ReasonOffline:
		return i18n.T("Reforge cannot reach one of the two files. Nothing was moved. Connect the drive or the network folder, then try again.")
	case ReasonCopyBad:
		return i18n.T("The check of the new file failed: %s. Nothing was moved. Keep the original, and watch the new file or convert the video again.", res.Detail)
	case ReasonDenied:
		return i18n.T("Windows does not let Reforge change these files. Both videos are safe. Check the permissions of the folder, and the ransomware protection of Windows.")
	case ReasonStuck:
		return i18n.T("Reforge stopped halfway and could not put everything back. Nothing was deleted: look for both videos in the folder of the original and in %s. Details: %s", outputDirName, res.Detail)
	case ReasonDeleted:
		return i18n.T("Windows deleted the original without using the Recycle Bin. The new file is safe, in %s. Check that it plays well, then try again to move it.", outputDirName)
	case ReasonUnknown:
		return i18n.T("This conversion is no longer in the history. Nothing was moved.")
	}
	return i18n.T("The system refused to move a file. Everything was put back and both videos are safe. Try again later. Details: %s", res.Detail)
}

// BinWarning says before a move that originals of this total size do not fit in
// the bin and what to do, or "" when they do.
func BinWarning(bin Bin, need int64) string {
	switch {
	case need <= 0 || bin.Available && (bin.Room < 0 || need <= bin.Room):
		return ""
	case !bin.Available:
		return i18n.T("%s has no Recycle Bin: its originals stay in place, because they could not be restored.", bin.Drive)
	}
	return i18n.T("%s: these originals need %s in the Recycle Bin, which has %s left. Those that do not fit stay as they are.",
		bin.Drive, fileutil.FormatBytes(need), fileutil.FormatBytes(bin.Room)) + " " + binTip(bin, need)
}

// binTip tells how to make room for need bytes.
func binTip(bin Bin, need int64) string {
	if need <= bin.Limit {
		return i18n.T("Empty the Recycle Bin, then try again.")
	}
	return i18n.T("Even empty, this bin holds only %s. To enlarge it, right-click the Recycle Bin on the desktop, choose Properties, then %s, and set a custom size of at least %d MB. Then try again.",
		fileutil.FormatBytes(bin.Limit), filepath.Clean(bin.Drive), binSizeFor(bin, need))
}

// binSizeFor returns the size in MB, rounded up to a thousand, that a bin needs
// to take need more bytes without being emptied.
func binSizeFor(bin Bin, need int64) int64 {
	const step = 1000 << 20
	return (bin.Limit - bin.Room + need + step - 1) / step * 1000
}
