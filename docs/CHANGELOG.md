# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.1.0/).

---

## [Unreleased]

### Added
- **Remove duplicates at the end of a run**, on the web page and in the terminal. Each video with the same content as another one is listed with the one that stays. Nothing is ticked at first, every byte is compared before a video leaves, it goes to the Recycle Bin, and one always stays. The list is still there after a restart.
- **The web interface can be installed on the home screen** of a phone or tablet and opens like an app.
- **Recent folders** on the **Convert** and **Live** pages, to convert a folder again in two touches.
- **A progress bar while originals are replaced**, on the web page and in the terminal, with the video in progress. Between two drives it follows the data copied.
- **Files that are not converted are counted during a run**, under the progress bar: skipped, rejected and failed, with the reasons. On the web page, open the line to see the files. They still do not count in the progress or the time left.
- **What happens before the first conversion is visible**: the search for videos, then the check of each one with its name, how much of it is read and how many are left. Reforge also says when a drive does not answer, or that it waits for a drive after a restart.
- **Expand all** and **Collapse all** for the folders of the queue, which now lists every folder from the start. Folders you open or close stay that way while the page updates.
- **Undo** after removing something from the queue, and swipe to the left to remove a file on a phone.
- **Keep going anyway** when the run is paused because the PC is in use.
- **The left menu can be reduced to its icons**, and stays so on that device.
- **Mouse and touch in the terminal**: every button, menu entry and list line can be clicked.
- Light and dark themes in the web interface and in the terminal. Both follow the device; the web interface also lets you choose in **Settings**.

### Changed
- **The default format follows your graphics card**: AV1 if the card makes it, H.265 otherwise, in the web page, the terminal and with `--non-interactive`. A format that you saved stays. `auto_hevc` is the new name of the old `auto`. Videos that you converted to H.265 earlier are converted again to AV1: the web page shows how many, and the terminal asks first. The same now applies to **videos that were H.265 from the start**, which were skipped before. See [Which format by default](ENCODERS.md#which-format-by-default).
- **The web page measures your graphics card by itself** before the first conversion in a format (about 20 seconds), to find how many files to convert at once. Before, it stayed at one file until **Test this PC** was used. A number of files that you chose is kept.
- **Error messages are written for everyone**, in the web page, the terminal and the history: what happened, whether the videos are safe, and what to do. The technical detail comes last.
- **Originals** warns before you press Replace when the Recycle Bin is too small, with the sizes and how to enlarge it, and explains which videos are not in the list.
- **Videos that are already in a modern format are recognized by their format, before the slower check that reads up to 48 MB of each file** (all of it when `use_partial_hash` is off). From a slow network drive that check took minutes per video.
- **Stop and Ctrl+C no longer wait for a slow or missing drive.** They act in every step, also before the first conversion starts (search, check, speed test). If something still takes long, Reforge says so, closes after 20 seconds at most, and a second Ctrl+C closes it at once. The run continues at the next start of the web server as before.
- The terminal no longer asks to write the encoder it found into `reforge.json`.
- **New design for the web interface and the terminal**, made for phone, tablet and PC alike: large buttons, menu at the bottom on a phone and on the left on a PC, and one bar that shows what the run has converted, saved and still has to do.
- **New names in the web interface**: New Run is now **Convert**, Runs History is **History**, Stats & Dashboard is **Stats**. The language choice moved to **Settings**.
- **Stopping right now needs a one second press** on the web page, because the work on the current files is lost.
- **The terminal shows the result of each file** during a run instead of the technical log. `l` shows the log.
- **The main menu is shorter**, so the numbers of its entries changed. **Stats** now contains the formats, the rejected files and the errors.
- In the setup questions of the terminal you can go back to the previous one.
- Sizes are written in Go and Mo in French.
- The web pages no longer load anything from the internet. The HTML file made by `reforge.exe dashboard` still does.

### Fixed
- Saving a setting in the web page during a conversion no longer replaces the automatic choice of the encoder by the one in use.
- If the port of the web interface is already in use, `reforge.exe serve` says so and how to solve it.

---

## [0.19.0] - 2026-12-31

### Added
- **The new files take the places of the originals.** For each video you select, the original goes to the Recycle Bin and the converted file moves from `REFORGED` into its folder, with the same name. It works between drives too. If a step fails, everything is put back, and no other file is ever overwritten. The history follows the file, and later runs do not convert it again.
- **Originals that you already removed**: their new files that are still in `REFORGED` can move into place too.
- **Replace all** on the Live page, and **Select all** on the Originals page. The confirmation shows how many of them have no quality score.

### Changed
- In the terminal, the end of a run and the Originals list offer the same replacement: **a** selects all, **Enter** and **y** confirm. **b** only sends the originals to the Recycle Bin, as before. The web page has the button **Only the Recycle Bin** for it.

---

## [0.18.0] - 2026-12-31

### Added
- **Reforge offers to clean up the originals when a run ends.** The Live page of the Web UI and the final screen in the terminal propose to send the originals of that run to the Recycle Bin, with the quality of each copy. Nothing is ticked in advance and nothing moves unless you confirm it. On the Live page the offer is still there days later, until you choose **Not now**, and each run in **Runs History** has it too. Runs with `--non-interactive` never ask.
- **Originals in the terminal**: a new entry in the main menu lists all the originals whose converted copy is in place. It follows the same rules as the Originals page of the Web UI. The entries after **Recent runs** move down by one number.
- The Originals page can show the originals of one run only.

---

## [0.17.0] - 2026-12-31

### Added
- **Notifications on your phone** when a run finishes, stops, cannot start, loses the graphics card or waits because the drive is full, through the free app [ntfy](https://ntfy.sh). Off by default: tick the box in **Settings** of the Web UI, subscribe to the secret channel it shows, and send a test. The messages hold only counts, sizes and durations, never names of videos or folders. `notify.server` in `reforge.json` selects your own ntfy server. See [Phone notifications](WEB_UI.md#phone-notifications).
- **The PC stays awake during a conversion** (Windows), also while the run is paused. The screen may still turn off, and closing the lid or choosing Sleep works as usual.
- **Runs started from the Web UI survive a restart.** The current run and the queue are saved in `pending_runs.json` and continue when Reforge starts again. Files that are already done are not converted again. **Cancel now** still empties the queue.
- **A full drive makes Reforge wait instead of failing file after file.** It checks the free space before each file, and also waits if the drive fills up during an encode. It continues by itself once there is room.
- **Originals page in the web interface**: lists the originals whose converted copy is still in place, with its quality score or "Not measured", and sends the ones you tick to the Recycle Bin. Nothing is ever deleted for good: an original stays if its drive has no Recycle Bin, if the bin has no room for it, or if the copy cannot be read or is shorter than the original.

### Changed
- **After a GPU failure, Reforge goes back to the GPU when it works again**, for example after a driver restart. It tests the GPU between two files, first after 1 minute and then up to every 30 minutes. Before, the rest of the run used the CPU.
- **Changing the PIN in the web settings needs the current PIN** on networks that are allowed in without it. The PC itself is exempt. The same rule protects the Originals page.

### Fixed
- **FFmpeg stops together with Reforge** when Reforge crashes or is ended in the Task Manager. Before, it kept writing for a while, and could spoil the file in progress if Reforge was started again right away.
- **A run that was interrupted before its first file ended shows 0 kept files** in the history instead of 1.

---

## [0.16.0] - 2026-12-30

### Added
- **The web interface can skip the PIN on networks you trust.** Two options in Settings, both off by default and applied at once: "No PIN through Tailscale" (`web.no_pin_tailscale`) and "No PIN from this PC and its local network" (`web.no_pin_local`). The PIN is still asked from every other network, behind a reverse proxy that names its visitor (`X-Forwarded-For` and similar), and under a public domain name. Leave the local network off if a reverse proxy without these headers publishes Reforge, or on a laptop used on public Wi-Fi.
- **Sizes per codec in the statistics**: the number of files, the size before, the size after and the space saved, for H265, for AV1 and in total. Shown under **Stats** in the terminal, by `reforge stats` and in the Web UI under **Stats & Dashboard**. In the terminal this table replaces the lines "Kept original", "Kept converted" and "Space saved".

### Changed
- **The drive filter of the Web UI applies to the whole dashboard**: the totals, the sizes per codec, both small charts and the recent conversions. Before, only the history chart and the recent conversions followed it, and a drive without recent conversions showed an empty list.
- **Documentation**: the README is a short overview now. The details moved to separate pages in `docs/`: usage, web interface, encoders, configuration, quality, troubleshooting and development. New screenshots with made-up file names.

### Fixed
- **The worker charts of the Web UI show local time** instead of UTC.
- **`d:\` and `D:\` count as one drive.** The drive letter was stored as typed, so the same drive could appear twice in the statistics, and a file converted from `d:\` was converted again from `D:\`. The database is corrected at the first start. A file that was stored under both spellings then counts once.

---

## [0.15.0] - 2026-12-30

### Fixed
- **The automatic GPU test accepted cards that then failed on the videos.** It encoded one small picture with default settings. It now encodes 40 frames in 1080p with the settings of a real conversion.
- **A GPU that supports only part of the settings is used with the ones it supports**: 10-bit, temporal AQ, look-ahead and B-frame references are tried one by one, and those that the card refuses are left out. Before, the automatic choice ignored this, so such a card failed on the first video and the whole run went to the CPU. The start-up log and screen name what is left out.
- **On a GPU that encodes only in 8 bits, a 10-bit video goes to the CPU**, which keeps its colors. The other videos still use the GPU. Before, that file moved the whole run to the CPU.
- **A GPU that fails the start-up speed test is no longer used for the run.** The next best GPU encoder for the same codec takes over, or the CPU when there is none or when `--encoder` was given. The next start tests the GPU again.
- **AV1 on AMD cards (`av1_amf`) works.** The quality values were on the wrong scale, so files came out larger than the source and were rejected. They now give about the same VMAF as `hevc_amf`. A `custom_quality_*` value for `av1_amf` is now on the 0–63 scale and has to be chosen again.
- **The quality of AV1 videos from AMD cards is measured.** These cards store 1080 lines as 1082 with a note to cut off two, which the measurement ignored. Needs FFmpeg 7.1 or later.
- **AMD cards no longer mark ordinary videos as HDR** when the source does not name its colors.
- A failed measurement of parallel jobs is no longer saved as "0 jobs".

### Changed
- The test of a saved or given GPU encoder is remembered like the automatic one, so later starts skip it. The first start after this update tests once more.
- **The start-up speed test converts a video file** instead of a picture that the CPU draws, which could be slower than the GPU and distort the result. It takes 10 seconds of a 1080p H.264 or HEVC video among the files given at the start, and a generated video when none fits. The number of parallel jobs is measured in the same test, so the test is shorter.

---

## [0.14.0] - 2026-12-30

### Added
- **Retry only the rejected files**: `--retry-rejected`, the answer `r` in the terminal questions, or a box in **New Run** of the Web UI. It converts the files that an earlier run discarded as "not beneficial" or "low quality" in the given folders, and leaves good conversions and all other files alone. Use it once after this update, because the wrong scores described below made Reforge reject good conversions. Nothing is retried unless you ask.

### Fixed
- **Quality scores were often far too low, because frames were compared with the wrong frame.** MKV rounds times to the millisecond, so up to one frame in three was compared with the previous picture. Videos with a variable frame rate had the same problem in the Auto-VMAF search. Auto-VMAF then searched longer, chose larger files than needed, or rejected good conversions as "Low VMAF" or "already optimal". Files rejected by an earlier version are not tried again by themselves; use `--retry-rejected` for that. Needs FFmpeg 5.0 or later, and older versions measure as before.
- **A video that is too small or too large for the GPU encoder no longer moves the whole run to the CPU.** Only that file is encoded on the CPU. A real GPU failure still switches the run.

### Changed
- **Faster Auto-VMAF**: the search starts from the balanced preset, aims for the target instead of halving the range, stops when a lower setting brings nothing, and no longer encodes up to 10 extra seconds per test clip. The measurement adapts to the number of CPU cores: with many cores it decodes in software and measures several samples at once, with few cores it decodes on the GPU. A 4K measurement needs about half the memory on a PC with 24 CPU threads. Test encodes stay on the GPU with NVIDIA.
- **Faster NVIDIA encodes**: the decoded frames stay on the GPU instead of passing through system memory. On an RTX 5070 Laptop, a 4K HDR HEVC video took 28% less time, a 4K H.264 video 6% less, and the video, audio and subtitles were identical. Applies to H.264, HEVC and VP9 sources in 4:2:0. Other files, such as rotated ones, are decoded as before, and a file that does not work this way is encoded again the usual way.
- **Faster re-runs**: the hash of each file is saved with its size and dates, so unchanged files are no longer read again. A changed file is still detected, even if its size and modification date are the same. The first run after the update reads every file once more. Drives without a change time (FAT, exFAT) are read as before.
- **A new graphics card, driver or FFmpeg is noticed at the next start**: Reforge tests the encoders and measures the parallel jobs again by itself. Before, the old result was used for up to 30 days unless `--rebenchmark` was given. This works for NVIDIA, AMD and Intel cards, several cards, or none. `reforge serve` checks at each batch, without a restart. The first start after this update tests once more.
- **A saved encoder follows a card swap**: if `video_encoder` names a GPU encoder that no longer works, the best GPU encoder of this computer for the same codec is used, and the CPU only if there is none. `--encoder` is still taken literally.

---

## [0.13.0] - 2026-12-30

### Added
- **The whole display is available in English and French**: the web pages, the terminal, the reports, the messages of a run and the HTML dashboard. The language follows the system; change it with the EN / FR buttons of the Web UI, **Language** in the main menu, `--lang` or the `language` setting. It is one choice for the whole program, and it applies at once. The command-line help and the technical start-up log stay in English.
- **License**: Reforge is released under the GNU GPL, version 3. The downloads include the license texts of the libraries it uses (`THIRD_PARTY_LICENSES.txt`).

### Changed
- **The Web UI answers on this machine only by default** (`127.0.0.1:8300`). A saved `web.listen_addr` is kept. When the address is open to the network and no token is set, Reforge creates a PIN, saves it and shows it in the terminal header.
- **A GPU encoding failure switches the run to the CPU automatically**, with one log message. The former question froze the terminal UI, because the answer could never reach it.
- **Files already converted to HEVC are converted again when you choose AV1**, from the original. The HEVC copy is kept. AV1 to HEVC is skipped, and so is a codec that was already tried.
- **`--non-interactive` asks nothing**: it writes to the source drive unless `default_output_drive` is set, and exits at the end instead of waiting for a key.
- **Progress leaves out files that need no conversion**, so a re-run starts near 0% and covers only the files to encode. Reforge now analyses the files without waiting for the encoder, to know this early.

### Fixed
- **A GPU that stops during an encode now switches the run to the CPU**; before, every file failed. The warning about the switch, and other messages from parts started before the conversion screen, now reach the screen and the log.
- A PC without a visible NVIDIA GPU or driver is reported as such, no longer as "driver too old".
- `--non-interactive` no longer opens the output folders at the end.
- The run history of the Web UI shows local time.
- The log files no longer contain an internal marker.
- **Truncated and damaged sources are no longer kept as good conversions**: an output that lacks footage fails with `incomplete` and the original is left untouched.
- **MP4 audio tracks**: with several tracks, each one now gets its own codec option in source order. Previously a file with a DTS track before an AAC track had its tracks swapped.
- **Web UI batches are never lost** when several are started at the same moment.
- **The total remaining time** no longer counts skipped files as finished work, which made it far too short on re-runs.
- **Stray log lines** no longer appear below the terminal UI.
- **FFmpeg 6** works again: `-apply_cropping` is only used when FFmpeg offers it as a file option (7.1 and later).

### Security
- The Web UI refuses requests sent by other web sites and, without a token, unknown host names; it locks addresses that guess PINs, no longer runs script hidden in folder names, and keeps the token out of the log. `reforge.json` is readable by its owner only.

### Removed
- Unused code and the unused settings `mediainfo_path` and `gpu_preset`. Existing config files still load. MediaInfo is not needed.

### Developer
- User texts go through `internal/i18n` (Go) or the `I18N` dictionaries (Web UI). Tests fail when one language is missing.
- `Test` workflow, started by hand from the GitHub Actions page.

---

## [0.12.5] - 2026-12-23

### Added
- **Folder-grouped Web UI Queue with live file & folder removal** — reworked the Live tab Queue into collapsible folder cards showing per-folder counts, sizes, active badges, a **Remove folder** button, and per-file **✕** remove buttons for waiting items (currently encoding files remain protected). Extended `POST /api/queue/remove` (`fileNum` / `folder`), added `Hub.RemoveQueueFile` / `Hub.RemoveQueueFolder` (updating global progress counts & bytes live), and added thread-safe `Controller.SkipFiles` / `IsFileSkipped` checked by both `discovery.Produce` and `pipeline` workers.

### Fixed
- **False `~ low_quality` VMAF discards from ±1-frame seek boundary mismatches** — snapped `VerifyWindows` seek timestamps to whole seconds on videos >60s and added automatic `trim=start_frame=k` (±1 / ±2 frame) realignment retry in `quality.Verify` whenever a sought VMAF window scores `< 88.0`, eliminating false discards on MP4s with B-frame / edit-list `start_time` offsets or VFR gaps while preserving real low-quality protection.

---

## [0.12.4] - 2026-12-23

### Fixed
- **Readable source codec names & target codec display** — added `ffmpeg.ReadableCodec` so raw MPEG-TS/Matroska byte tags such as `[27][0][0][0]` or `[0][0][0][0]` are recorded as readable codec names (`h264`, `hevc`, `av1`) instead of opaque byte codes, normalized legacy `[27][0][0][0]` / `[36][0][0][0]` / `[0][0][0][0]` rows in the Web UI (`fmtCodec`), and updated the Dashboard Recent Conversions `Source → Target` column to always show `→ AV1` / `→ HEVC` whenever an encode targeted a codec (including `low_quality` and `not_beneficial` rows).
- **Post-encode VMAF frame alignment on MPEG-TS / HLS files** — added `quality.IsIndexlessContainer` / `VerifyWindowsForContainer` so post-encode VMAF verification on indexless `mpegts` / `mpeg` containers verifies an unseeked frame-0 window (`StartSec = 0`, omitting `-ss`) instead of fast-seeking into an indexless stream and falsely discarding good encodes with mismatched frames.

---

## [0.12.3] - 2026-12-23

### Added
- **Actionable FFmpeg error summaries everywhere** — added `ffmpeg.SummarizeError` to extract concise failure reasons (e.g., `corrupt_stream`, `gpu_error`, disk-full/muxer errors) from FFmpeg stderr, surfaced them directly on TUI/Web UI `✗ FAILED` lines, stored them in SQLite (`conversions.error` / `run_files.error`) instead of bare `rc_1`, routed verbose multi-line FFmpeg stderr dumps to the log file only, displayed error details in the TUI Runs Browser, and added hover tooltips + clean wrapping to Web UI error badges.
- **Reforge favicon & header branding** — embedded a 64×64 HiDPI Reforge icon served at `/favicon.png` and `/favicon.ico` (unauthenticated, uncompressed PNG), linked it in the Web UI `<head>`, replaced the placeholder header SVG with the real Reforge logo, and embedded the icon in the standalone HTML Dashboard tab and header.

### Fixed
- **False-positive corrupt-stream abort on MPEG-TS / concatenated HLS files** — removed the benign MPEG-TS demuxer warning (`corrupt input packet` at HLS segment boundaries) from the instant-kill watchdog while keeping fatal decoder error detection (`invalid nal unit size`, `error submitting packet to decoder`, `failed to parse obu`), added `-show_format` to `ffmpeg.GetMediaInfo` to detect `mpegts` containers even when saved with a `.mp4` extension, forced `-c:a aac` for probed `mpegts` inputs (preventing `aac_adtstoasc` crashes), and omitted `-err_detect explode` for MPEG-TS inputs.

---

## [0.12.2] - 2026-12-23

### Added
- **GPU parallelism sweep in PC Advisor (`Test PC & Recommend`)** — `RunPCAdvisor` now runs a fast 1–4 simultaneous GPU stream sweep (`benchmark.RunFileParallelSweep`, requiring ≥5% combined throughput gain per added job and stopping early on regression/session limits), persists the result to `benchmark_cache.json`, and uses the measured parallelism in both Web UI and TUI recommendations instead of falling back to `1`.

### Fixed
- **`av1_nvenc` CQ scale calibration & Auto-VMAF search ceiling** — recalibrated `av1NvencCQTable` for NVIDIA's 0–63 AV1 `-cq` scale (`high_quality` 25–32, `balanced` 30–37, `space_saver` 35–43) so fixed-preset AV1 encodes no longer overshoot HEVC bitrate, and raised `AV1NvencEncoder.SearchBounds()` from `(18, 38)` to `(20, 48)` so Auto-VMAF can reach target VMAF 95 on clean footage.
- **TUI Advisor language consistency & clarity** — standardized all Advisor progress messages, profile titles, subtitles, and summaries in the TUI to English, added explicit baselines (`(HEVC baseline)`, `vs HEVC`, `vs 1 job`, combined parallel FPS), widened the table layout, and added a `Press [Enter], [Esc], or [q] to return to the main menu.` prompt after saving a profile.

---

## [0.12.1] - 2026-12-19

### Changed
- **Documentation & release archive README** — updated the project introduction in `README.md` and `Makefile` to highlight the **CLI**, interactive **Terminal TUI**, and embedded **Remote Web UI & Telemetry Server**.

---

## [0.12.0] - 2026-12-19

### Added
- **Adaptive PC-in-use mode (`internal/activity`)** — detects keyboard/mouse activity (`GetLastInputInfo`) and fullscreen games/videos (`SHQueryUserNotificationState`):
  - `eco` (default): lowers FFmpeg to `IDLE_PRIORITY_CLASS` + Windows EcoQoS, limits affinity to the upper half of logical CPUs, and caps active workers to 1; restores full speed after `idle_minutes` (default 3).
  - `pause`: suspends FFmpeg processes (0% CPU/GPU) without overriding manual `[p]` pauses; excludes auto-pause intervals from elapsed timers and ETAs.
  - `off`: always 100%.
  - Live switching via `[e]` in the TUI, `POST /api/activity` in the Web UI, `--activity-mode` / `--idle-minutes` CLI flags, and `reforge.json`.
- **Web UI Settings tab & Express TUI setup** — new **Settings (`#config`)** tab (`GET/POST /api/config`) to edit and save `reforge.json` defaults, pre-fill **New Run**, and enable `express_setup` (skipping redundant TUI wizard prompts).
- **PC Hardware & Codec Advisor (`Test PC & Recommend`)** — 4s 1080p real-world encode + VMAF benchmark available in both the Web UI (`POST /api/advisor/run`) and TUI Launcher (`Test PC & Recommend`), with 1-click profile saving to `reforge.json`.
- **Per-Run & Live Concurrency History (`run_concurrency_samples`)** — tracks active vs configured parallel workers over time in SQLite (`GET /api/runs/{id}/concurrency`) and renders ECharts step charts in both Live and Runs History tabs, along with live saved-space totals for in-progress runs.
- **Web UI Fluidity, Full FR/EN i18n, Hash URLs & Queue Polish** — HTTP Gzip compression, `requestAnimationFrame` SSE coalescing, in-place progress bar updates, incremental log appending, `🇫🇷 FR / 🇬🇧 EN` switcher, `#live`/`#launch`/`#runs/<id>`/`#dashboard`/`#config` URL persistence, highlighted active queue rows, sorted run folders, and companion Web server staying active until `Esc` after a run.
- **Web UI request/DB/SSE timing logs** — `timingMiddleware`, `withStore` open/query timing, SSE snapshot/connect/disconnect logs, and client-side `console.warn` for slow API calls (`>= 500ms`) to diagnose latency spikes.
- **Web UI "Reforge Media-Ops" Desktop & Mobile Redesign** — unified dark slate-violet tonal design system (`#100D16`–`#37333E`, `Hubot Sans` / `Commissioner` / `Reddit Mono` with `tabular-nums`, inline SVG navigation icons, segmented `EN / FR` toggle, zero Tailwind/build dependency), side-by-side Live controls & touch-friendly mobile action grid, full-height sticky Runs History sidebar on desktop + `◀ / dropdown / ▶` & horizontal peek carousel on mobile, shared-root path deduplication, and collapsible folder accordion cards with per-folder space savings, **Saved only** filter, and responsive 2-line mobile file rows.

### Fixed
- **QuickTime `.mov` container cropping (`clap`) on FFmpeg 7+** — added cached `ffmpeg.SupportsApplyCropping` detection and passed `-apply_cropping codec` before `-i` across main conversion, CPU fallback, Auto-CRF calibration, and VMAF/SSIM verification (ignoring container `Frame Cropping` while preserving codec macroblock cropping), plus a post-encode resolution mismatch warning.
- **Web UI SSE auto-reconnect & non-blocking load** — added automatic `EventSource` reconnect + 30s watchdog + 5s `/api/status` fallback polling when SSE drops, and added `defer` on the external ECharts `<script>` so a slow CDN never blocks page load.
- **TUI Web UI URL missing during setup** — handled `msgSetWebURL` during `phaseSetup` so the header URL and `Web UI still active` summary bar display reliably.
- **TUI alt-screen line duplication** — removed trailing newlines in `View()` / `renderInner()` and clamped title width so Windows Terminal never overflows `m.height`.
- **Case-insensitive folder & file ordering** — `OrderFilesByFolder` in `internal/discovery` and both TUI/Web run views sort folders and files case-insensitively.

---

## [0.11.0] - 2026-11-28

### Added
- **Embedded HTTP + SSE Remote Control & Telemetry Web Server (`internal/webui`)** — responsive dark-theme single-page Web UI bound by default to `0.0.0.0:8300` (`web.enabled`, `web.listen_addr`, `web.auth_token` in `reforge.json`). Works both automatically as a companion server during CLI/TUI runs (bidirectional Pause / Resume / Finish Current / Cancel Now sync with the terminal TUI) and in persistent daemon mode via **`reforge serve`** or the **Web remote server** main-menu item.
- **4-tab Remote Web Interface** — **Live** (real-time SSE progress bars, sub-stages, ETAs, live KPIs, scrolling log), **New Run** (remote drive & folder browser to launch HEVC/AV1/Auto-VMAF/Film-Grain batches from a phone or another PC), **Runs History** (interactive two-pane run & file inspector), and **Dashboard & Stats** (live ECharts analytics over `conversions.db`).
- **Reverse-Proxy & PIN Authentication Ready** — SSE endpoint emits `X-Accel-Buffering: no` and `Cache-Control: no-cache, no-transform`; optional constant-time PIN / Bearer token authentication (`--web-token` / `web.auth_token`) with `HttpOnly` cookie support (`X-Forwarded-Proto` aware).
- **Live Auto-CRF & VMAF progress improvements** — `Auto-CRF` and post-encode `Verify` stream continuous `1% → 100%` progress, granular sub-stage labels, and per-iteration VMAF log lines; 4K `Auto-CRF` uses strict keyframe-aligned `2 × 4s` clips for 6–8× faster calibration.

---

## [0.10.0] - 2026-11-28

### Added
- **AV1 encoding support (CPU & GPU)** — added `libsvtav1` (10-bit `yuv420p10le`, 2D resolution-aware `CRF × speed-preset` matrix, `tune=0:enable-qm=1:qm-min=0`, optional Film Grain Synthesis `film-grain=N:film-grain-denoise=1`), hardware encoders (`av1_nvenc`, `av1_amf`, `av1_qsv`), and `"auto_av1"` hardware auto-detection with 30-day caching in `benchmark_cache.json`.
- **10-bit & HQ upgrades for HEVC encoders** — `libx265` (`yuv420p10le -profile:v main10 -x265-params aq-mode=3`), `hevc_nvenc` (`p010le -tune hq -rc vbr -spatial-aq 1 -temporal-aq 1 -rc-lookahead 32 -b_ref_mode middle` with automatic fallback on GPUs without B-ref support), `hevc_amf`, and `hevc_qsv` now encode in 10-bit and honour `custom_quality_sd/720p/1080p/4k` config overrides.
- **VMAF / SSIM quality verification (Level 1)** — smart-sampled post-encode verification (`internal/quality`) measures objective perceptual quality before moving outputs to `REFORGED\`, automatically discarding files below `min_vmaf` (default `92.0`) with `note='low_quality'`.
- **Auto-CRF per-file calibration (`auto_vmaf`, Level 2)** — `--auto-crf` / `--preset auto_vmaf` extracts short video-only reference clips (`-c:v copy`) and performs bounded binary search to find the highest CRF/CQ achieving `target_vmaf` (default `95.0`), with early `not_beneficial` abort when a video stream is already optimal.
- **Dolby Vision protection** — FFprobe stream inspection (`codec_tag_string` `dvhe`/`dvh1`/`dav1` and `DOVI` side data) automatically skips Dolby Vision sources (`note='dolby_vision'`) so dynamic RPU metadata is never silently stripped, while static HDR10 colour tags continue to pass through. Also prevents regressing `already_av1` files to HEVC.
- **Interactive TUI codec, preset & film-grain wizard** — setup TUI adds `Target video codec` (`HEVC` vs `AV1`), `Quality preset` (`Auto-VMAF 95` / `High Quality` / `Balanced` / `Space Saver`), and `Film Grain Synthesis` (`0` / `6` / `10` when `libsvtav1` is active), dynamically adjusting recommended parallel jobs and live stage labels (`Auto-CRF`, `AV1 q=28`, `Verifying VMAF`).
- **Full SQLite, CLI, Runs Browser & HTML Dashboard telemetry** — schema auto-migrates `target_codec`, `effective_crf`, `vmaf_score`, `vmaf_min`, `quality_metric` on `conversions` and `run_files` (with legacy backfill) plus `film_grain` on `runs`; `stats`, `recent`, the two-pane Runs Browser, and the ECharts HTML Dashboard all surface target codecs, CRF, VMAF KPIs, and new skip/discard categories (`already_av1`, `dolby_vision`, `low_quality`).
- **New CLI flags** — `--preset`, `--auto-crf`, `--target-vmaf`, `--min-vmaf`, `--no-verify`, `--film-grain`, `--force-av1`.
- **Runs database** — every conversion invocation creates a row in a new `runs` SQL table; every `conversions` record now carries a `run_id` linking it back. Legacy databases are auto-migrated by clustering existing records on `converted_at` (>10 min gap = new run) into synthesised runs tagged `note='legacy'`.
- **Interactive launcher menu** — running `reforge.exe` with no arguments drops into a Bubble Tea menu: Start conversion, Recent runs, stats, errors, recent, not-beneficial, formats, space-saved, dashboard, quit. Stats render into a scrollable viewport; any key returns to the menu.
- **Recent runs browser** — two-pane interactive view of all runs. Left pane lists runs newest-first with size totals; right pane shows the selected run's meta (timestamps, encoder, output drive, source paths, stats) plus the full file list. Tab toggles focus, PgUp/PgDn scrolls, Esc returns.
- **Destination-drive space warning** — setup TUI raises a warning step when the chosen output drive's free space is less than the worst-case bytes that will be written there. Suppressed when no risk is detected.
- **Source/destination echo in summary** — the final TUI summary echoes resolved source paths and destination folders so users can verify them before dismissing the screen.
- Store interface: `CreateRun`, `FinalizeRun`, `GetRuns`, `GetRunFiles` methods plus `RunInfo`, `RunStats`, `RunSummary`, `RunFileRecord` types.
- **FFmpeg 9 compatibility** — `hevc_nvenc` encoder error detection now recognises the new `nvenc sdk version X.Y is not supported` message emitted when FFmpeg 9 is used with an NVENC SDK older than 11.1. Error messages include a reminder to update NVIDIA drivers. `hevc_amf` encoder error detection now handles the `amf_dx11` and hardware memory mapping failure patterns introduced by FFmpeg 9's AMF enhancements.
- **Per-run file history** — new `run_files` table records every file each run handled, so re-processing a file in a later run no longer rewrites earlier runs. Created and back-filled once from existing `conversions` rows on first launch (runs already rewritten by older versions cannot be recovered). A failed re-attempt is recorded in its own run only.
- **Confirmation before cancelling** — `q` / Ctrl+C during a conversion now asks `[y]` to confirm before killing all running encodes; any other key dismisses the prompt.
- **Per-GPU concurrency limit** — `MaxEncodesPerGPU` is enforced when an encode starts (`GPUSlots`), not only when jobs are queued; a job can spill to a less busy GPU.
- `tui.NewPlain(w)` — plain-text UI used when stdout is not a terminal (and by tests).
- Tests: fake-`ffmpeg`/`ffprobe` based coverage for `--force-hevc` and cancellation, plus regression tests for each fix below.

### Changed
- Subcommand handlers in `internal/app/subcommands.go` extracted into reusable `Render*` functions (`RenderStats`, `RenderErrors`, `RenderRecent`, `RenderNotBeneficial`, `RenderFormats`, `RenderSpaceSaved`) so the launcher can render them into a viewport instead of duplicating SQL.
- `types.Record` gains `RunID int64` (`json:"run_id,omitempty"`); records with `RunID == 0` are written verbatim (orphan rows from prescan or pre-runs era).
- The GPU→CPU fallback decision is now remembered for the whole run: after the first handled GPU failure, remaining files encode on CPU directly (no GPU retry, no repeated prompt in interactive mode). A "no" answer is remembered too.
- Elapsed time, per-job ETA and the global ETA exclude time spent paused.
- Progress is clamped to 0–100 %.
- `MaxParallelJobs` is clamped to `[1, 8]` whatever its source (setup form, `--jobs`, config file, benchmark).
- `--force-hevc` now overrides an `already_hevc` record left by an earlier run (previously only `--bypass` did). Files already converted or marked not beneficial are still skipped.
- `MoveFile` returns `ErrSourceNotRemoved` when the copy succeeded but the source could not be deleted; the converter logs a warning and treats the job as successful.
- `truncate` in the TUI counts display width instead of runes.

### Fixed
- Runs browser: View targets `m.height - 1` rows so the bottom row stays free for bubbletea's cursor / alt-screen reset. Writing the full height scrolled the viewport on the next render and left stale lines (duplicate scroll indicators visible simultaneously when crossing the meta-to-files boundary).
- Runs browser: pre-rendered ANSI markers (`runsStyleSelected.Render("❯ ")`) are no longer embedded inside another `style.Render` call. Nested ANSI made lipgloss miscount the visible line width and wrap inside the pane, overflowing the pane height.
- Runs browser: `Errors:` stat line now colours only the integer value, fixing the mis-indentation of the following `Original:` line caused by the ANSI reset interacting with subsequent plain text.
- Runs browser: `truncate` is visible-cell-width aware (uses `lipgloss.Width`) so multi-byte runes (→, …, ✓, ✗, ·) no longer push file rows past the pane's content width.
- Runs browser: Up/Down/PgUp/PgDn/Home/End move only the scroll viewport; the separate file-cursor that fought the manual scroll position (snapping the viewport back to the cursor after PgDn) is gone.
- **Stop while paused no longer hangs** — `StopAfterCurrent` / `StopNow` resume suspended FFmpeg processes; previously "finish current job" never completed after a pause.
- **Stopping ends the file scan** — `Pipeline.Submit` returns `ErrStopped` and the producer exits, instead of hashing and probing every remaining file (and writing DB rows) after a stop.
- A user-requested cancel is no longer recorded as an `rc_-1` error, counted in the error totals, or retried on CPU; its temp file is removed.
- A failed re-attempt no longer overwrites the record of an earlier successful conversion.
- **FFmpeg can no longer block on a full pipe** — scanners accept long lines, stdout/stderr are always drained, and captured stderr is bounded (head + tail).
- "KEPT" is only reported after the converted file has been moved into place (previously "KEPT" could be followed by "ERROR").
- Discovery no longer descends into the `REFORGED` output folder (converted files and `__tmp__` leftovers were rediscovered), de-duplicates overlapping input paths, and skips files whose content hash was already handled in the same run.
- Temp file names include the file number and final names are chosen under a lock without overwriting, so identical files in the same folder no longer corrupt each other's output.
- Week/month space-saved filters compare against the same RFC3339 format as `converted_at` (cut-off was off by up to a day).
- Partial hashing surfaces read errors instead of silently producing a different hash (hash values are unchanged); `MkdirAll` and temp-file removal failures are checked and logged; a missing `libx265` encoder no longer panics; unreadable entries during discovery are logged.
- TUI: the repaint loop is no longer lost during the setup phase (timers/ETA froze afterwards); non-TTY mode no longer reports setup as cancelled (redirected runs exited immediately); choosing a different output drive before drives finished loading no longer silently uses the source drive.
- Runs browser: folders are grouped on whole path components (`Videos2` is no longer treated as inside `Videos`); folder lines are truncated before styling (no cut ANSI sequences); the cursor stays on the folder header after collapse/expand; `already_hevc` rows show `=` instead of a success tick; the folder grouping is cached.

---


## [0.9.1] - 2026-04-14

### Added
- **Encoder detection cache** — auto-detected encoder is persisted in `benchmark_cache.json` so subsequent launches skip trial encodes entirely (same 30-day expiry as benchmark results, respects `--rebenchmark`)
- **Benchmark progress in TUI** — `runBenchmarks()` streams status messages ("Benchmarking GPU…", "Using cached results", "Running parallel sweep…") to the startup screen spinner

---

## [0.9.0] - 2026-04-14

### Added
- **SQLite conversion database** replacing per-drive JSON caching — centralized `conversions.db` next to executable, WAL mode, pure Go via `modernc.org/sqlite` (no CGO)
- `Store` interface with 11 methods + `SQLiteStore` implementation in `internal/database`
- Enriched `Record` metadata: source codec, container, resolution (width/height), duration, conversion timestamp, conversion duration, source file path
- Six CLI query subcommands: `stats`, `errors`, `recent`, `not-beneficial`, `formats`, `space-saved`
- `dashboard` subcommand — generates a self-contained interactive HTML dashboard (ECharts) with KPI cards, space savings chart, conversion timeline, format breakdown, sortable tables, and per-drive filtering; auto-opens in default browser
- `--db-path` flag to specify custom SQLite database location
- `cmd/download-sample` — cross-platform Big Buck Bunny sample video downloader with interactive menu (6 options: 3 x 10s clips, 3 x full movie at 360p/720p/1080p)
- `make download-sample` Makefile target
- `make test` auto-ensures sample files exist before running (via `--ensure` flag)
- 33 database tests (9 CRUD + 22 query + 2 edge cases), all passing with `-race`
- Comprehensive test suite: 13 packages, 100+ tests, `go test -race ./...` clean
- `internal/tui` package tests (Bubble Tea model, key handling, render helpers)
- `internal/pipeline/control` tests (pause/resume, stop variants, suspend-fn callbacks, concurrency)
- `internal/ffmpeg` integration tests (real ffprobe/ffmpeg via `lookupExe` helper)
- `internal/gpu/benchmark` tests (`IsCacheValid`, `SaveCache`, `LoadCache` edge cases)
- `compat_test.go` helpers: `getDriveRoot`, `sanitizeFolderName`, `formatBytes`, `fmtElapsed`, `buildConversionArgs`
- `Makefile` targets: `test-short`, `test-cover`, `cover-html`

### Changed
- Conversion cache backend: per-drive JSON files replaced by centralized SQLite database
- `Record` struct expanded from 5 fields to 13 fields (backward-compatible JSON tags)
- `main.go` dispatches subcommands via `os.Args[1]` before `flag.Parse` (no CLI framework)

### Fixed
- `internal/ffmpeg/ffmpeg_test.go`: `lookupExe` now prefers native Linux `ffmpeg` over Windows `ffmpeg.exe` on WSL (Windows binary cannot access Linux `/tmp/` paths)
- `internal/logging/logging_test.go`: Circuit breaker tests replaced `http://127.0.0.1:1` (hangs 5s per attempt on WSL) with closed `httptest.NewServer` for instant "connection refused"

### Removed
- Per-drive JSON `DatabaseManager` and `converted_files.json` caching
- `benchmark temp.bat`, `benchmark v.bat` (Windows batch scripts)
- Moved `CHANGELOG.md`, `QUICK_START.md`, `QUALITY_SETTINGS.md` from root to `docs/`

---

## [0.4.0] - 2026-02-28

### Added
- Interactive TUI powered by Bubble Tea v1 — live per-file progress bars, log panel, control bar
- `internal/tui` package with plain-mode fallback when stdout is not a TTY
- Pause / Resume / Stop-now / Stop-after-current keyboard controls (`p`, `s`, `q`) in TUI
- `internal/pipeline/control` — `Controller` with `CheckPause`, `SuspendFn`, `StopNow`, `StopAfterCurrent`
- `cmd/benchmark` sub-command for measuring optimal `--jobs` value across a sample folder

### Changed
- Producer-consumer pipeline wired through `Controller` for cooperative pause/stop
- Progress reporting moved from plain `log.Infof` to TUI `msgProgress` messages

---

## [0.3.0] - 2026-02-20

### Added
- GPU auto-detection at startup: NVIDIA NVENC, AMD AMF, Intel QSV
- Trial-encode verification — encoder is tested with a short clip before committing to it
- GPU benchmark: measures encoding speed, caches result, honours `--rebenchmark` flag
- Multi-GPU distribution for NVIDIA: work split proportional to benchmark throughput
- `internal/gpu/benchmark`, `internal/gpu/detect`, `internal/gpu/nvidia` packages
- `internal/fallback` — interactive or automatic CPU fallback when GPU encoding fails mid-run
- `internal/encoder` — per-encoder quality normalization (CRF, CQ, QP, global_quality)
- `--encoder` flag (`auto` | `hevc_nvenc` | `hevc_amf` | `hevc_qsv` | `libx265`)
- `--non-interactive` flag — skip GPU fallback prompt, auto-fall back to CPU
- `--rebenchmark` flag — force fresh GPU benchmark even if cached results exist
- `--jobs` flag — explicit parallel job count; `0` uses benchmark recommendation
- `--bypass` flag — re-convert files already recorded in the database
- `--force-hevc` flag — re-compress files already in H.265/HEVC format
- `--same-drive` flag — write output to source drive, skipping the drive prompt
- Three quality presets: `high_quality`, `balanced` (default), `space_saver`
- Per-resolution custom quality overrides in config (`custom_quality_sd` … `custom_quality_4k`)

### Changed
- Full package refactor into `internal/` sub-packages (`config`, `database`, `encoder`, `ffmpeg`, `gpu/*`, `fallback`, `logging`, `pipeline`, `tui`, `types`)
- Default encoder changed from `libx265` to `auto`
- Config field `video_encoder` replaces old single-encoder field

### Fixed
- Database lock promotion race condition (RLock → Lock upgrade)

---

## [0.2.0] - 2026-02-11

### Added
- Per-file conversion summary box (original size, new size, saved/increased, kept/discarded)
- Final statistics summary with files analyzed, converted, improved, discarded, skipped, errored
- `[N/Total] Analyzing:` progress line during file discovery phase

### Changed
- FFmpeg progress reporting interval changed from 5 % to 10 %
- File analysis log messages moved to DEBUG level to reduce console noise
- Timestamps removed from console output (still sent to Seq)

### Fixed
- Progress bar and log messages no longer overlap in console output

---

## [0.1.0] - 2026-02-01

### Added
- Batch video conversion to HEVC/H.265 via FFmpeg
- Per-drive BLAKE3 hash-based cache (`D:\converted_files.json`) to skip already-converted files
- Partial hash mode (16 MB start + middle + end + file size) for fast large-file identification
- Producer-consumer pipeline with configurable queue size (`max_queue_size`)
- Output structure: `<drive>\HSORTED\<source-folder>\<filename>.mp4`
- Atomic temp-file writes (`__tmp__<hash8>.mp4` → rename)
- MKV passthrough: preserves all audio/subtitle streams and metadata
- Optional Seq logging via custom `SeqHook` (logrus hook, HTTP POST, `X-Seq-ApiKey`)
- Auto-opens output folder in Explorer on completion (Windows)
- `configVideoConversion.json` auto-created with defaults on first run
- `--dry-run` flag — preview without writing any files
- `--config` flag — path to config file

[Unreleased]: https://github.com/ydakilux/reforge/compare/v0.11.0...HEAD
[0.11.0]: https://github.com/ydakilux/reforge/compare/v0.10.0...v0.11.0
[0.10.0]: https://github.com/ydakilux/reforge/compare/v0.9.1...v0.10.0
[0.9.1]: https://github.com/ydakilux/reforge/compare/v0.9.0...v0.9.1
[0.9.0]: https://github.com/ydakilux/reforge/compare/v0.4.0...v0.9.0
[0.4.0]: https://github.com/ydakilux/reforge/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/ydakilux/reforge/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/ydakilux/reforge/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/ydakilux/reforge/releases/tag/v0.1.0
