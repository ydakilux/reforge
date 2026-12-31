<p align="center">
  <img src="assets/icon-256.png" alt="Reforge logo" width="128">
</p>

<h1 align="center">Reforge</h1>

<p align="center">
  <b>Shrink your video library. Keep the quality. Keep your originals.</b><br>
  Converts whole folders to H.265 or AV1, and measures the quality of each file before keeping it.
</p>

<p align="center">
  <a href="https://github.com/ydakilux/reforge/releases/latest"><img src="https://img.shields.io/github/v/release/ydakilux/reforge?label=download" alt="Latest release"></a>
  <img src="https://img.shields.io/badge/Windows%20%7C%20Linux-informational" alt="Windows and Linux">
  <a href="LICENSE"><img src="https://img.shields.io/badge/license-GPL%20v3-blue" alt="License: GPL v3"></a>
</p>

![Reforge converting a folder, seen in the browser](assets/webui-live.png)

## TL;DR

Drop a folder on Reforge. It finds the best setting for **each video**, converts it on your graphics card, **measures the quality** against the original, and keeps the new file only if it is smaller and still looks good.

**Real result, from the author's own library:**

| Converted to | Videos | Before | After | Space saved |
|---|---|---|---|---|
| H.265 | 641 | 728.5 GB | 366.6 GB | 362.0 GB (49.7%) |
| AV1 | 173 | 176.9 GB | 53.9 GB | 123.0 GB (**69.5%**) |
| **Total** | **814** | **905.4 GB** | **420.4 GB** | **485.0 GB (53.6%)** |

<sub>Different videos for each codec, with several versions of Reforge up to December 2026. Only converted files are counted: videos that would not get smaller, or were already in H.265 or AV1, were left alone. About 170 of the converted files have a quality score, on average 95.5 out of 100 (VMAF). Your savings depend on your videos.</sub>

## Why Reforge?

- **No guessing about quality.** Most converters use one setting for everything. Reforge tests short samples of each video and aims for the smallest file that reaches 95 out of 100 on VMAF, the quality score made by Netflix.
- **No bad surprises.** Every new file is checked. Too low in quality, not smaller, or incomplete: it is thrown away.
- **Your originals are never touched.** New files go to a separate folder. You decide when the old ones go: when a conversion ends, Reforge offers to replace them. The originals you select go to the Recycle Bin, never further, and the new files take their places.
- **No setup puzzle.** It finds your NVIDIA, AMD or Intel card, tests what it can really do, and uses the CPU if there is none.
- **It stays out of your way.** When you use the PC, it slows down or pauses. When you leave, it goes back to full speed.
- **It never does the same work twice.** Stop when you like and run it again on the same folder: finished files are skipped, even if you renamed them.
- **Control it from your phone.** Follow, pause and start conversions in the browser, in English or French.

## Get started

1. **[Download Reforge](https://github.com/ydakilux/reforge/releases/latest)** and extract it. On Windows, right-click `reforge.exe`, choose **Properties** and tick **Unblock**.
2. **Get [FFmpeg](https://ffmpeg.org/download.html)** 6.0 or later, with `libvmaf`. Put it in `ffmpeg\bin\` next to `reforge.exe`, or in your PATH.
3. **Drop a folder on `reforge.exe`**, or run:

   ```bash
   reforge.exe D:\Videos\
   ```

Your new videos are in `D:\REFORGED\`. Check them, then let Reforge [replace the originals](docs/WEB_UI.md#originals), now or later, and empty the Recycle Bin to free the space.

More help: [Quick start](docs/QUICK_START.md)

## See what you saved

![Statistics page with the space saved per day](assets/webui-dashboard.png)

<sub>The screenshots show demo data: file names, sizes and savings are made up. More of them in [Web interface](docs/WEB_UI.md).</sub>

## Documentation

| Page | What you find there |
|---|---|
| [Quick start](docs/QUICK_START.md) | Install, first conversion, where the files go |
| [Using Reforge](docs/USAGE.md) | Every option, keyboard keys, reports, scripts |
| [Web interface](docs/WEB_UI.md) | Tour of the pages, phone access, PIN, permanent server |
| [Encoders and graphics cards](docs/ENCODERS.md) | H.265 or AV1, supported cards, Linux and WSL2 |
| [Quality settings](docs/QUALITY_SETTINGS.md) | Presets, VMAF, film grain, your own values |
| [Configuration](docs/CONFIGURATION.md) | Every field of `reforge.json` |
| [Troubleshooting](docs/TROUBLESHOOTING.md) | Larger files, rejected files, GPU problems |
| [Development](docs/DEVELOPMENT.md) | Build, tests, architecture |
| [Changelog](docs/CHANGELOG.md) | What is new in each version |

## Contributing

Reforge is a personal project. Suggestions and bug reports are welcome in the [issues](https://github.com/ydakilux/reforge/issues).

## License

Copyright (C) 2026 Ydakilux

Reforge is free software: you can redistribute it and modify it under the terms of the [GNU General Public License, version 3](LICENSE). It comes without any warranty.

The Go libraries it is built with use the MIT, BSD and CC0 licenses, which are compatible with the GPL v3. Each download contains their texts in `THIRD_PARTY_LICENSES.txt`. FFmpeg is a separate program with its own license.

Built with [Go](https://go.dev/), [FFmpeg](https://ffmpeg.org/), [BLAKE3](https://github.com/zeebo/blake3), [SQLite](https://pkg.go.dev/modernc.org/sqlite) and [logrus](https://github.com/sirupsen/logrus).
