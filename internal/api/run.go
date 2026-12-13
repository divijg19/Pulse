package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/url"
	"sync/atomic"
	"time"

	"github.com/divijg19/pulse/internal/engine"
	"github.com/divijg19/pulse/internal/model"
	"github.com/divijg19/pulse/internal/runconfig"
	"github.com/divijg19/pulse/internal/stream"
)

type RunHandler struct {
	Hub *stream.Hub
}

const maxRunRequestBodyBytes = 1 << 20

func (h *RunHandler) HandleRun(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost {
		w.Header().Set("Allow", http.MethodPost)
		http.Error(w, "method not allowed", http.StatusMethodNotAllowed)
		return
	}

	defer r.Body.Close()
	r.Body = http.MaxBytesReader(w, r.Body, maxRunRequestBodyBytes)

	req := model.RunRequest{}
	decoder := json.NewDecoder(r.Body)
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&req); err != nil {
		var maxBytesErr *http.MaxBytesError
		if errors.As(err, &maxBytesErr) {
			http.Error(w, "request body too large", http.StatusRequestEntityTooLarge)
			return
		}
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}
	if err := decoder.Decode(&struct{}{}); !errors.Is(err, io.EOF) {
		http.Error(w, "invalid request body", http.StatusBadRequest)
		return
	}

	validatedReq, err := runconfig.Validate(req)
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	if validatedReq.RunID == "" {
		validatedReq.RunID = newRunID()
	}

	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(validatedReq); err != nil {
		slog.Error("encoding run response", "error", err)
		return
	}

	slog.Info("run started",
		"runId", validatedReq.RunID,
		"url", redactURL(validatedReq.URL),
		"method", validatedReq.Method,
		"concurrency", validatedReq.Concurrency,
	)
	// Execution stays tied to the request context: a client disconnect
	// cancels the in-flight upstream requests.
	engine.ExecuteConcurrent(r.Context(), validatedReq, h.Hub, validatedReq.RunID)
	slog.Info("run finished",
		"runId", validatedReq.RunID,
		"url", redactURL(validatedReq.URL),
		"method", validatedReq.Method,
		"concurrency", validatedReq.Concurrency,
	)
}

var runCounter atomic.Uint64

// newRunID returns a process-unique identifier for a run.
func newRunID() string {
	return fmt.Sprintf("%d-%d", time.Now().UnixNano(), runCounter.Add(1))
}

// redactURL removes credentials, query parameters, and fragments before a URL
// is written to logs. The path remains useful for debugging.
func redactURL(raw string) string {
	u, err := url.Parse(raw)
	if err != nil {
		return "<invalid-url>"
	}
	u.User = nil
	u.RawQuery = ""
	u.Fragment = ""
	return u.String()
}
