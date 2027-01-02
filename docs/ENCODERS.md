# Encoders and graphics cards

[← Back to the README](../README.md)

You do not need to configure anything: Reforge tests your hardware and picks the format and the fastest encoder that works.

## How the choice is made

1. **Probes hardware** at startup for NVIDIA NVENC, AMD AMF, and Intel QSV support
2. **Trial-encodes a short 1080p clip** with the settings of a real conversion. If the GPU refuses some of them (10-bit, temporal AQ, look-ahead, B-frame references), it is used without those
3. **Benchmarks GPU speed** by converting 10 seconds of one of your 1080p videos, or a generated video when none fits, and caches results so future runs start instantly. A GPU that fails this test is not used for the run
4. **Falls back to CPU** (`libx265` for HEVC, `libsvtav1` for AV1) if no working GPU encoder is found

The results are saved. Reforge tests again by itself after 30 days, or when the card, its driver or FFmpeg changes.

## Which format by default

With `auto`, the default, Reforge converts to **AV1 if your graphics card makes AV1**, because the files are smaller, and to **H.265** otherwise. AV1 on the processor works too, but it is slow, so it is never chosen for you.

- A format that you saved stays: `auto` is the entry **Best format for this PC** in the **Settings** of the web page. Until version 0.19, the terminal offered to save the encoder it had found. If you accepted, or saved other settings in the web page during a conversion, your file holds a fixed encoder such as `hevc_nvenc`: choose **Best format for this PC** once.
- Videos that are already in H.265 are converted to AV1 too. If you converted a video to H.265 earlier, the original is used, if it is still in place. As always, the new file is kept only if it is smaller and good enough. Before you start, the web page shows how many of them Reforge knows from earlier runs, and the terminal asks; others are found during the run. With `--non-interactive`, only a message says so: use `--encoder auto_hevc` to stay with H.265.

To choose yourself, use `--encoder` or `video_encoder` in [`reforge.json`](CONFIGURATION.md).

## HEVC or AV1?

| | HEVC / H.265 (`auto_hevc`) | AV1 (`auto_av1`) |
|---|---|---|
| Size | Smaller than H.264 | Usually smaller than HEVC |
| Playback | Most TVs, phones and boxes of the last years | Recent devices; check yours first |
| GPU encoding | Most NVIDIA, AMD and Intel cards of the last years | NVIDIA RTX 40+, AMD RX 7000+, Intel Arc / Core Ultra |

## Supported encoders

| Encoder | Codec | Hardware | Quality Flag | Speed | Notes |
|---------|-------|----------|-------------|-------|-------|
| `auto` | AV1 or HEVC | (detect) | (varies) | Best format | **Default.** AV1 if a GPU makes it, else HEVC |
| `auto_hevc` | HEVC | (detect) | (varies) | Best HEVC | Picks fastest working HEVC GPU, else `libx265` |
| `auto_av1` | AV1 | (detect) | (varies) | Best AV1 | Picks fastest working AV1 GPU (RTX 40+/RDNA3+/Arc), else `libsvtav1` |
| `hevc_nvenc` | HEVC | NVIDIA GPU | `-cq` (10-bit) | Fastest | HQ VBR + Spatial/Temporal AQ + Lookahead 32 |
| `hevc_amf` | HEVC | AMD GPU | `-qp_i`/`-qp_p` (10-bit) | Fast | Requires AMD drivers with AMF support |
| `hevc_qsv` | HEVC | Intel GPU | `-global_quality` (10-bit) | Fast | Requires Intel GPU with Quick Sync |
| `libx265` | HEVC | CPU | `-crf` (10-bit) | Slow | `Main10` + `aq-mode=3` dark-scene protection |
| `av1_nvenc` | AV1 | NVIDIA RTX 40+ | `-cq` 0–63 (10-bit) | Fastest | Ada Lovelace / Blackwell NVENC AV1 (Auto-VMAF CQ 20–48) |
| `av1_amf` | AV1 | AMD RX 7000+ | `-qp_i`/`-qp_p` (10-bit) | Fast | RDNA3+ AMF AV1 |
| `av1_qsv` | AV1 | Intel Arc / Ultra | `-global_quality` (10-bit) | Fast | Intel Arc / Core Ultra QSV AV1 |
| `libsvtav1` | AV1 | CPU | `-crf` (10-bit) | Medium | Reference cinema AV1 (`tune=0`, QM, optional Film Grain) |

## Several NVIDIA cards

When multiple NVIDIA GPUs are detected, the tool distributes encoding across them based on benchmark speed. Each GPU gets work proportional to its throughput. AMD and Intel don't support device selection through FFmpeg, so multi-GPU only applies to NVIDIA setups.

The values that each preset uses are in [Quality settings](QUALITY_SETTINGS.md).

## Linux and WSL2

The tool runs natively on Linux and WSL2. A few things to be aware of:

- **GPU encoding on WSL2** requires NVIDIA GPU + the [CUDA on WSL](https://docs.nvidia.com/cuda/wsl-user-guide/) driver installed on the Windows host. AMD and Intel GPU encoding are not supported on WSL. When GPU encoding is unavailable, the tool automatically falls back to CPU (`libx265`).
- **Config portability**: if your `reforge.json` was created on Windows with a GPU encoder (e.g. `hevc_nvenc`), the tool will detect it is unavailable on WSL/Linux and fall back to `libx265` automatically.
- **Output paths**: on WSL, output is written relative to the detected mount point (e.g. `/mnt/d/REFORGED/...`). On native Linux, it uses the first meaningful path prefix (e.g. `/home/user/REFORGED/...`).
- **Re-scanning**: the `REFORGED` output folder is never scanned as input (so pointing the tool at a whole drive is safe), overlapping input paths are de-duplicated, and files with identical content are converted only once per run.
