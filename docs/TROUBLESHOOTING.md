# Troubleshooting

[← Back to the README](../README.md)

Converting never changes or deletes your original videos, whatever the result. They only move to the Recycle Bin when you choose to [replace them](WEB_UI.md#originals).

## Windows blocks the program

Right-click `reforge.exe`, choose **Properties**, tick **Unblock**, then **OK**. Windows does this to files downloaded from the internet.

## An original is too big for the Recycle Bin

When you replace an original, it goes to the Recycle Bin. If it does not fit, Windows would delete it for good, so Reforge leaves both videos as they are.

1. Check what is in the Recycle Bin, then empty it.
2. If it is still too small: right-click the Recycle Bin on the desktop, choose **Properties**, select the drive, choose **Custom size** and enter a larger number of MB (10000 is about 10 GB). Then press **OK**.
3. Go back to **Originals** and replace the videos again.

## No VMAF score, only SSIM

Your FFmpeg was built without `libvmaf`. Reforge then only shows an SSIM score: it cannot search for the best setting per file, and it does **not** reject files for low quality. Check with `ffmpeg -filters`, which must list `libvmaf`, and install a build that has it if needed.

## Files are getting LARGER after conversion
**Problem:** Quality settings too high for already-compressed videos.

**Solution:**
```json
{
  "quality_preset": "space_saver"
}
```

## Retrying rejected files
Reforge deletes a conversion that saves nothing (`not_beneficial`) or looks worse than allowed (`low_quality`), and does not try that file again. A retry makes sense after an update that improves the measurement (such as 0.14.0), or with another encoder or preset:

- **Terminal**: `reforge.exe --retry-rejected D:\Videos\`, or answer `r` to the re-conversion question (Express Mode does not ask it).
- **Web page**: tick **Retry only the rejected videos** in **Convert**, under **More options**. The box is cleared once the run is started.
- **Scripts**: `reforge.exe --non-interactive --retry-rejected D:\Videos\`

Only rejected files in the given folders are converted: good conversions, new files and failed files are left alone. Sources in HEVC or AV1 need no `--force-hevc` or `--force-av1`, but AV1 is never converted to HEVC. Do not leave the option in a task that runs every day: a file that is rejected again would be converted again each time.

## All conversions are discarded
**Problem:** Videos may already be optimally compressed.

**Solution:** 
- This is normal. Original files are already efficient.
- Use `--retry-rejected` with another `--preset` or `--encoder` to try those files again (may not improve size)

## FFmpeg not found
**Problem:** FFmpeg executable not in expected location.

**Solution:**
```json
{
  "ffmpeg_path": "C:\\path\\to\\ffmpeg.exe"
}
```

## Files failing with `incomplete`
**What it means:** the converted file lacks footage that the source should have, because the source is truncated or damaged. FFmpeg can skip such parts without reporting an error, so Reforge compares the durations and looks for holes. The converted file is deleted and the original stays untouched. Up to 1 second or 1% may be missing (5 seconds or 5% for MPEG-TS recordings).

## GPU encoding fails
**Problem:** GPU encoder not available or errors during encoding.

**Solution:** Reforge switches to the CPU by itself. To force CPU encoding:
```bash
reforge.exe --encoder libx265 D:\Videos\
```
Or in config:
```json
{
  "video_encoder": "libx265"
}
```

## FFmpeg 9: NVENC "sdk version not supported" error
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

## One small video is encoded on the CPU
GPU encoders have a minimum and a maximum picture size (for example, NVENC refuses 100x100). Reforge encodes such a file on the CPU and keeps using the GPU for the others.

## A 10-bit or HDR video is encoded on the CPU
Some older GPUs encode only in 8 bits. Reforge uses them for 8-bit videos and gives 10-bit videos to the CPU, which keeps their colors. The start-up screen then says "works on this GPU without: 10-bit".

## Files marked `~ low_quality`
**What it means:** Post-encode VMAF verification checks the converted file against the original and discards outputs below `min_vmaf` (default `92.0`) so you never silently lose visual quality; the original file stays untouched.

Reforge automatically snaps seek windows to whole seconds, retries ±1/±2 frame alignment (`trim=start_frame`) when a window drops below VMAF `88.0` (fixing edit-list / VFR MP4 offsets), and verifies indexless `mpegts` / HLS files from frame 0 (`0..15s`) so frames stay aligned. With FFmpeg 5.0 or later, each frame is compared with the source frame nearest in time.

## MPEG-TS / HLS downloads saved with a `.mp4` extension
Reforge probes the real container format via FFprobe (`-show_format`) rather than trusting file extensions alone. Concatenated MPEG-TS / HLS files (even named `.mp4`) automatically re-encode ADTS AAC audio (`-c:a aac`), omit `-err_detect explode`, tolerate benign segment-boundary demuxer warnings, normalize raw codec tags (`[27][0][0][0]` → `H264`), and verify VMAF from frame 0.

## GPU benchmark is slow or stale
**Problem:** First run takes extra time for benchmarking, or cached benchmark results are outdated.

**Solution:** Results are cached after the first run, so subsequent launches are fast. Reforge saves the graphics cards, driver versions and FFmpeg build with them and tests again by itself when one changes, or after 30 days. A new driver for one card does not discard the speed measured on another vendor's card. To force a fresh benchmark:
```bash
reforge.exe --rebenchmark D:\Videos\
```

## Multi-GPU not distributing work
**Problem:** Only one GPU is being used.

**Solution:** Multi-GPU distribution only works with NVIDIA GPUs. AMD and Intel encoders don't support device selection through FFmpeg. Make sure you have multiple NVIDIA GPUs with up-to-date drivers.

## WSL: GPU encoding fails or falls back to CPU
**Problem:** On WSL2, the tool logs `Configured encoder "hevc_nvenc" is not available on this system` and falls back to `libx265`.

**Solution:** GPU encoding on WSL2 requires the [NVIDIA CUDA on WSL](https://docs.nvidia.com/cuda/wsl-user-guide/) driver installed on the **Windows host** (not inside WSL). Verify with:
```bash
nvidia-smi   # Should show your GPU inside WSL
```
If `nvidia-smi` doesn't work, install the latest NVIDIA Game Ready or Studio driver on Windows. The CUDA driver is forwarded into WSL2 automatically. AMD and Intel GPU encoding are not available on WSL.
