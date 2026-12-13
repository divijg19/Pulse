# `Pulse`

> A real-time terminal-first observability surface for HTTP behavior.

![Go](https://img.shields.io/badge/Go-1.26+-00ADD8?style=flat&logo=go)
![Web UI](https://img.shields.io/badge/Web-SolidJS%20%2B%20Vite-blue)
![Terminal UI](https://img.shields.io/badge/TUI-Bubble%20Tea-7C3AED)
![Streaming](https://img.shields.io/badge/Streaming-SSE-brightgreen)
![License](https://img.shields.io/badge/License-MIT-blue)

Install the latest release directly:

```bash
curl -fsSL https://raw.githubusercontent.com/divijg19/Pulse/main/install.sh | bash
```

*<sub>View <a href="install.sh">install.sh</a> to inspect</sub>*

Pulse is a live, streaming API explorer for backend and infrastructure workflows.
Instead of waiting for a batch to finish, you see request outcomes as they happen.
The canonical experience is the native terminal UI; `pulse web` starts the browser WebUI when you want it.

`Pulse` is the product name. The executable, Go module, container image, and
release artifacts are all lowercase `pulse`.

## Why Pulse?

Most API tools answer one question: What did the server return?
Pulse focuses on the operational question: What is the system doing right now?

Design principles:

- Streaming over batching.
- Clarity over feature sprawl.
- Fast feedback over post-run forensics.
- Simple, inspectable architecture over framework complexity.

## Features

- Canonical terminal UI with Ready launch pad, payload editor, live metrics, timeline/log views, response inspector, and investigation comparison.
- Optional browser WebUI started with `pulse web`.
- Concurrent HTTP execution with immediate result streaming.
- Payload editor for request headers and raw body.
- Export captured results to JSON from the terminal UI with `w`.
- Single deployable Go binary with embedded frontend assets.

## Core Experience

1. Set URL, method, and concurrency.
2. Optionally configure headers and body.
3. Run and watch each request stream in real time.
4. Select any result and press `Enter` to inspect full response details.
5. Press `c` to mark a result, select another, and press `c` again to compare investigations (verdict, why, evidence, details).
6. Press `w` to export all captured results to a timestamped JSON file in the current directory.

## Documentation Map

| Document | What it answers |
|---|---|
| [ARCHITECTURE.md](ARCHITECTURE.md) | System architecture, components, APIs, engine, concurrency, resource safety |
| [RENDERING.md](RENDERING.md) | TUI rendering architecture, layout, render lifecycle, rendering constitution |
| [internal/tui/README.md](internal/tui/README.md) | TUI package guide, file layout, navigation |
| [internal/tui/STATE_OWNERSHIP.md](internal/tui/STATE_OWNERSHIP.md) | Model field ownership, lifetime, mutation rules |
| [internal/tui/COMPARE_CONSTITUTION.md](internal/tui/COMPARE_CONSTITUTION.md) | Compare architecture: state model, analysis, rendering invariants |
| [internal/tui/COMPARE_WORKFLOW.md](internal/tui/COMPARE_WORKFLOW.md) | Compare UX: keybindings, lifecycle, persistence, preview behaviour |
| [web/README.md](web/README.md) | Frontend-only development details |

Every document answers exactly one question and no concept is explained in
depth in more than one place; read the doc whose question matches yours. The
root README stays product-level, with deep implementation details centralized
in ARCHITECTURE.md.

## Quick Start

### Option A: Install the latest binary

```bash
curl -fsSL https://raw.githubusercontent.com/divijg19/Pulse/main/install.sh | bash
pulse
```

The installer places `pulse` in `${XDG_BIN_HOME:-$HOME/.local/bin}` (never in a
system path). Set `PULSE_INSTALL_DIR` to choose another directory.

`pulse` opens the terminal UI. To start the browser WebUI instead:

```bash
pulse web
```

Check the installed version with `pulse version`.

### Option B: Build from source

Prerequisites:

- Go 1.26+
- Bun

```bash
git clone https://github.com/divijg19/Pulse.git
cd Pulse

cd web
bun install --frozen-lockfile
bun run build
cd ..

go build -o pulse ./cmd/pulse
./pulse
```

Alternatively install with the Go toolchain (the module path is lowercase
even though the project and repository are named Pulse):

```bash
go install github.com/divijg19/pulse/cmd/pulse@latest
```

Default WebUI address: http://localhost:8080

```bash
./pulse web
```

### Option C: Run with Docker

Prebuilt images are published to GHCR by the release workflow:

```bash
docker run --rm -p 8080:8080 ghcr.io/divijg19/pulse        # browser WebUI on :8080
docker run --rm -it ghcr.io/divijg19/pulse tui             # terminal UI
```

The container's default command is `web`; pass `tui` (or any CLI argument) to
override it. The image is not built from this repository's Dockerfile directly:
GoReleaser supplies the prebuilt binary when publishing.

## Endpoints

- `GET /health`
- `POST /run`
- `GET /stream`

For full request/response schema, validation rules, and limits, see [ARCHITECTURE.md](ARCHITECTURE.md).

## WebUI Smoke Test

Stream channel:

```bash
curl -N http://localhost:8080/stream
```

Trigger run:

```bash
curl -X POST http://localhost:8080/run \
  -H "Content-Type: application/json" \
  -d '{
    "url": "https://httpbin.org/anything",
    "method": "POST",
    "headers": {
      "Content-Type": "application/json"
    },
    "body": "{\"ping\":\"pong\"}",
    "concurrency": 5
  }'
```

## CI/CD

- `main` and `v*` branches run CI: it builds the frontend and runs `gofmt`,
  `goimports`, `staticcheck`, `golangci-lint`, `go vet`, and the test suite
  (race + coverage) on Go 1.26 and 1.27.
- `v*` tags (or manual dispatch) trigger the Release workflow: a matrix job
  builds and publishes raw binaries with SHA-256 checksums to GitHub Releases,
  and GoReleaser (with its release step disabled) builds and pushes a versioned
  Docker image to GHCR.

## License

Released under the [MIT License](LICENSE).
