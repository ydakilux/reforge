# Quality settings

[← Back to the README](../README.md)

## Overview

Reforge supports flexible quality settings to balance between file size and video quality. Each encoder uses its own quality parameter, and the tool normalizes your preset choice across all of them automatically.

When `"video_encoder"` is set to `"auto"` (the default), the tool picks the best available encoder and applies the correct quality parameters for that encoder.

## Configuration Location

Edit `reforge.json` (next to the executable), or use **Settings** in the [web interface](WEB_UI.md). Every field is listed in [Configuration](CONFIGURATION.md).

## Quality Presets

### 0. **auto_vmaf** (Default)
Encodes short sample clips of each video and measures them with Netflix `libvmaf` (up to 4 rounds) to find the highest CRF/CQ value (smallest file) that still achieves `target_vmaf` (default `95.0` — hard to tell from the original). It needs an FFmpeg with `libvmaf`. Also aborts early as `not_beneficial` when a video is already optimally compressed.

```json
"quality_preset": "auto_vmaf",
"target_vmaf": 95.0
```

**Use when:** You want the smallest files that still look like the original, also with a mixed library (clean digital, noisy cinema, animation).

---

### 1. **high_quality**
Prioritizes quality over file size. May result in larger files on heavily compressed sources.

```json
"quality_preset": "high_quality"
```

**Use when:** You want maximum quality preservation without pre-encode calibration.

---

### 2. **balanced**
Balance between quality and file size reduction.

```json
"quality_preset": "balanced"
```

**Use when:** You want good quality with noticeable space savings (typical 20-50% reduction).

---

### 3. **space_saver**
Prioritizes file size reduction over quality.

```json
"quality_preset": "space_saver"
```

**Use when:** Storage space is critical and slight quality loss is acceptable (typical 40-65% reduction).

---

## Objective Quality Verification (VMAF / SSIM)

By default (`"verify_quality": true`), Reforge verifies every smaller output file before moving it into `REFORGED\`:

- Uses **smart sampling** (`6 × 15s` whole-second windows skipping intro logos and end credits on long videos; full measurement on clips ≤ 90s) with `libvmaf` (`n_subsample=3`, automatic `vmaf_4k_v0.6.1` on >1920px width, and `ssim` fallback if `libvmaf` is absent). An SSIM score is only shown: it never rejects a file.
- **Automatic frame-shift & container alignment**:
  - For indexless containers (`mpegts` / `mpeg`, detected via FFprobe even when named `.mp4`), verifies an unseeked `0..15s` window from frame 0 so both streams stay frame-exact.
  - On indexed containers (`mp4`, `mkv`, `mov`), if a sought window scores `< 88.0` on VMAF, automatically retries ±1 and ±2 frame shifts (`trim=start_frame`) to recover from B-frame / edit-list `start_time` or VFR boundary mismatches without ever masking genuine quality degradation.
- Discards any conversion whose mean VMAF falls below `"min_vmaf"` (default `92.0`) with `note="low_quality"`, keeping your original untouched.
- Persists `target_codec`, `effective_crf`, `vmaf_score`, `vmaf_min`, and `quality_metric` in SQLite (`conversions` and `run_files`), surfacing them in `reforge stats`, `reforge recent`, the interactive Runs Browser, the Web UI, and the HTML Dashboard.

---

## Encoder Quality Parameters

All built-in encoders encode in **10-bit** (`yuv420p10le` / `p010le`) when supported by hardware, eliminating 8-bit dark/sky banding while improving compression efficiency by ~5–10%.

### Encoder Comparison Table

| Encoder | Codec | Quality Flag | Preset: high_quality | Preset: balanced | Preset: space_saver |
|---------|-------|-------------|---------------------|-----------------|-------------------|
| **libsvtav1** (CPU) | AV1 | `-crf` + 2D `-preset` | CRF 21-26 (p4-p5) | CRF 25-30 (p6-p7) | CRF 29-35 (p8) |
| **av1_nvenc** (NVIDIA) | AV1 | `-cq` (0–63) | CQ 25-32 (`p7`) | CQ 30-37 (`p5`) | CQ 35-43 (`p4`) |
| **av1_amf** (AMD) | AV1 | `-qp_i`/`-qp_p` (0–63, sent ×4) | QP 6-12 | QP 11-25 | QP 17-32 |
| **av1_qsv** (Intel) | AV1 | `-global_quality` | ICQ 19-25 | ICQ 23-30 | ICQ 27-36 |
| **libx265** (CPU) | HEVC | `-crf` | CRF 19-23 | CRF 23-30 | CRF 26-33 |
| **hevc_nvenc** (NVIDIA) | HEVC | `-cq` | CQ 20-26 (`p7`) | CQ 24-30 (`p5`) | CQ 28-35 (`p4`) |
| **hevc_amf** (AMD) | HEVC | `-qp_i`/`-qp_p` | QP 16-22 | QP 20-27 | QP 24-31 |
| **hevc_qsv** (Intel) | HEVC | `-global_quality` | ICQ 17-23 | ICQ 21-28 | ICQ 25-33 |

### libsvtav1 (CPU AV1) 2D Preset & Film Grain Synthesis

`libsvtav1` uses a 2D resolution-aware `(CRF, speed-preset)` matrix with `-pix_fmt yuv420p10le -svtav1-params tune=0:enable-qm=1:qm-min=0`:

| Resolution | high_quality | balanced | space_saver |
|-----------|-------------|----------|-------------|
| SD (≤1024px) | CRF 21 / preset 4 | CRF 25 / preset 6 | CRF 29 / preset 8 |
| 720p (≤1280px) | CRF 23 / preset 4 | CRF 27 / preset 6 | CRF 31 / preset 8 |
| 1080p (≤1920px) | CRF 24 / preset 5 | CRF 28 / preset 6 | CRF 32 / preset 8 |
| 4K (>1920px) | CRF 26 / preset 5 | CRF 30 / preset 7 | CRF 35 / preset 8 |

**Film Grain Synthesis (`av1_film_grain` / `--film-grain`):**
- `0` (Default): Off — ideal for clean digital video, screen captures, and 3D animation.
- `6`: Light cinema grain — denoises grainy live-action film slightly during encoding and reconstructs natural grain at playback via AV1 hardware grain tables (saves 20–35% bitrate on 35mm/noisy films).
- `10`: Strong grain — suited for vintage / high-ISO film stock.
- When `av1_film_grain > 0`, Reforge automatically caps SVT-AV1 `-preset` to `≤ 6` as recommended by SVT-AV1 v4+.

Lower values = higher quality, larger files. Higher values = more compression, smaller files.

### libx265 (CPU) Quality Values

Uses `-crf` (Constant Rate Factor) with x265 encoding presets.

| Resolution | high_quality | balanced | space_saver |
|-----------|-------------|----------|-------------|
| SD (≤1024px) | CRF 19 | CRF 23 | CRF 26 |
| 720p (≤1280px) | CRF 20 | CRF 25 | CRF 28 |
| 1080p (≤1920px) | CRF 21 | CRF 27 | CRF 30 |
| 4K (>1920px) | CRF 23 | CRF 30 | CRF 33 |

**Encoding presets:** `slow` (high_quality), `medium` (balanced), `faster` (space_saver)

CRF is the standard quality metric for x265. Most people are familiar with these values. This encoder is the slowest but most compatible option.

---

### av1_nvenc (NVIDIA RTX 40+ / 50+ GPU) Quality Values

Uses `-cq` (Constant Quality) on AV1's **0–63** scale (~1.24× wider than HEVC NVENC's 0–51 scale), with 10-bit `p010le`, VBR, spatial/temporal AQ, and 32-frame lookahead.

| Resolution | high_quality | balanced | space_saver |
|-----------|-------------|----------|-------------|
| SD (≤1024px) | CQ 25 | CQ 30 | CQ 35 |
| 720p (≤1280px) | CQ 27 | CQ 32 | CQ 37 |
| 1080p (≤1920px) | CQ 30 | CQ 35 | CQ 40 |
| 4K (>1920px) | CQ 32 | CQ 37 | CQ 43 |

**Encoding presets:** `p7` (high_quality), `p5` (balanced), `p4` (space_saver)  
**Auto-VMAF search bounds:** CQ `[20 .. 48]`

---

### hevc_nvenc (NVIDIA GPU) Quality Values

Uses `-cq` (Constant Quality) with NVIDIA preset levels.

| Resolution | high_quality | balanced | space_saver |
|-----------|-------------|----------|-------------|
| SD (≤1024px) | CQ 20 | CQ 24 | CQ 28 |
| 720p (≤1280px) | CQ 22 | CQ 26 | CQ 30 |
| 1080p (≤1920px) | CQ 24 | CQ 28 | CQ 32 |
| 4K (>1920px) | CQ 26 | CQ 30 | CQ 35 |

**Encoding presets:** `p7` (high_quality), `p5` (balanced), `p4` (space_saver)

NVENC CQ values are roughly comparable to libx265 CRF, but not identical. NVENC is significantly faster than CPU encoding, with a small quality trade-off at the same numerical value.

---

### hevc_amf (AMD GPU) Quality Values

Uses `-rc cqp` rate control with `-qp_i` and `-qp_p` quantization parameters. Both I-frame and P-frame QP are set to the same value.

| Resolution | high_quality | balanced | space_saver |
|-----------|-------------|----------|-------------|
| SD (≤1024px) | QP 16 | QP 20 | QP 24 |
| 720p (≤1280px) | QP 18 | QP 22 | QP 26 |
| 1080p (≤1920px) | QP 20 | QP 24 | QP 28 |
| 4K (>1920px) | QP 22 | QP 27 | QP 31 |

**Quality presets:** `quality` (high_quality), `balanced` (balanced), `speed` (space_saver)

AMF QP values are on a different scale than CRF or CQ. Lower QP values produce higher quality. The numeric values are intentionally lower than libx265 CRF to produce comparable visual quality.

---

### hevc_qsv (Intel GPU) Quality Values

Uses `-global_quality` in ICQ (Intelligent Constant Quality) mode.

| Resolution | high_quality | balanced | space_saver |
|-----------|-------------|----------|-------------|
| SD (≤1024px) | ICQ 17 | ICQ 21 | ICQ 25 |
| 720p (≤1280px) | ICQ 19 | ICQ 23 | ICQ 27 |
| 1080p (≤1920px) | ICQ 21 | ICQ 25 | ICQ 30 |
| 4K (>1920px) | ICQ 23 | ICQ 28 | ICQ 33 |

**Encoding presets:** `veryslow` (high_quality), `medium` (balanced), `faster` (space_saver)

QSV's ICQ mode is Intel's equivalent of constant quality encoding. The values are roughly in the same ballpark as CRF, but the internal algorithm differs.

---

## Custom Quality Values

For fine-tuned control, set custom quality values per resolution. Custom values override presets.

```json
{
  "quality_preset": "balanced",
  "custom_quality_sd": 24,
  "custom_quality_720p": 26,
  "custom_quality_1080p": 28,
  "custom_quality_4k": 31
}
```

**Set to 0 to use preset value for that resolution.**

Custom values are passed to whichever encoder is active. Keep in mind that the same number means different things on different encoders. A value of 24 on libx265 (CRF) isn't identical to 24 on NVENC (CQ) or AMF (QP).

---

## Understanding Quality Values

For **all encoders**, the general rule is:
- **Lower values (16-23)** = Higher quality, larger files
- **Medium values (24-28)** = Good quality, moderate file size
- **Higher values (29-35)** = Lower quality, smaller files

### Typical Results by Quality Range

| Range | Quality | Typical Size Change | Notes |
|-------|---------|---------------------|-------|
| 16-21 | Excellent | -10% to +20% | May increase size if source is already compressed |
| 22-25 | Very Good | -20% to -40% | Good balance for most content |
| 26-29 | Good | -40% to -60% | Noticeable compression, still acceptable |
| 30-33 | Fair | -60% to -70% | Visible artifacts on detailed scenes |
| 34+ | Poor | -70%+ | Not recommended |

These ranges are approximate and vary by encoder. GPU encoders may need slightly lower values than CPU to achieve equivalent visual quality.

---

## Example Configurations

### Recommended Default (Auto-Detect Encoder)
Let the tool pick the best encoder for your hardware:

```json
{
  "video_encoder": "auto",
  "quality_preset": "auto_vmaf"
}
```

### For Already-Compressed Videos
If files are getting larger, use **space_saver** or increase quality values:

```json
{
  "video_encoder": "auto",
  "quality_preset": "space_saver"
}
```

Or custom values:
```json
{
  "video_encoder": "auto",
  "quality_preset": "balanced",
  "custom_quality_1080p": 30
}
```

### Force CPU Encoding (Maximum Compatibility)
```json
{
  "video_encoder": "libx265",
  "quality_preset": "balanced"
}
```

### Force NVIDIA GPU Encoding
```json
{
  "video_encoder": "hevc_nvenc",
  "quality_preset": "balanced"
}
```

### For Archival Quality
Use **high_quality** to preserve maximum detail:

```json
{
  "video_encoder": "auto",
  "quality_preset": "high_quality"
}
```

---

## Testing Your Settings

1. **Backup your config** before making changes
2. **Run with --dry-run** to see what would happen:
   ```bash
   reforge.exe --dry-run V:\Videos\
   ```
3. **Test on a few files first** before batch processing
4. **Check the results** - files should show reduction, not increase

---

## Troubleshooting

### Files are getting LARGER after conversion

**Problem:** Your quality settings are too high for already-compressed videos.

**Solution:** 
1. Change preset to `"space_saver"`
2. Or increase custom quality values (28-32 for 1080p)

### Files are too small but quality is poor

**Problem:** Quality settings too aggressive.

**Solution:**
1. Change preset to `"balanced"` or `"high_quality"`
2. Or decrease custom quality values (23-26 for 1080p)

### Conversions always get discarded

**Problem:** All conversions result in larger files.

**Solution:**
- Source videos may already be HEVC at high compression
- Use `--force-hevc` to re-encode anyway
- Or skip these files (they're already optimal)

### GPU quality looks different than CPU

**Problem:** Same preset gives slightly different visual results on GPU vs CPU.

**Solution:**
This is expected. GPU encoders trade a small amount of quality for speed. If you need maximum quality at a given file size, use `--encoder libx265`. For most content, the difference is negligible at `balanced` or `high_quality` presets.

---

## Quick Reference

**Default config:**
```json
{
  "video_encoder": "auto",
  "quality_preset": "auto_vmaf",
  "custom_quality_sd": 0,
  "custom_quality_720p": 0,
  "custom_quality_1080p": 0,
  "custom_quality_4k": 0
}
```

**To get space savings on compressed files:**
```json
{
  "video_encoder": "auto",
  "quality_preset": "space_saver"
}
```

**For fine control:**
```json
{
  "video_encoder": "auto",
  "quality_preset": "balanced",
  "custom_quality_1080p": 30
}
```
