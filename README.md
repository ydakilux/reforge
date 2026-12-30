# Reforge

A high-performance batch video conversion tool for Windows and Linux — featuring a **CLI**, interactive **Terminal TUI**, and an embedded **Remote Web UI & Telemetry Server** — that converts videos to **HEVC/H.265** or **AV1** (10-bit) with GPU auto-detection, VMAF/SSIM objective quality verification, Auto-CRF calibration, adaptive PC-in-use throttling, Dolby Vision protection, intelligent SQLite caching, concurrent processing, and interactive analytics.

## ✨ Key Features

- **🎬 Batch Conversion** - Process entire directories of videos automatically
- **⚡ 10-bit HEVC & AV1 Encoding** - Cinema-grade `libsvtav1` (with Film Grain Synthesis), `libx265`, and hardware encoders (`hevc_nvenc`, `av1_nvenc`, `hevc_amf`, `av1_amf`, `hevc_qsv`, `av1_qsv`)
- **🔬 VMAF / SSIM Quality Engine** - Smart-sampled post-encode verification (`min_vmaf` safety floor) + `auto_vmaf` pre-encode binary search targeting VMAF 95
- **🌐 Live Remote Web Server & Control** - Built-in HTTP + SSE Web UI (port `8300`, this machine by default, LAN & reverse-proxy ready) for live progress monitoring, remote Pause/Resume/Stop, Runs History, ECharts analytics, and remote batch launching (`reforge serve`)
- **🛡️ Dolby Vision & HDR10 Safety** - Automatically skips Dolby Vision streams to prevent dynamic RPU metadata loss while preserving static HDR10 colour tags
- **🖥️ GPU Auto-Detection** - Automatically finds and uses the best available hardware encoder for HEVC (`auto`) or AV1 (`auto_av1`)
- **🔄 Smart Caching** - SQLite database with BLAKE3 hashing prevents re-processing
- **🚀 Concurrent Processing** - Producer-consumer pipeline for efficient batch operations
- **📊 Detailed Reporting** - Per-file conversion statistics with size comparisons, effective CRF/CQ, and VMAF scores
- **🔍 Query Subcommands** - Built-in `stats`, `errors`, `recent`, `not-beneficial`, `formats`, `space-saved`, `dashboard`
- **📜 Runs Browser** - Run with no arguments to open an interactive menu; the **Recent runs** entry opens a two-pane browser grouping every conversion into the run that produced it
- **🎯 Quality Presets** - Configurable quality settings (`auto_vmaf`, `high_quality`, `balanced`, `space_saver`)
- **📁 Directory Preservation** - Maintains folder structure from dropped directory onwards
- **🧹 Smart Output** - Only creates directories when conversions succeed
- **📝 Optional Seq Logging** - Integration with Seq for centralized logging
- **🖥️ Windows Optimized** - Auto-opens output folders after completion

## 🌐 Remote Web UI & Telemetry Dashboard

Reforge ships with an embedded, zero-dependency **HTTP + Server-Sent Events (SSE)** web dashboard (**Reforge Media-Ops** dark theme, bilingual **EN / FR**, desktop & smartphone responsive). By default it answers on `http://localhost:8300`, on this machine only; see [Opening it to your network](#opening-it-to-your-network):

- **Companion Mode (automatic during any CLI/TUI run)**: displays its address in the terminal header; **Pause / Resume / Finish Current / Cancel Now** stay synchronized in real time between your browser, phone, and terminal TUI. After a batch finishes, the Web UI stays active until you press `Esc` on the TUI summary so you can queue follow-up folders remotely.
- **Persistent Daemon Mode (`reforge serve`)**: keep Reforge running headless on a workstation or media server (`reforge.exe serve --addr 0.0.0.0:8300`) to browse drives, launch HEVC/AV1 batches, edit `reforge.json`, and inspect historical analytics from any device.

### Live Control, Workers & Adaptive Concurrency (`#live`)
Real-time SSE progress bars (`Auto-CRF`, `Encode`, `Verify`), 30-minute rolling **Active Workers vs Configured Cap** step chart, live **PC Activity Mode** control (`eco` / `pause` / `off`), collapsible **folder-grouped waiting queue** with live per-file and per-folder removal (`✕`), actionable FFmpeg error summaries, and color-coded live log stream:

![Reforge Web UI — Live Tab](assets/webui-live.png)

### Runs History & Per-Folder Compression Yields (`#runs`)
Sticky full-height run list (with `◀ / dropdown / ▶` & swipeable peek carousel on mobile), per-run concurrency step chart, automatic shared-root path deduplication, **Saved only** filter, and collapsible folder accordion cards showing `before → after` disk savings:

![Reforge Web UI — Runs History Tab](assets/webui-runs.png)

### Global SQLite Analytics (`#dashboard`) & Mobile Remote Control
Interactive ECharts daily savings timeline (with `7d` / `30d` / `90d` / `1y` / `All` presets, date pickers, and zoom slider), codec/outcome breakdown donut, source format chart, plus a touch-first mobile layout for monitoring and controlling runs from your phone:

| Global Analytics (`#dashboard`) | Mobile Remote Control (`390px`) |
| :---: | :---: |
| ![Reforge Web UI — Stats & Dashboard](assets/webui-dashboard.png) | <img src="assets/webui-mobile.png" alt="Reforge Web UI — Mobile View" width="270" /> |

## 🖥️ GPU Auto-Detection

The tool automatically detects your GPU and picks the fastest available encoder:

1. **Probes hardware** at startup for NVIDIA NVENC, AMD AMF, and Intel QSV support
2. **Trial-encodes a short 1080p clip** with the settings of a real conversion. If the GPU refuses some of them (10-bit, temporal AQ, look-ahead, B-frame references), it is used without those
3. **Benchmarks GPU speed** by converting 10 seconds of one of your 1080p videos, or a generated video when none fits, and caches results so future runs start instantly. A GPU that fails this test is not used for the run
4. **Falls back to CPU** (`libx265` for HEVC, `libsvtav1` for AV1) if no working GPU encoder is found

You don't need to configure anything. In interactive mode, the setup wizard lets you choose between **HEVC / H.265** and **AV1**, select a quality preset (including **Auto-VMAF 95**), and optionally enable **SVT-AV1 Film Grain Synthesis**. If you want a specific encoder on the CLI, use `--encoder` to override.

### Supported Encoders

| Encoder | Codec | Hardware | Quality Flag | Speed | Notes |
|---------|-------|----------|-------------|-------|-------|
| `auto` | HEVC | (detect) | (varies) | Best HEVC | **Default.** Picks fastest working HEVC GPU, else `libx265` |
| `auto_av1` | AV1 | (detect) | (varies) | Best AV1 | Picks fastest working AV1 GPU (RTX 40+/RDNA3+/Arc), else `libsvtav1` |
| `hevc_nvenc` | HEVC | NVIDIA GPU | `-cq` (10-bit) | Fastest | HQ VBR + Spatial/Temporal AQ + Lookahead 32 |
| `hevc_amf` | HEVC | AMD GPU | `-qp_i`/`-qp_p` (10-bit) | Fast | Requires AMD drivers with AMF support |
| `hevc_qsv` | HEVC | Intel GPU | `-global_quality` (10-bit) | Fast | Requires Intel GPU with Quick Sync |
| `libx265` | HEVC | CPU | `-crf` (10-bit) | Slow | `Main10` + `aq-mode=3` dark-scene protection |
| `av1_nvenc` | AV1 | NVIDIA RTX 40+ | `-cq` 0–63 (10-bit) | Fastest | Ada Lovelace / Blackwell NVENC AV1 (Auto-VMAF CQ 20–48) |
| `av1_amf` | AV1 | AMD RX 7000+ | `-qp_i`/`-qp_p` (10-bit) | Fast | RDNA3+ AMF AV1 |
| `av1_qsv` | AV1 | Intel Arc / Ultra | `-global_quality` (10-bit) | Fast | Intel Arc / Core Ultra QSV AV1 |
| `libsvtav1` | AV1 | CPU | `-crf` (10-bit) | Medium | Reference cinema AV1 (`tune=0`, QM, optional Film Grain) |

### Multi-GPU (NVIDIA)

When multiple NVIDIA GPUs are detected, the tool distributes encoding across them based on benchmark speed. Each GPU gets work proportional to its throughput. AMD and Intel don't support device selection through FFmpeg, so multi-GPU only applies to NVIDIA setups.

## 🚀 Quick Start

1. **Drop a folder** on `reforge.exe` or run from command line:
   ```bash
   reforge.exe D:\Videos\
   ```

2. **Answer the prompts**:
   - Force re-conversion? [y/N]
   - Test HEVC files too? [y/N]
   - Output drive (optional)

3. **Watch it work**:
   ```
   ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
   Converting [3/25]: video.mp4 (1080p)
   ━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━━
   Progress: 10%
   Progress: 20%
   ...
   ┌────────────────────────────────────────────────────────────────┐
   │ File: video.mp4                                                │
   ├────────────────────────────────────────────────────────────────┤
   │ Original Size:    284.66 MB                                    │
   │ New Size:         198.45 MB                                    │
   │ Saved:             86.21 MB (30.3% reduction)                  │
   ├────────────────────────────────────────────────────────────────┤
   │ Result: ✓ KEPT - File will be saved                           │
   └────────────────────────────────────────────────────────────────┘
   ```

4. **Find converted videos** at `D:\REFORGED\<your-folder>\`

## 📋 Requirements

- **Windows 10/11** or **Linux / WSL2**
- **FFmpeg** (≥ 6.0, **FFmpeg 9 recommended**) — Place in `ffmpeg\bin\` relative to exe, configure path in config, or install system-wide (`apt install ffmpeg`). Note: FFmpeg 9 requires **NVENC SDK ≥ 11.1** (NVIDIA driver ≥ 610) for GPU encoding; older drivers will fall back to CPU automatically.
- **GPU** (optional) - NVIDIA, AMD, or Intel GPU for hardware-accelerated encoding. Falls back to CPU automatically if no GPU is available.

### WSL / Linux Notes

The tool runs natively on Linux and WSL2. A few things to be aware of:

- **GPU encoding on WSL2** requires NVIDIA GPU + the [CUDA on WSL](https://docs.nvidia.com/cuda/wsl-user-guide/) driver installed on the Windows host. AMD and Intel GPU encoding are not supported on WSL. When GPU encoding is unavailable, the tool automatically falls back to CPU (`libx265`).
- **Config portability**: if your `reforge.json` was created on Windows with a GPU encoder (e.g. `hevc_nvenc`), the tool will detect it is unavailable on WSL/Linux and fall back to `libx265` automatically.
- **Output paths**: on WSL, output is written relative to the detected mount point (e.g. `/mnt/d/REFORGED/...`). On native Linux, it uses the first meaningful path prefix (e.g. `/home/user/REFORGED/...`).
- **Re-scanning**: the `REFORGED` output folder is never scanned as input (so pointing the tool at a whole drive is safe), overlapping input paths are de-duplicated, and files with identical content are converted only once per run.

## 📦 Installation

### Option 1: Download Binary (Recommended)
1. Download `reforge.exe` from [Releases](https://github.com/ydakilux/reforge/releases)
2. **Windows security:** Right-click the downloaded `.exe` → **Properties** → check **Unblock** → OK. This is required because the file was downloaded from the internet and Windows blocks it by default.
3. Download [FFmpeg](https://ffmpeg.org/download.html) and extract to `ffmpeg\bin\` folder
4. Run `reforge.exe` - config will be auto-created on first run

### Option 2: Build from Source
```bash
# Clone the repository
git clone https://github.com/ydakilux/reforge.git
cd reforge

# Download dependencies
go mod download

# Build
go build -o reforge.exe

# Or optimized build
go build -ldflags="-s -w" -o reforge.exe
```

## 🎯 Usage

### Command Line Flags

```
reforge.exe [flags] <directory>
```

| Flag | Default | Description |
|------|---------|-------------|
| `--config` | `reforge.json` | Path to config file |
| `--dry-run` | `false` | Preview mode, no actual conversion |
| `--encoder` | `auto` | Encoder: `auto`, `auto_av1`, `hevc_nvenc`, `hevc_amf`, `hevc_qsv`, `libx265`, `av1_nvenc`, `av1_amf`, `av1_qsv`, `libsvtav1` |
| `--preset` | *(config)* | Quality preset: `auto_vmaf`, `high_quality`, `balanced`, `space_saver` |
| `--auto-crf` | `false` | Shortcut for `--preset auto_vmaf` (per-file VMAF binary search) |
| `--target-vmaf` | `95.0` | Target VMAF score when using `--auto-crf` / `auto_vmaf` |
| `--min-vmaf` | `92.0` | Minimum acceptable post-encode VMAF score (discards output as `low_quality` if below) |
| `--no-verify` | `false` | Skip post-encode VMAF/SSIM quality verification |
| `--film-grain` | *(config)* | SVT-AV1 film grain synthesis level `0–50` (`0` = off, `6` = light cinema, `10` = strong) |
| `--bypass` | `false` | Re-convert files already recorded in the cache database |
| `--retry-rejected` | `false` | Convert only the files that an earlier run rejected (`not_beneficial` or `low_quality`), and leave all others alone. Takes precedence over `--bypass` |
| `--force-hevc` | `false` | Re-compress files that are already H.265/HEVC (when targeting HEVC or AV1) |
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

### 🌐 Remote Web UI & `reforge serve`

By default (`"web": { "enabled": true, "listen_addr": "127.0.0.1:8300" }`), Reforge starts an embedded HTTP + Server-Sent Events (SSE) web server for the browser on this machine. It can also serve your phone or a reverse proxy, see below.

- **Companion Mode (automatic during any run)**: displays its address in the TUI header; Pause / Resume / Finish Current / Cancel Now stay synchronized in real time between your browser and the terminal TUI. After a run finishes, the Web UI stays active until you press **`Esc`** (or `q`) on the TUI summary screen so you can queue or launch follow-up batches from your browser.
- **5-tab Responsive "Reforge Media-Ops" Web Interface (segmented `EN / FR` i18n + Hash URLs `#live`, `#launch`, `#runs/<id>`, `#dashboard`, `#config`)**:
  - **Live**: side-by-side Remote Control & PC Activity Mode cards (touch-friendly mobile layout), real-time SSE progress, in-place progress bars, incremental log with concise FFmpeg error summaries, collapsible **folder-grouped waiting queue** with live per-file & per-folder removal (`POST /api/queue/remove`), and 30-minute rolling concurrency step chart.
  - **New Run**: remote drive & folder browser pre-filled from `reforge.json` defaults.
  - **Runs History**: full-height sticky runs sidebar on desktop + `◀ / dropdown / ▶` & swipeable peek carousel on mobile, **Active Workers / Configured Max** step chart, shared-root detection, and collapsible folder accordion cards with per-folder space savings, **Saved only** filter, error tooltips, and responsive 2-line mobile file rows.
  - **Stats & Dashboard**: ECharts daily timeline with date range pickers & zoom, breakdown donut, format chart, and recent conversions (`Source → Target` normalized codecs).
  - **Settings**: edit and save `reforge.json` defaults + **Test this PC & Recommend** benchmark (`POST /api/advisor/run` — 1080p speed, VMAF, and 1–4 stream GPU parallelism sweep cached to `benchmark_cache.json`).
- **Persistent Daemon Mode (`reforge serve`)**:
  ```bash
  reforge.exe serve                           # This machine only
  reforge.exe serve --addr 0.0.0.0:8300 --open  # Your whole network, protected by a PIN
  ```
- **Reverse Proxy & Performance Ready**: Gzip compression for HTML/JSON, `X-Accel-Buffering: no` and `Cache-Control: no-cache, no-transform` on `/api/events` for unbuffered SSE behind Nginx, Nginx Proxy Manager, Caddy, or Traefik.

#### Opening it to your network

Set `web.listen_addr` to `0.0.0.0:8300` in `reforge.json`, or pass `--web-addr 0.0.0.0:8300` (`--addr` with `serve`).

- **PIN**: when the address is open to the network and no token is set, Reforge creates a PIN, saves it as `web.auth_token` and shows it next to the address in the terminal. Set `web.auth_token` yourself to choose your own; prefer a long one.
- **Reverse proxy**: set `web.auth_token` even if the proxy runs on the same machine. Without a token, Reforge only answers to `localhost` and IP addresses, not to host names.
- Several different wrong PINs from one address lock that address for 1 to 15 minutes. Requests sent by other web sites are refused.
- The connection is plain HTTP: outside a trusted network, use a reverse proxy with HTTPS.

### Interactive Menu

Running `reforge.exe` with no arguments opens an interactive launcher menu instead of starting a conversion. From the menu you can:

- **Start conversion** — fall through to the normal conversion flow (Express Mode asks only for folder and output drive when defaults are saved)
- **Language** — switch between English and French
- **Web remote server** — start `reforge serve`
- **Test PC & Recommend** — benchmark this PC's encoders (~20–30s: 1080p speed, VMAF, and 1–4 stream GPU parallelism sweep cached to `benchmark_cache.json`) and apply the recommended Fast GPU or Archive AV1 profile to `reforge.json`
- **Recent runs** — open the two-pane runs browser (Tab to switch pane, PgUp/PgDn to scroll, Esc to return)
- **Stats / Errors / Recent / Not beneficial / Formats / Space saved / Dashboard** — same output as the subcommands below, rendered into a scrollable viewport
- **Quit**

The menu loops until you pick *Start conversion* or *Quit*, so you can browse multiple reports without re-launching the binary. Passing any CLI argument (a path, `--flag`, or a subcommand name) bypasses the menu.

### Subcommands

Query the conversion database without running a conversion:

```bash
reforge.exe serve                        # Start persistent Web UI server for this machine
reforge.exe serve --addr 0.0.0.0:8300    # Open it to your network, protected by a PIN
reforge.exe stats                        # Overall conversion statistics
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

### Basic Usage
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

### Interactive Prompts
When you run the tool, it will ask:

1. **Force re-conversion (bypass DB check)?** [y/N]
   - `N` (default): Skip files already processed (cached). A file converted to HEVC is still converted again, from the original, when you choose AV1, because AV1 is smaller. Both converted files are kept. The reverse is skipped.
   - `Y`: Re-process everything, ignoring cache
   - `R`: Try again only the files that an earlier run rejected, see [Retrying rejected files](#retrying-rejected-files)

2. **Test re-compression even if file is already HEVC?** [y/N]
   - `N` (default): Skip files already in HEVC format
   - `Y`: Re-encode HEVC files anyway

3. **Output drive** (optional):
   - Press Enter: Output to same drive as source (`D:\REFORGED\`)
   - Specify drive: Output to different drive (`E:\` → `E:\REFORGED\`)

When a GPU encoder fails mid-conversion, the tool switches to CPU encoding automatically for the **rest of the run** and says so in the log. To encode on the GPU again, start a new run.

### During a Conversion

| Key | Action |
|-----|--------|
| `p` | Pause / resume (running FFmpeg processes are suspended; timers and ETA exclude paused time) |
| `e` | Cycle the PC-in-use mode: `eco` → `auto-pause` → `100%` |
| `s` | Finish the current files, then stop (also works while paused) |
| `q` / `Ctrl+C` | Cancel everything now — asks for confirmation (`y` or a second `Ctrl+C`); any other key keeps going |
| `↑` `↓` `PgUp` `PgDn` `G` | Scroll the log |

A cancelled file is not recorded as an error and its temporary file is removed, so it is picked up again on the next run.

### 🖥 Using the PC while converting (adaptive mode)

Reforge watches keyboard/mouse input and fullscreen games/videos. While someone uses the PC:

| `activity.mode` | Behaviour while the PC is in use |
|-----------------|-----------------------------------|
| `eco` *(default)* | FFmpeg runs at idle priority + EcoQoS on the upper half of the logical CPUs, with only 1 active job (frees GPU/NVENC) |
| `pause` | FFmpeg processes are suspended (0% CPU/GPU) — a manual `[p]` pause is never overridden |
| `off` | Always 100% |

Full speed is restored after `activity.idle_minutes` (default `3`) of inactivity. Set it in `reforge.json` (`"activity": {"mode": "eco", "idle_minutes": 3}`), with `--activity-mode` / `--idle-minutes`, with `[e]` in the TUI, or live from the **PC Activity Mode** card in the Web UI.

## ⚙️ Configuration

The tool auto-creates `reforge.json` on first run. Here is the full set of available fields:

```json
{
  "video_encoder":       "auto",
  "quality_preset":      "auto_vmaf",
  "max_queue_size":      3,
  "max_parallel_jobs":   1,
  "use_partial_hash":    true,
  "log_level":           "INFO",
  "ffmpeg_path":         "",
  "ffprobe_path":        "",
  "temp_directory":      "",
  "file_extensions":     [".MOV", ".AVI", ".MKV", ".MP4", ".WMV", ".M4V", ".FLV", ".F4V", ".MPG", ".ASF", ".TS", ".M2TS", ".VID"],

  "seq": {
    "enabled":    false,
    "server_url": "http://localhost:5341/",
    "api_key":    ""
  }
}
```

### Field Reference

| Field | Default | Description |
|-------|---------|-------------|
| `video_encoder` | `"auto"` | Encoder to use: `auto`, `auto_av1`, `hevc_nvenc`, `hevc_amf`, `hevc_qsv`, `libx265`, `av1_nvenc`, `av1_amf`, `av1_qsv`, `libsvtav1` |
| `quality_preset` | `"auto_vmaf"` | Encoding quality: `auto_vmaf`, `high_quality`, `balanced`, `space_saver` |
| `verify_quality` | `true` | Verify output VMAF/SSIM score before keeping converted files |
| `target_vmaf` / `min_vmaf` | `95.0` / `92.0` | Target VMAF for `auto_vmaf` and minimum acceptable VMAF floor |
| `express_setup` | `true` | Skip extra TUI wizard prompts and use saved `reforge.json` defaults |
| `default_output_drive` | `""` | `""` = ask in TUI, `"same"` = same drive as source, or drive root (e.g. `"D:\\"`) |
| `activity.mode` / `idle_minutes` | `"eco"` / `3` | PC-in-use throttling (`eco`, `pause`, `off`) and idle minutes to restore 100% |
| `web.enabled` / `web.listen_addr` | `true` / `"127.0.0.1:8300"` | Embedded Web UI server settings (`web.auth_token` is the PIN/Bearer token, created automatically when the address is open to the network) |
| `max_queue_size` | `3` | Job queue buffer size |
| `max_parallel_jobs` | `1` | Concurrent conversions (0 = use benchmark recommendation) |
| `use_partial_hash` | `true` | Fast file identification using a partial BLAKE3 hash |
| `language` | `""` | Display language: `"en"`, `"fr"`, or `""` = the language of the system (French or English) |
| `log_level` | `"INFO"` | Log verbosity: `DEBUG`, `INFO`, `WARN`, `ERROR` |
| `ffmpeg_path` | `""` | Path to `ffmpeg.exe`; leave empty to resolve from PATH |
| `ffprobe_path` | `""` | Path to `ffprobe.exe`; leave empty to resolve from PATH |
| `temp_directory` | `""` | Override temp file location; defaults to the output drive |
| `file_extensions` | (13 formats) | List of input extensions to scan (case-insensitive) |
| **`seq.enabled`** | `false` | Enable Seq structured log forwarding |
| `seq.server_url` | `"http://localhost:5341/"` | Seq server base URL |
| `seq.api_key` | `""` | Seq API key (leave empty if Seq is running without authentication) |

### Seq Logging

[Seq](https://datalust.co/seq) is an optional structured log server. When enabled, every log event is forwarded to Seq over HTTP in addition to being written to the local log file.

To enable it:
```json
{
  "seq": {
    "enabled":    true,
    "server_url": "http://localhost:5341/",
    "api_key":    "your-api-key-here"
  }
}
```

- `seq.enabled: false` (the default) — Seq is completely disabled regardless of `server_url` / `api_key`
- If the Seq server is unreachable, the hook disables itself after 5 consecutive failures and logs a warning; conversions continue normally

### Config Migration

The tool automatically migrates existing config files on load — no manual steps required:

| What changed | Migration behaviour |
|---|---|
| Seq fields moved from flat (`server_url`, `api_key`, `seq_enabled`) to nested `seq` object | Old flat values are promoted into `seq` and removed from the top level |
| New extension added to the canonical list (e.g. `.VID`) | Missing extension is appended to your existing list; custom entries are preserved |

The migrated file is rewritten atomically (write to `.tmp` then rename) so a crash mid-write cannot corrupt your config. If the write fails the tool continues with the migrated values in memory and prints a warning to stderr.
### Quality Presets

| Preset | Use When | Size Reduction | Quality |
|--------|----------|----------------|---------|
| `auto_vmaf` | Default: finds the setting for VMAF 95 per file | 25-55% | Transparent |
| `high_quality` | Archival, max quality | May increase | Excellent |
| `balanced` | General use, fixed quality | 20-40% | Very Good |
| `space_saver` | Already compressed videos | 40-60% | Good |

**Tip:** If files are getting larger, change to `"space_saver"` preset.

See [QUALITY_SETTINGS.md](docs/QUALITY_SETTINGS.md) for detailed quality configuration, including per-encoder quality parameters.

## 📁 Output Structure

The tool preserves directory structure **from the dropped folder onwards**:

**Example:**
```
Input:  Drop C:\Temp\Movies on the exe
        File: C:\Temp\Movies\Action\2024\video.mkv

Output: D:\REFORGED\Movies\Action\2024\video.mp4
```

**Key behaviors:**
- Base directory name is preserved (`Movies` in example above)
- Subdirectory structure is maintained
- **Directories only created if conversion succeeds** (no empty folders)
- Failed/discarded conversions don't create output directories

### Output Formats
- **MP4** → `.mp4` (default for most formats)
- **MKV** → `.mkv` (preserves all audio/subtitle streams & metadata)

## 📚 Documentation

- **[QUICK_START.md](docs/QUICK_START.md)** - Getting started guide with tips
- **[QUALITY_SETTINGS.md](docs/QUALITY_SETTINGS.md)** - Complete quality configuration guide
- **[CHANGELOG.md](docs/CHANGELOG.md)** - Version history and improvements
- **[AGENTS.md](AGENTS.md)** - Developer guide and coding standards

## 💡 Examples

### Scenario 1: Space-Saving Conversion
You have a collection of videos taking up too much space:

```bash
reforge.exe E:\Movies\
# Choose preset "space_saver" in config for maximum compression
# Expected: 40-60% size reduction
```

### Scenario 2: Archive Quality Conversion
Converting high-quality source files for archival:

```bash
reforge.exe --encoder libx265 D:\Archive\
# Use preset "high_quality" in config
# Prioritizes quality over file size
```

### Scenario 3: Re-encode Everything
Force re-conversion of all files including cached and HEVC:

```bash
reforge.exe D:\Videos\
# Answer "y" to both prompts
# Bypasses cache and re-encodes HEVC files
```

### Scenario 4: Output to Different Drive
Convert videos but save to a different drive:

```bash
reforge.exe C:\Videos\
# When prompted for output drive, enter: E:\
# Output will be: E:\REFORGED\Videos\...
```

### Scenario 5: Automated/Scripted Conversion
Run from a script without any interactive prompts:

```bash
reforge.exe --non-interactive --encoder auto D:\Videos\
# GPU auto-detection with automatic CPU fallback on failure
# No user interaction needed
```

## 🔧 Troubleshooting

### Files are getting LARGER after conversion
**Problem:** Quality settings too high for already-compressed videos.

**Solution:**
```json
{
  "quality_preset": "space_saver"
}
```

### Retrying rejected files
Reforge deletes a conversion that saves nothing (`not_beneficial`) or looks worse than allowed (`low_quality`), and does not try that file again. A retry makes sense after an update that improves the measurement (such as 0.14.0), or with another encoder or preset:

- **Terminal**: `reforge.exe --retry-rejected D:\Videos\`, or answer `r` to the re-conversion question (Express Mode does not ask it).
- **Web page**: tick **Retry only the rejected files** in **New Run**. The box is cleared once the run is started.
- **Scripts**: `reforge.exe --non-interactive --retry-rejected D:\Videos\`

Only rejected files in the given folders are converted: good conversions, new files and failed files are left alone. Sources in HEVC or AV1 need no `--force-hevc` or `--force-av1`, but AV1 is never converted to HEVC. Do not leave the option in a task that runs every day: a file that is rejected again would be converted again each time.

### All conversions are discarded
**Problem:** Videos may already be optimally compressed.

**Solution:** 
- This is normal. Original files are already efficient.
- Use `--retry-rejected` with another `--preset` or `--encoder` to try those files again (may not improve size)

### FFmpeg not found
**Problem:** FFmpeg executable not in expected location.

**Solution:**
```json
{
  "ffmpeg_path": "C:\\path\\to\\ffmpeg.exe"
}
```

### Files failing with `incomplete`
**What it means:** the converted file lacks footage that the source should have, because the source is truncated or damaged. FFmpeg can skip such parts without reporting an error, so Reforge compares the durations and looks for holes. The converted file is deleted and the original stays untouched. Up to 1 second or 1% may be missing (5 seconds or 5% for MPEG-TS recordings).

### GPU encoding fails
**Problem:** GPU encoder not available or errors during encoding.

**Solution:** The tool auto-falls back to CPU when `--encoder auto` is set. To force CPU encoding:
```bash
reforge.exe --encoder libx265 D:\Videos\
```
Or in config:
```json
{
  "video_encoder": "libx265"
}
```

### FFmpeg 9: NVENC "sdk version not supported" error
**Problem:** When using FFmpeg 9 with an older NVIDIA driver, you may see:
```
[hevc_nvenc] nvenc sdk version 10.0 is not supported
```
or
```
Driver does not support the required nvenc API version.
```

**Cause:** FFmpeg 9 dropped support for NVENC SDK versions older than 11.1 (requires NVIDIA driver ≥ 610).

**Solution:**
1. Update your NVIDIA driver to version **610 or newer** from the [NVIDIA driver download page](https://www.nvidia.com/Download/index.aspx).
2. Or fall back to CPU encoding: `reforge.exe --encoder libx265 D:\Videos\`

Reforge detects this error and switches to the CPU automatically.

### One small video is encoded on the CPU
GPU encoders have a minimum and a maximum picture size (for example, NVENC refuses 100x100). Reforge encodes such a file on the CPU and keeps using the GPU for the others.

### A 10-bit or HDR video is encoded on the CPU
Some older GPUs encode only in 8 bits. Reforge uses them for 8-bit videos and gives 10-bit videos to the CPU, which keeps their colors. The start-up screen then says "works on this GPU without: 10-bit".

### Files marked `~ low_quality`
**What it means:** Post-encode VMAF verification checks the converted file against the original and discards outputs below `min_vmaf` (default `92.0`) so you never silently lose visual quality; the original file stays untouched.

Reforge automatically snaps seek windows to whole seconds, retries ±1/±2 frame alignment (`trim=start_frame`) when a window drops below VMAF `88.0` (fixing edit-list / VFR MP4 offsets), and verifies indexless `mpegts` / HLS files from frame 0 (`0..15s`) so frames stay aligned. With FFmpeg 5.0 or later, each frame is compared with the source frame nearest in time.

### MPEG-TS / HLS downloads saved with a `.mp4` extension
Reforge probes the real container format via FFprobe (`-show_format`) rather than trusting file extensions alone. Concatenated MPEG-TS / HLS files (even named `.mp4`) automatically re-encode ADTS AAC audio (`-c:a aac`), omit `-err_detect explode`, tolerate benign segment-boundary demuxer warnings, normalize raw codec tags (`[27][0][0][0]` → `H264`), and verify VMAF from frame 0.

### GPU benchmark is slow or stale
**Problem:** First run takes extra time for benchmarking, or cached benchmark results are outdated.

**Solution:** Results are cached after the first run, so subsequent launches are fast. Reforge saves the graphics cards, driver versions and FFmpeg build with them and tests again by itself when one changes, or after 30 days. A new driver for one card does not discard the speed measured on another vendor's card. To force a fresh benchmark:
```bash
reforge.exe --rebenchmark D:\Videos\
```

### Multi-GPU not distributing work
**Problem:** Only one GPU is being used.

**Solution:** Multi-GPU distribution only works with NVIDIA GPUs. AMD and Intel encoders don't support device selection through FFmpeg. Make sure you have multiple NVIDIA GPUs with up-to-date drivers.

### WSL: GPU encoding fails or falls back to CPU
**Problem:** On WSL2, the tool logs `Configured encoder "hevc_nvenc" is not available on this system` and falls back to `libx265`.

**Solution:** GPU encoding on WSL2 requires the [NVIDIA CUDA on WSL](https://docs.nvidia.com/cuda/wsl-user-guide/) driver installed on the **Windows host** (not inside WSL). Verify with:
```bash
nvidia-smi   # Should show your GPU inside WSL
```
If `nvidia-smi` doesn't work, install the latest NVIDIA Game Ready or Studio driver on Windows. The CUDA driver is forwarded into WSL2 automatically. AMD and Intel GPU encoding are not available on WSL.

## 📊 Conversion Statistics

After processing, you'll see a comprehensive summary:

```
╔════════════════════════════════════════════════════════════════╗
║           VIDEO CONVERSION SUMMARY                             ║
╠════════════════════════════════════════════════════════════════╣
║ Files Analyzed:     25                                         ║
║ Files Converted:    12                                         ║
║   → Improved:       8                                          ║
║   → Discarded:      4                                          ║
║ Files Skipped:      11                                         ║
║ Files Errored:      2                                          ║
╠════════════════════════════════════════════════════════════════╣
║ Original Size:      2.5 GB                                     ║
║ Final Size:         1.8 GB                                     ║
║ Space Saved:        700.0 MB (28.0%)                           ║
╚════════════════════════════════════════════════════════════════╝
```

## 🏗️ Architecture

- **GPU Auto-Detection** - Trial-encode verification ensures encoder actually works before use
- **Encoder-Specific Quality** - Each encoder gets its own quality normalization (CRF, CQ, QP, global_quality)
- **Fallback Manager** - GPU error recovery with automatic CPU fallback, kept for the rest of the run
- **Producer-Consumer Pipeline** - Concurrent file processing with configurable queue size
- **BLAKE3 Hashing** - Fast file identification (partial or full hash), saved so that unchanged files are not read again
- **Frames Kept on the GPU** - NVENC encodes of common sources decode with NVDEC and never copy frames to system memory
- **SQLite Database** - Centralized conversion cache (`conversions.db` next to executable) with WAL mode
- **Run History** - Each invocation is a row in `runs`; `run_files` keeps the files each run handled, so older runs keep their file list when a file is processed again
- **Atomic File Operations** - Safe writes with temp files and rename
- **Enriched Metadata** - Source codec, container, resolution, duration, timestamps stored per conversion
- **Query Subcommands** - Seven built-in commands to inspect conversion history, including an interactive HTML dashboard
- **Smart Progress Reporting** - FFmpeg progress parsing via stdout
- **Multi-GPU Distribution** - Speed-balanced work distribution across NVIDIA GPUs, with `max_encodes_per_gpu` enforced when each encode starts

## 🛠️ Developer Workflow

### Makefile Targets

| Target | Description |
|--------|-------------|
| `make` / `make all` | Lint + test + build (auto-detects OS) |
| `make build` | Development build for current OS |
| `make release` | Production build (stripped symbols, smaller binary) |
| `make test` | Run all tests (auto-downloads sample video if missing) |
| `make test-short` | Fast unit tests only (skip integration tests) |
| `make test-cover` | Tests with per-package coverage summary |
| `make cover-html` | Generate and open HTML coverage report |
| `make test-race` | Tests with Go race detector |
| `make lint` | Format (`go fmt`) + static analysis (`go vet`) |
| `make tidy` | Tidy and verify Go module dependencies |
| `make download-sample` | Download Big Buck Bunny sample video (interactive menu) |
| `make clean` | Remove build artifacts and coverage files |

### Sample Videos for Testing

The test suite uses Big Buck Bunny sample clips. Run `make download-sample` for an interactive menu offering:
- **10-second clips** at 360p, 720p, or 1080p (~5 MB each, recommended for tests)
- **Full movie** at 480p, 720p, or 1080p

`make test` automatically checks for sample files and prompts to download if missing (interactive terminals only).

## 🤝 Contributing

This is a personal project, but suggestions and bug reports are welcome! Please check existing documentation before opening issues.

## 📝 License

Copyright (C) 2026 Ydakilux

Reforge is free software: you can redistribute it and modify it under the terms of the [GNU General Public License, version 3](LICENSE). It comes without any warranty.

The Go libraries it is built with use the MIT, BSD and CC0 licenses, which are compatible with the GPL v3. Each download contains their texts in `THIRD_PARTY_LICENSES.txt`. FFmpeg is a separate program with its own license.

## 🙏 Acknowledgments

- Built with [Go](https://golang.org/)
- Uses [FFmpeg](https://ffmpeg.org/) for video encoding
- BLAKE3 hashing via [zeebo/blake3](https://github.com/zeebo/blake3)
- SQLite via [modernc.org/sqlite](https://pkg.go.dev/modernc.org/sqlite) (pure Go, no CGO)
- Logging via [logrus](https://github.com/sirupsen/logrus)

---

**Made with ❤️ for efficient video storage**
