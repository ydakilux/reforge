# Using Reforge

[← Back to the README](../README.md)

How to start a conversion, every command-line option, the reports, and where the files go. For the browser interface, see [Web interface](WEB_UI.md).

- [Ways to start](#ways-to-start)
- [During a conversion](#during-a-conversion)
- [Using the PC while it converts](#using-the-pc-while-it-converts)
- [Where the files go](#where-the-files-go)
- [What is skipped, kept or rejected](#what-is-skipped-kept-or-rejected)
- [Command-line options](#command-line-options)
- [Examples](#examples)
- [Reports](#reports)

## Ways to start

- **Drop folders or files** on `reforge.exe`.
- **Command line**: `reforge.exe D:\Videos\`
- **Main menu**: start `reforge.exe` without arguments.
- **Browser**: `reforge.exe serve`, see [Web interface](WEB_UI.md).

![Main menu in the terminal](../assets/terminal-menu.png)

The menu also gives access to the history, the originals, the statistics, the PC test, the web server and the language. In a wide window, a preview of the selected entry is shown next to it. The menu comes back after each page, until you start a conversion or quit. Any argument on the command line skips the menu.

Every button in the terminal can be clicked, or touched if your terminal passes touches on, for example over SSH from a tablet. The key of each button is written on it, and narrow windows are supported down to 40 columns.

### The questions at the start

By default (**Express Mode**), Reforge uses your saved settings and asks only for what is missing: the folder and the output drive. Set `express_setup` to `false` in [`reforge.json`](CONFIGURATION.md) to choose the codec, the quality, the parallel jobs and the points below at each start.

1. **Force re-conversion?** `N` skips the files that were already processed. `Y` processes everything again. `R` tries again only the files that an earlier run rejected, see [Retrying rejected files](TROUBLESHOOTING.md#retrying-rejected-files).
2. **Compress the videos that are already H.265 again?** `N` skips them, `Y` compresses them again. Not asked with AV1, which always converts them.
3. **Output drive**: the drive of the source, or another one.

`--non-interactive` asks nothing at all.

## Replace the originals

When a run ends, its last screen offers to replace the originals of that run with the new files. Press **Enter** to see them, or **Esc** to leave everything where it is. **Originals** in the main menu shows those of all runs, at any time.

The list shows the size and the quality of each new file. **a** selects all, **Space** one, and **v** plays the new file. **Enter** asks for a confirmation: **y** sends the originals to the Recycle Bin and puts the new files in their places, **b** only does the first part. The [same rules](WEB_UI.md#originals) as in the web interface apply. With `--non-interactive`, Reforge never asks and never moves an original.

### Remove duplicates

If the run found videos with the same content, its last screen also offers to remove the extra ones: press **d**. Under **Originals** in the menu, **d** opens the same list for all runs. The video that stays is shown under the list. The keys are the same as for the originals, and the rules are in [Web interface](WEB_UI.md#duplicates).

## During a conversion

![Conversion in the terminal](../assets/terminal-run.png)

The finished files are listed with their result. `l` shows the full technical log instead, and `l` again goes back.

| Key | Action |
|-----|--------|
| `p` | Pause / resume (running FFmpeg processes are suspended; timers and ETA exclude paused time) |
| `e` | Cycle the PC-in-use mode: `eco` → `auto-pause` → `100%` |
| `s` | Finish the current files, then stop (also works while paused) |
| `l` | Show the log, or the finished files |
| `q` / `Ctrl+C` | Stop everything now — asks for confirmation (`y` or a second `Ctrl+C`); any other key keeps going. While it is stopping, `Ctrl+C` again closes Reforge at once |
| `↑` `↓` `PgUp` `PgDn` `G` | Scroll the list |

A cancelled file is not recorded as an error and its temporary file is removed, so it is picked up again on the next run.

### Long runs without you

- **Sleep**: on Windows, the PC does not go to sleep by itself during a conversion, also while the run is paused. Closing the lid still follows your Windows power settings.
- **GPU failure**: Reforge switches to the CPU and says so in the log. It tests the GPU again between two files, first after 1 minute and then up to every 30 minutes, and goes back to it once it works.
- **Full drive**: before each file, Reforge checks that there is room for about half the size of the source, plus 500 MB. If not, or if the drive fills up during an encode, the file waits until there is room. Free some space and the run continues by itself.
- **Restart**: runs started from the browser continue after a restart, see [Web interface](WEB_UI.md#after-a-restart). For a run started in the terminal, start it again: files that are done are skipped.

## Using the PC while it converts

Reforge watches keyboard/mouse input and fullscreen games/videos. While someone uses the PC:

| `activity.mode` | Behaviour while the PC is in use |
|-----------------|-----------------------------------|
| `eco` *(default)* | FFmpeg runs at idle priority + EcoQoS on the upper half of the logical CPUs, with only 1 active job (frees GPU/NVENC) |
| `pause` | FFmpeg processes are suspended (0% CPU/GPU) — a manual `[p]` pause is never overridden |
| `off` | Always 100% |

Full speed is restored after `activity.idle_minutes` (default `3`) of inactivity. Set it in `reforge.json` (`"activity": {"mode": "eco", "idle_minutes": 3}`), with `--activity-mode` / `--idle-minutes`, with `[e]` in the TUI, or live from **While the PC is in use** on the Live page of the web interface.

## Where the files go

Everything goes to a `REFORGED` folder on the drive you chose. The folders are kept, **from the one you dropped onwards**:

```
Input:  Drop C:\Temp\Movies on the program
        File: C:\Temp\Movies\Action\2024\video.mkv

Output: C:\REFORGED\Movies\Action\2024\video.mkv
```

A folder is only created once a file in it was converted, so there are no empty folders.

### Output formats
- MKV files stay `.mkv`.
- All other formats become `.mp4`.

In MP4 files, audio that MP4 cannot hold (such as DTS or TrueHD) is converted to AAC, and image subtitles (PGS, DVD) are left out. MKV files keep every track unchanged.

## What is skipped, kept or rejected

- **Already processed**: every result is saved in `conversions.db`, by content. A file that you rename, or move on the same drive, is still recognised, and identical files are converted once per run.
- **Already HEVC**: converted if AV1 is chosen, skipped if HEVC is chosen, unless you add `--force-hevc`.
- **Already AV1**: skipped, unless you add `--force-av1` to a run to AV1.
- **Converted file that took the place of its original**: skipped, whatever its format, unless you add `--bypass`.
- **Converted to HEVC earlier, AV1 chosen now**: converted again from the original, because AV1 is smaller. Both converted files are kept. The reverse is skipped.
- **Dolby Vision**: skipped, because a conversion would lose its dynamic metadata.
- **Not smaller** (`not_beneficial`) or **below the quality floor** (`low_quality`): the new file is deleted, the original stays.
- **Damaged source** (`incomplete`): the new file is deleted, the original stays.
- **The `REFORGED` folder** is never used as a source, so you can give Reforge a whole drive.

## Command-line options

```
reforge.exe [flags] <directory>
```

| Flag | Default | Description |
|------|---------|-------------|
| `--config` | `reforge.json` | Path to config file |
| `--dry-run` | `false` | Preview mode, no actual conversion |
| `--encoder` | `auto` | Encoder: `auto` (best format for this PC), `auto_hevc`, `auto_av1`, `hevc_nvenc`, `hevc_amf`, `hevc_qsv`, `libx265`, `av1_nvenc`, `av1_amf`, `av1_qsv`, `libsvtav1` |
| `--preset` | *(config)* | Quality preset: `auto_vmaf`, `high_quality`, `balanced`, `space_saver` |
| `--auto-crf` | `false` | Shortcut for `--preset auto_vmaf` (per-file VMAF binary search) |
| `--target-vmaf` | `95.0` | Target VMAF score when using `--auto-crf` / `auto_vmaf` |
| `--min-vmaf` | `92.0` | Minimum acceptable post-encode VMAF score (discards output as `low_quality` if below) |
| `--no-verify` | `false` | Skip post-encode VMAF/SSIM quality verification |
| `--film-grain` | *(config)* | SVT-AV1 film grain synthesis level `0–50` (`0` = off, `6` = light cinema, `10` = strong) |
| `--bypass` | `false` | Re-convert files already recorded in the cache database |
| `--retry-rejected` | `false` | Convert only the files that an earlier run rejected (`not_beneficial` or `low_quality`), and leave all others alone. Takes precedence over `--bypass` |
| `--force-hevc` | `false` | Re-compress files that are already H.265/HEVC to HEVC. AV1 converts them anyway |
| `--force-av1` | `false` | Re-compress files that are already AV1 (when targeting AV1) |
| `--same-drive` | `false` | Write output to the same drive as source (skips drive prompt) |
| `--jobs` | `0` | Parallel conversion jobs; `0` uses benchmark recommendation |
| `--non-interactive` | `false` | Ask nothing: use the saved settings, write to the source drive unless `default_output_drive` is set, and exit at the end |
| `--rebenchmark` | `false` | Force GPU tests and benchmark even if cached results exist (not needed after a card, driver or FFmpeg change) |
| `--lang` | *(config)* | Display language: `en` or `fr` |
| `--web` / `--no-web` | `true` (config) | Enable or disable the embedded HTTP/SSE Web UI during conversion |
| `--web-addr` | `127.0.0.1:8300` | Bind address for the embedded Web UI server; `0.0.0.0:8300` opens it to your network with a PIN |
| `--web-token` | *(config)* | PIN / Bearer token required to unlock the Web UI |
| `--activity-mode` | `eco` (config) | PC-in-use adaptive mode: `eco` (low priority, 1 job), `pause` (suspend FFmpeg), `off` (always 100%) |
| `--idle-minutes` | `3` (config) | Minutes of keyboard/mouse inactivity before restoring 100% speed |
| `--db-path` | `conversions.db` (next to exe) | Path to SQLite conversion database |

`reforge.exe --help` shows the same list.

## Examples

```bash
# Convert all videos in a directory (auto-detects best encoder)
reforge.exe D:\Videos\

# Dry run (preview without converting)
reforge.exe --dry-run D:\Videos\

# Use custom config
reforge.exe --config myconfig.json D:\Videos\

# Force a specific encoder
reforge.exe --encoder libx265 D:\Videos\

# Re-convert everything, even already-cached or already-HEVC files
reforge.exe --bypass --force-hevc D:\Videos\

# Try again only the files that an earlier run rejected, without any question
reforge.exe --non-interactive --retry-rejected D:\Videos\

# Use 4 parallel jobs and write output to the same drive (no prompts)
reforge.exe --jobs 4 --same-drive D:\Videos\

# Non-interactive mode (good for scripts/scheduled tasks)
reforge.exe --non-interactive D:\Videos\

# Re-run GPU benchmark
reforge.exe --rebenchmark D:\Videos\
```

## Reports

These commands read the conversion database and convert nothing:

```bash
reforge.exe stats                        # Totals, with the sizes per codec
reforge.exe errors                       # List failed conversions
reforge.exe recent                       # Show 10 most recent conversions
reforge.exe recent --limit 25            # Show 25 most recent
reforge.exe not-beneficial               # Files where output was larger than input
reforge.exe formats                      # Breakdown by source codec/container
reforge.exe space-saved                  # Total space saved
reforge.exe space-saved --period week    # Space saved in the last week
reforge.exe dashboard                    # Generate interactive HTML dashboard and open in browser
reforge.exe dashboard --no-browser       # Generate without opening
reforge.exe dashboard --output report.html  # Custom output path
```

All subcommands accept `--db-path` to specify a custom database location. The `stats`, `errors`, `not-beneficial`, and `formats` subcommands also accept `--drive` to filter by drive root (e.g. `--drive D:\`).

The `dashboard` subcommand generates a self-contained HTML file with interactive ECharts visualizations: KPI cards, space savings donut chart, conversion timeline, format breakdown, sortable recent conversions table, error list, and not-beneficial list — all filterable by drive via an in-page dropdown.
