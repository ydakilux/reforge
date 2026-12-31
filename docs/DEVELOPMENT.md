# Development

[← Back to the README](../README.md)

Coding rules are in [AGENTS.md](../AGENTS.md).

## Build from source

You need [Go](https://go.dev/dl/).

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

## Makefile targets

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

## Sample videos for tests

The test suite uses Big Buck Bunny sample clips. Run `make download-sample` for an interactive menu offering:
- **10-second clips** at 360p, 720p, or 1080p (~5 MB each, recommended for tests)
- **Full movie** at 480p, 720p, or 1080p

`make test` automatically checks for sample files and prompts to download if missing (interactive terminals only).

## Architecture

- **GPU Auto-Detection** - Trial-encode verification ensures encoder actually works before use
- **Encoder-Specific Quality** - Each encoder gets its own quality normalization (CRF, CQ, QP, global_quality)
- **Fallback Manager** - GPU error recovery with automatic CPU fallback, and return to the GPU once a test encode works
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

## Benchmark tool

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

## More

- [AV1 design notes](DESIGN_AV1_SUPPORT.md) (in French)
- [Changelog](CHANGELOG.md)
