# Architecture & Engineering Choices

This document describes the production architecture, data contracts, lifecycle behavior, and safety constraints for Pulse.

## System Overview

Pulse has three user-facing CLI entrypoints:

- `pulse`: canonical terminal UI.
- `pulse web`: embedded browser WebUI server.
- `pulse version`: prints the build version and commit.

Pulse has two execution planes:

- Control plane: `POST /run` starts a concurrent run.
- Data plane: `GET /stream` pushes each result to subscribed clients over SSE.

High-level flow:

```text
Terminal UI
    └─ in-process run ---> Engine fan-out (N goroutines)

Browser UI
    ├─ POST /run  ---> API validation ---> Engine fan-out (N goroutines)
    └─ GET /stream <--- Hub broadcast <--- Per-request Result production
```

## Components

### cmd/pulse

- Starts the canonical TUI by default.
- Starts the embedded WebUI server with `pulse web`.
- Embeds compiled WebUI static assets.

### internal/server

- Boots an `http.Server` with explicit timeouts.
- Serves embedded static assets.
- Registers `/health`, `/run`, `/stream`.

### internal/tui

- Runs the native terminal experience.
- Uses the same engine and validation path as the WebUI.
- Presents request controls, payload editing, live metrics, result timeline/logs, and response inspection.

### internal/api

- `run.go`:
    - Accepts only `POST`.
    - Caps request body at 1 MiB.
    - Rejects unknown JSON fields.
    - Validates URL and concurrency bounds.
    - Dispatches run to engine with request-scoped context.
- `stream.go`:
    - Creates per-client buffered channel.
    - Streams `event: result` lines.
    - Exits cleanly on write failure or client disconnect.

### internal/engine

- `engine.go`:
    - Spawns `concurrency` goroutines for a run.
    - Aborts early when context is canceled.
    - Broadcasts each completed result to hub immediately.
- `http.go`:
    - Builds request via `http.NewRequestWithContext`.
    - Applies optional request headers and body.
    - Executes with bounded client timeout.
    - Reads response body with strict 10 KiB cap.
    - Flattens response headers to `map[string]string`.

### internal/stream

- Thread-safe hub using mutex-protected client map.
- Non-blocking broadcast so slow clients do not stall producers.
- Idempotent remove path prevents close-on-closed channel panics.

### internal/runconfig

- Normalizes and validates shared run configuration.
- Enforces URL, method, and concurrency constraints for both UI surfaces.

### web

- SolidJS UI consuming SSE stream.
- Payload editor for outbound headers/body.
- Result drawer for response headers/body/error inspection.
- EventSource is cleaned up on unmount.

## API Contract

### POST /run

Request body:

```json
{
    "url": "https://httpbin.org/anything",
    "method": "POST",
    "headers": {
        "Content-Type": "application/json"
    },
    "body": "{\"x\":1}",
    "concurrency": 10
}
```

Validation:

- `url` must be present and parse as request URI.
- `concurrency` must be between 1 and 100.
- `runId` is optional and capped at 64 characters; the server generates one when absent.
- body payload is capped to 1 MiB at decode layer.

Behavior:

- The handler writes the accepted request payload (including the effective `runId`) for immediate client confirmation, then executes the run concurrently within the same request. Results stream to subscribers over SSE as each request completes. A client disconnect cancels the run through the request context.

### GET /stream

SSE event type: `result`

Event payload fields:

- `status` HTTP status code.
- `latencyNs` request latency in nanoseconds.
- `timestamp` request start timestamp.
- `error` error string when execution/read fails.
- `responseHeaders` flattened response header map.
- `responseBody` truncated response body capture (10 KiB max).
- `responseTruncated` true when `responseBody` hit the capture limit.
- `requestMethod` HTTP method of the request.
- `requestUrl` URL of the request.
- `runId` run correlation identifier (also returned by `POST /run`).

Streaming semantics:

- Event type is `result`.
- The stream opens with a `retry: 3000` hint so EventSource clients reconnect promptly.
- A `: keepalive` comment is emitted every 15 seconds on an idle stream so proxies do not drop the connection.
- SSE writer flushes after each event and bounds each write with a deadline.
- Stream loop exits on client disconnect, channel close, or write failure.

## Concurrency and Cancellation Model

Cancellation propagation path:

1. TUI cancellation, browser disconnect, or request context cancellation is observed.
2. The active run context closes.
3. Engine fan-out loop and workers observe `ctx.Done()`.
4. In-flight HTTP request is canceled by context-aware request.
5. Worker exits without extra broadcasts.

This avoids orphan worker goroutines and stale downstream writes.

## Resource-Safety Guarantees

### Memory

- `/run` JSON decode input bounded to 1 MiB.
- Per-response body read bounded to 10 KiB.
- SSE client channels are removed and closed on disconnect.

Result payload implications:

- Bounded response bodies cap memory growth at source.
- Flattened header maps avoid retaining large internal header structures.

### Goroutines

- Worker goroutines tied to request context lifecycle.
- SSE loop returns on write error, channel close, or context cancellation.

### Backpressure and Deadlock Avoidance

- Hub broadcast sends are non-blocking (`select` + `default`).
- Slow consumers drop events rather than stall producers.

## Operational Notes

- Health endpoint: `GET /health`.
- `pulse` starts the native terminal UI.
- `pulse web` serves embedded frontend assets; no separate runtime static server required.
- Release artifacts are versioned by tag and target tuple.

Release artifacts (raw binaries, published by the Release workflow's matrix job; `install.sh` downloads these directly):

- `pulse-${VERSION}-linux-amd64`
- `pulse-${VERSION}-windows-amd64.exe`
- `pulse-${VERSION}-mac-amd64`
- `pulse-${VERSION}-mac-arm64`
- Container image: `ghcr.io/divijg19/pulse:${VERSION}`

## Repository Structure

```text
Pulse/
├── LICENSE                # MIT license
├── cmd/pulse/             # canonical CLI/TUI entrypoint + embedded WebUI assets
├── internal/api/          # request validation + SSE HTTP handlers
├── internal/engine/       # concurrent HTTP execution
├── internal/export/       # result export to JSON
├── internal/model/        # DTO contracts
├── internal/runconfig/    # shared request validation
├── internal/server/       # reusable WebUI server startup
├── internal/stream/       # pub/sub hub for SSE fan-out
├── internal/tui/          # terminal UI
├── internal/version/      # build version metadata
├── scripts/audit/         # TUI surface capture tool
├── web/                   # SolidJS frontend source
└── .github/workflows/     # CI and release pipelines
```

## Renderer Architecture

See [RENDERING.md](RENDERING.md).

---

## See also

| Document | What it answers |
|---|---|
| [README.md](README.md) | Product overview, installation, quick start |
| [RENDERING.md](RENDERING.md) | TUI rendering architecture, layout, render lifecycle, constitution |
| [internal/tui/README.md](internal/tui/README.md) | TUI package guide, file layout, navigation |
| [internal/tui/STATE_OWNERSHIP.md](internal/tui/STATE_OWNERSHIP.md) | Model field ownership, lifetime, mutation rules |
| [internal/tui/COMPARE_CONSTITUTION.md](internal/tui/COMPARE_CONSTITUTION.md) | Compare architecture: state model, analysis, rendering invariants |
| [internal/tui/COMPARE_WORKFLOW.md](internal/tui/COMPARE_WORKFLOW.md) | Compare UX: keybindings, lifecycle, persistence, preview behaviour |
