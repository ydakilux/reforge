# Quick start

[← Back to the README](../README.md)

From download to your first smaller video.

## 1. Get Reforge

Download the latest version from [Releases](https://github.com/ydakilux/reforge/releases/latest) and extract it.

On Windows, right-click `reforge.exe`, choose **Properties**, tick **Unblock**, then **OK**. This is needed once, because the file comes from the internet.

## 2. Get FFmpeg

Reforge uses [FFmpeg](https://ffmpeg.org/download.html) to convert. Version 6.0 or later works, and version 9 is recommended.

- **Windows**: put it in a folder `ffmpeg\bin\` next to `reforge.exe`, or anywhere in your PATH. Both `ffmpeg.exe` and `ffprobe.exe` are needed.
- **Linux**: `sudo apt install ffmpeg`, or the package of your distribution.

Choose a build with **libvmaf**. Without it, Reforge cannot check the quality against VMAF or find the best setting for each video ([how to check](TROUBLESHOOTING.md#no-vmaf-score-only-ssim)).

With an NVIDIA card, FFmpeg 9 needs driver 610 or later. With an older driver, Reforge uses the CPU.

## 3. Convert

Drop a folder on `reforge.exe`, or:

```bash
reforge.exe D:\Videos\                 # Windows
./reforge /mnt/d/Videos/               # Linux, WSL2
reforge.exe --dry-run D:\Videos\       # Only show what would be done
```

Reforge asks where to write the files, tests your graphics card the first time, and starts. Follow it in the terminal or at `http://localhost:8300`.

## 4. Check, then free the space

The new files are in `D:\REFORGED\`, with the same folders as the source. **Reforge never deletes your originals.** When a conversion ends, the terminal and the web page offer to replace its originals: watch a few results, then select some or all of them. The originals go to the Recycle Bin, and the new files take their places. You can also do it later, from **Originals** in the main menu or in the [web interface](WEB_UI.md#originals). The space is free once you empty the bin.

## Next

- [Using Reforge](USAGE.md): every option, reports, scripts
- [Web interface](WEB_UI.md): follow and start conversions from your phone
- [Quality settings](QUALITY_SETTINGS.md): smaller files or higher quality
- [Troubleshooting](TROUBLESHOOTING.md)
