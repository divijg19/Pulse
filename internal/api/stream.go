package api

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"time"

	"github.com/divijg19/pulse/internal/model"
	"github.com/divijg19/pulse/internal/runconfig"
	"github.com/divijg19/pulse/internal/stream"
)

// streamClientBuffer sizes each SSE subscriber's event channel. A single run
// emits at most runconfig.MaxConcurrency results, so this multiple leaves
// headroom for overlapping runs and several concurrent subscribers before the
// Hub's drop-on-full policy begins discarding events.
const streamClientBuffer = runconfig.MaxConcurrency * 8

// streamHeartbeatInterval is how often an idle stream emits a comment frame.
// It keeps proxies and load balancers from treating the connection as dead.
// It is a variable so tests can shorten it.
var streamHeartbeatInterval = 15 * time.Second

// streamWriteTimeout bounds each SSE write so a stuck client cannot pin a
// handler goroutine forever.
const streamWriteTimeout = 10 * time.Second

// streamRetryHint tells EventSource clients how long to wait before
// reconnecting after a dropped stream.
const streamRetryHint = "retry: 3000\n\n"

type StreamHandler struct {
	Hub *stream.Hub
}

func (h *StreamHandler) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		http.Error(w, "streaming unsupported", http.StatusInternalServerError)
		return
	}

	controller := http.NewResponseController(w)
	writeFrame := func(format string, args ...any) error {
		_ = controller.SetWriteDeadline(time.Now().Add(streamWriteTimeout))
		if _, err := fmt.Fprintf(w, format, args...); err != nil {
			return err
		}
		flusher.Flush()
		return nil
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	// "Connection: keep-alive" is deliberately omitted: it is forbidden in
	// HTTP/2 and redundant in HTTP/1.1.

	// Buffer well beyond a single run's event volume so overlapping runs and
	// multiple subscribers don't immediately overflow and lose results. The
	// Hub still drops on a full buffer to keep the engine from stalling, so
	// this only widens the window before a slow client starts missing events.
	clientChan := make(chan model.Event, streamClientBuffer)
	h.Hub.Add(clientChan)
	defer h.Hub.Remove(clientChan)

	if err := writeFrame(streamRetryHint); err != nil {
		return
	}

	heartbeat := time.NewTicker(streamHeartbeatInterval)
	defer heartbeat.Stop()

	for {
		select {
		case event, ok := <-clientChan:
			if !ok {
				return
			}
			jsonData, err := json.Marshal(event.Data)
			if err != nil {
				slog.Warn("dropping unencodable stream event", "type", event.Type, "error", err)
				continue
			}
			if err := writeFrame("event: %s\ndata: %s\n\n", event.Type, jsonData); err != nil {
				return
			}
		case <-heartbeat.C:
			if err := writeFrame(": keepalive\n\n"); err != nil {
				return
			}
		case <-r.Context().Done():
			// The client closed the connection (browser tab closed)
			return
		}
	}
}
