# Quick Start - Reforge

## ⚠️ Windows Security Note

After downloading `reforge.exe` from GitHub, Windows may block it from running. To fix this:

1. Right-click the downloaded `.exe` file
2. Select **Properties**
3. At the bottom, check the **Unblock** checkbox
4. Click **OK**

This is a standard Windows security measure for files downloaded from the internet. You only need to do this once.

## 🚀 Basic Usage

```bash
# Convert all videos in a folder (interactive prompts guide you through the rest)
reforge.exe D:\Videos\

# Multiple folders
reforge.exe D:\Movies\ E:\Shows\

# On WSL / Linux
./reforge /mnt/d/Videos/
```

> **WSL/Linux**: GPU encoding requires NVIDIA GPU + [CUDA on WSL](https://docs.nvidia.com/cuda/wsl-user-guide/) driver on the Windows host. Without it, the tool falls back to CPU (`libx265`) automatically. AMD/Intel GPU encoding is not available on WSL.

## 🌐 Remote Web UI (`http://localhost:8300`)

Reforge automatically runs its **Reforge Media-Ops** Web UI on `http://localhost:8300` during every conversion (and keeps it open on the summary screen until you press `Esc` so you can queue more folders from your browser).

By default only this PC can open it. To use your phone, set `web.listen_addr` to `0.0.0.0:8300` in `reforge.json`: Reforge then creates a PIN and shows it next to the address in the terminal.

You can also run it standalone as a persistent remote server:

```bash
# Start persistent Web UI server for this PC
reforge.exe serve

# Open it to your network, protected by a PIN, and open the browser
reforge.exe serve --addr 0.0.0.0:8300 --open
```

The 5-tab interface (**EN / FR**, hash-routed `#live`, `#launch`, `#runs`, `#dashboard`, `#config`) lets you:
- **Live (`#live`)**: Pause / Resume / Finish Current / Cancel Now, switch **PC Activity Mode** (`eco`, `pause`, `off`), monitor per-worker progress & 30-min concurrency chart, inspect concise FFmpeg error reasons, and manage the collapsible **folder-grouped waiting queue** (remove individual waiting files or entire folders live).
- **New Run (`#launch`)**: Browse drives & folders remotely (e.g. `D:\Media_Archive\Nature_Aerials_4K`) and launch or queue HEVC / AV1 batches.
- **Runs History (`#runs`)**: Inspect past campaigns, worker concurrency over time, error tooltips, and collapsible per-folder space savings.
- **Stats & Dashboard (`#dashboard`)**: Filter daily savings timelines, outcome donuts, normalized `Source → Target` codecs, and source format charts by drive or date range.
- **Settings (`#config`)**: Run **Test this PC & Recommend** (~20–30s: speed, VMAF, and 1–4 GPU parallelism sweep cached to `benchmark_cache.json`) and save default profiles & **Express Mode** to `reforge.json`.

## 🔧 Command-Line Flags

| Flag | Default | Description |
|------|---------|-------------|
| `--dry-run` | off | Preview what would be converted without writing any files |
| `--bypass` | off | Re-convert files already recorded in the database |
| `--retry-rejected` | off | Convert only the files that an earlier run rejected (`not_beneficial` or `low_quality`), and leave all others alone. Takes precedence over `--bypass` |
| `--force-hevc` | off | Re-compress files that are already H.265/HEVC |
| `--force-av1` | off | Re-compress files that are already AV1 |
| `--same-drive` | off | Write output to the same drive as the source (skips drive prompt) |
| `--jobs <n>` | `0` (auto) | Number of parallel conversion jobs; `0` uses the benchmark recommendation |
| `--encoder <name>` | `auto` | Force a specific HEVC or AV1 encoder (see below) |
| `--preset <name>` | *(config)* | `auto_vmaf`, `high_quality`, `balanced`, or `space_saver` |
| `--auto-crf` | off | Shortcut for `--preset auto_vmaf` (per-file VMAF binary search) |
| `--target-vmaf <n>` | `95.0` | Target VMAF score when using `auto_vmaf` |
| `--min-vmaf <n>` | `92.0` | Minimum acceptable post-encode VMAF floor |
| `--web` / `--no-web` | `true` | Enable or disable the embedded Web UI on port `8300` |
| `--web-addr <addr>` | `127.0.0.1:8300` | Listen address for the embedded Web UI; `0.0.0.0:8300` opens it to your network with a PIN |
| `--web-token <pin>` | *(config)* | PIN / token required to unlock the Web UI |
| `--activity-mode <m>` | `eco` | Adaptive PC-in-use mode: `eco` (low priority, 1 job), `pause`, or `off` |
| `--idle-minutes <n>` | `3` | Minutes of keyboard/mouse inactivity before restoring 100% speed |
| `--config <path>` | `reforge.json` | Path to config file |
| `--non-interactive` | off | Ask nothing: use the saved settings, write to the source drive unless `default_output_drive` is set, and exit at the end |
| `--rebenchmark` | off | Force GPU benchmark even if a cached result exists |
| `--db-path <path>` | `conversions.db` (next to exe) | Path to SQLite conversion database |

### Encoder options for `--encoder`

| Value | Description |
|-------|-------------|
| `auto` | Auto-detect fastest working HEVC GPU encoder, else `libx265` (default) |
| `auto_av1` | Auto-detect fastest working AV1 GPU encoder, else `libsvtav1` |
| `hevc_nvenc` / `av1_nvenc` | NVIDIA NVENC (H.265 / AV1 RTX 40+) |
| `hevc_amf` / `av1_amf` | AMD AMF (H.265 / AV1 RX 7000+) |
| `hevc_qsv` / `av1_qsv` | Intel Quick Sync (H.265 / AV1 Arc & Core Ultra) |
| `libx265` | CPU 10-bit HEVC software encoder |
| `libsvtav1` | CPU 10-bit reference AV1 encoder (supports `--film-grain 0..50`) |

## 💬 Interactive Prompts

On each run you will be asked:

1. **Force re-conversion?** — Re-process files already in the database (`y/N`), or `r` for only the ones that were rejected
2. **Test already-HEVC files?** — Re-compress files that are already H.265 (`y/N`)
3. **Parallel jobs** — How many files to encode simultaneously (pre-filled from benchmark)
4. **Output drive** — Write results to a different drive than the source (`y/N`)
5. **Input folder** — Only asked if no path was given on the command line

## 📊 Quality Presets

Set `quality_preset` in `reforge.json`:

| Preset | Best for | Expected savings |
|--------|----------|-----------------|
| `auto_vmaf` | **Recommended.** Per-file VMAF 95 calibration + safety floor | 25–55% (guaranteed visual transparency) |
| `high_quality` | Archival / max quality (fixed CRF/CQ) | Minimal or none |
| `balanced` | General use (fixed CRF/CQ) | 20–40% |
| `space_saver` | Already-compressed sources | 40–60% |

## 🎬 Common Examples

```bash
# Run with exactly 2 parallel jobs (skips the interactive jobs prompt)
reforge.exe --jobs 2 D:\Videos\

# Re-convert everything, even already-processed or already-HEVC files
reforge.exe --bypass --force-hevc D:\Videos\

# Write output to the same drive as the source, no prompts at all
reforge.exe --same-drive --bypass --jobs 4 D:\Videos\

# Dry run — see what would happen without converting anything
reforge.exe --dry-run D:\Videos\

# Force CPU encoder (no GPU required)
reforge.exe --encoder libx265 D:\Videos\

# Use a custom config file
reforge.exe --config D:\my-settings.json D:\Videos\

# Re-run benchmark before starting (after driver update, etc.)
reforge.exe --rebenchmark D:\Videos\

# No questions, for scripts and scheduled tasks
reforge.exe --non-interactive D:\Videos\
```

## 📁 Output Location

Converted files are written to:
```
<drive>\REFORGED\<source-folder>\<filename>.mp4
```

Files that are **larger** after conversion are discarded automatically — the original is left untouched.

## 🔍 Query Subcommands

Inspect the conversion database without running a conversion:

```bash
# Overall statistics (total files, space saved, success/error counts)
reforge.exe stats

# Filter stats by drive
reforge.exe stats --drive D:\

# List failed conversions with error messages
reforge.exe errors

# Show 10 most recent conversions (default)
reforge.exe recent

# Show 25 most recent
reforge.exe recent --limit 25

# Files where the converted output was larger than the original
reforge.exe not-beneficial

# Breakdown by source codec and container format
reforge.exe formats

# Total space saved (all time)
reforge.exe space-saved

# Space saved in the last week or month
reforge.exe space-saved --period week
reforge.exe space-saved --period month

# Generate an interactive HTML dashboard and open in browser
reforge.exe dashboard

# Generate without opening, custom output path
reforge.exe dashboard --no-browser --output report.html
```

All subcommands accept `--db-path` to use a custom database location.

## 📈 Benchmark Tool

Find the optimal `--jobs` value for your hardware by running the converter multiple times and comparing elapsed times.

```bash
# Build the benchmark tool (one-time)
go build -o benchmark.exe ./cmd/benchmark

# Run with default jobs list (1,2,4,8) against a sample folder
benchmark.exe --input D:\Videos\

# Test specific jobs values
benchmark.exe --input D:\Videos\ --jobs 1,2,4

# Custom binary path and output file
benchmark.exe --input D:\Videos\ --jobs 2,4 --bin D:\tools\reforge.exe --output my_results.csv
```

### Benchmark flags

| Flag | Default | Description |
|------|---------|-------------|
| `--input <dir>` | *(required)* | Input directory to convert |
| `--jobs <list>` | `1,2,4,8` | Comma-separated list of `--jobs` values to test |
| `--output <file>` | `benchmark_results.csv` | CSV output path |
| `--bin <path>` | auto-detect | Path to `reforge` binary |
| `--extra-flags <str>` | *(none)* | Additional flags forwarded to each converter run |

The tool prints a summary table and writes a CSV with columns `jobs,elapsed,wall_ms,error`:

```
▶  jobs=1 ... ELAPSED=4m 12s  wall=4m 15s
▶  jobs=2 ... ELAPSED=2m 34s  wall=2m 37s
▶  jobs=4 ... ELAPSED=1m 58s  wall=2m 01s
▶  jobs=8 ... ELAPSED=2m 03s  wall=2m 06s

┌────────┬──────────────┬──────────────┐
│  jobs  │   elapsed    │  wall time   │
├────────┼──────────────┼──────────────┤
│ 1      │ 4m 12s       │ 4m 15s       │
│ 2      │ 2m 34s       │ 2m 37s       │
│ 4      │ 1m 58s       │ 2m 01s       │
│ 8      │ 2m 03s       │ 2m 06s       │
└────────┴──────────────┴──────────────┘
```

> **Note:** The benchmark passes `--bypass --force-hevc --same-drive --non-interactive` automatically so each run processes the same files under comparable conditions. The GPU benchmark cache is reused across runs — use `--extra-flags --rebenchmark` only if you want to force a fresh GPU sweep.

## 📖 Further Reading

- **QUALITY_SETTINGS.md** — Complete quality and CRF/CQ guide
- **CHANGELOG.md** — Full change history
- **AGENTS.md** — Developer / contributor guide
