# Configuration

[← Back to the README](../README.md)

Reforge creates `reforge.json` next to the program at the first start. Edit it by hand, or in **Settings** in the [web interface](WEB_UI.md). Command-line options win over the file.

## Default file

```json
{
  "seq": {
    "enabled": false,
    "server_url": "http://localhost:5341/",
    "api_key": ""
  },
  "web": {
    "enabled": true,
    "listen_addr": "127.0.0.1:8300",
    "no_pin_local": false,
    "no_pin_tailscale": false
  },
  "activity": {
    "mode": "eco",
    "idle_minutes": 3
  },
  "notify": {
    "enabled": false
  },
  "use_partial_hash": true,
  "max_queue_size": 3,
  "ffmpeg_path": "",
  "ffprobe_path": "",
  "temp_directory": "",
  "video_encoder": "auto",
  "quality_preset": "auto_vmaf",
  "file_extensions": [".MOV", ".AVI", ".MKV", ".MP4", ".WMV", ".M4V", ".FLV", ".F4V", ".MPG", ".ASF", ".TS", ".M2TS", ".VID", ".WEBM"],
  "log_level": "INFO",
  "max_parallel_jobs": 1,
  "express_setup": true,
  "verify_quality": true,
  "target_vmaf": 95,
  "min_vmaf": 92
}
```

On Windows, `ffmpeg_path` is `ffmpeg\\bin\\ffmpeg.exe` by default.

## Fields

| Field | Default | Description |
|-------|---------|-------------|
| `video_encoder` | `"auto"` | Encoder to use: `auto` (best format for this PC: AV1 if the graphics card makes it, else H.265), `auto_hevc`, `auto_av1`, `hevc_nvenc`, `hevc_amf`, `hevc_qsv`, `libx265`, `av1_nvenc`, `av1_amf`, `av1_qsv`, `libsvtav1` |
| `quality_preset` | `"auto_vmaf"` | Encoding quality: `auto_vmaf`, `high_quality`, `balanced`, `space_saver` |
| `verify_quality` | `true` | Verify output VMAF/SSIM score before keeping converted files |
| `target_vmaf` / `min_vmaf` | `95.0` / `92.0` | Target VMAF for `auto_vmaf` and minimum acceptable VMAF floor |
| `express_setup` | `true` | Skip extra TUI wizard prompts and use saved `reforge.json` defaults |
| `default_output_drive` | `""` | `""` = ask in TUI, `"same"` = same drive as source, or drive root (e.g. `"D:\\"`) |
| `activity.mode` / `idle_minutes` | `"eco"` / `3` | PC-in-use throttling (`eco`, `pause`, `off`) and idle minutes to restore 100% |
| `web.enabled` / `web.listen_addr` | `true` / `"127.0.0.1:8300"` | Embedded Web UI server settings (`web.auth_token` is the PIN/Bearer token, created automatically when the address is open to the network) |
| `web.no_pin_tailscale` / `web.no_pin_local` | `false` | No PIN through Tailscale / from this PC and its local network. Read [the limits](WEB_UI.md#on-your-phone) first |
| `notify.enabled` | `false` | Send [phone notifications](WEB_UI.md#phone-notifications) |
| `notify.topic` | `""` | Secret channel for the notifications. The web interface creates one |
| `notify.server` | `""` | Your own ntfy server, such as `"https://ntfy.example.com"`. Empty = the public `https://ntfy.sh` |
| `max_queue_size` | `3` | Job queue buffer size |
| `max_parallel_jobs` | `1` | Concurrent conversions (0 or 1 = use the number measured for your graphics card) |
| `use_partial_hash` | `true` | Fast file identification using a partial BLAKE3 hash |
| `language` | `""` | Display language: `"en"`, `"fr"`, or `""` = the language of the system (French or English) |
| `log_level` | `"INFO"` | Log verbosity: `DEBUG`, `INFO`, `WARN`, `ERROR` |
| `ffmpeg_path` | `ffmpeg\\bin\\ffmpeg.exe` on Windows, else `""` | Path to FFmpeg, absolute or relative to the program. If nothing is there, Reforge looks in PATH |
| `ffprobe_path` | `""` | Path to `ffprobe.exe`; leave empty to resolve from PATH |
| `temp_directory` | `""` | Override temp file location; defaults to the output drive |
| `file_extensions` | (14 formats) | List of input extensions to scan (case-insensitive) |
| `seq.enabled` | `false` | Enable Seq structured log forwarding |
| `seq.server_url` | `"http://localhost:5341/"` | Seq server base URL |
| `seq.api_key` | `""` | Seq API key (leave empty if Seq is running without authentication) |
| `av1_film_grain` | `0` | Film grain synthesis for `libsvtav1`, see [Quality settings](QUALITY_SETTINGS.md) |
| `custom_quality_sd`, `_720p`, `_1080p`, `_4k` | `0` | Your own quality value per resolution, see [Quality settings](QUALITY_SETTINGS.md) |
| `max_encodes_per_gpu` | `2` | Encodes at once on each NVIDIA card |
| `disable_hw_decode` | `false` | Decode the source on the CPU |
| `bypass_by_default`, `force_hevc_by_default`, `force_av1_by_default` | `false` | Same as `--bypass`, `--force-hevc` and `--force-av1`, for every run |

## Seq logging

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

## Older files

The tool automatically migrates existing config files on load — no manual steps required:

| What changed | Migration behaviour |
|---|---|
| Seq fields moved from flat (`server_url`, `api_key`, `seq_enabled`) to nested `seq` object | Old flat values are promoted into `seq` and removed from the top level |
| New extension added to the canonical list (e.g. `.VID`) | Missing extension is appended to your existing list; custom entries are preserved |

The migrated file is rewritten atomically (write to `.tmp` then rename) so a crash mid-write cannot corrupt your config. If the write fails the tool continues with the migrated values in memory and prints a warning to stderr.
