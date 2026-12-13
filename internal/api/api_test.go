package api

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/divijg19/pulse/internal/model"
	"github.com/divijg19/pulse/internal/stream"
)

type flushRecorder struct {
	*httptest.ResponseRecorder
}

func (f *flushRecorder) Flush() {}

func TestRedactURL(t *testing.T) {
	got := redactURL("https://user:pass@example.com/run?token=secret#result")
	if want := "https://example.com/run"; got != want {
		t.Fatalf("redactURL = %q, want %q", got, want)
	}
	if got := redactURL("://bad"); got != "<invalid-url>" {
		t.Fatalf("redactURL(invalid) = %q", got)
	}
}

func TestHandleRun_MethodNotAllowed(t *testing.T) {
	hub := stream.NewHub()
	handler := &RunHandler{Hub: hub}

	req := httptest.NewRequest(http.MethodGet, "/run", nil)
	rec := httptest.NewRecorder()
	handler.HandleRun(rec, req)

	if rec.Code != http.StatusMethodNotAllowed {
		t.Fatalf("status = %d (expected %d)", rec.Code, http.StatusMethodNotAllowed)
	}
}

func TestHandleRun_InvalidBody(t *testing.T) {
	hub := stream.NewHub()
	handler := &RunHandler{Hub: hub}

	t.Run("malformed json", func(t *testing.T) {
		req := httptest.NewRequest(http.MethodPost, "/run", strings.NewReader(`{bad`))
		rec := httptest.NewRecorder()
		handler.HandleRun(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d (expected %d)", rec.Code, http.StatusBadRequest)
		}
	})

	t.Run("unknown fields", func(t *testing.T) {
		body := `{"url":"https://example.com","method":"GET","concurrency":1,"unknown":"field"}`
		req := httptest.NewRequest(http.MethodPost, "/run", strings.NewReader(body))
		rec := httptest.NewRecorder()
		handler.HandleRun(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d (expected %d)", rec.Code, http.StatusBadRequest)
		}
	})

	t.Run("invalid url", func(t *testing.T) {
		body := `{"url":"","method":"GET","concurrency":1}`
		req := httptest.NewRequest(http.MethodPost, "/run", strings.NewReader(body))
		rec := httptest.NewRecorder()
		handler.HandleRun(rec, req)

		if rec.Code != http.StatusBadRequest {
			t.Fatalf("status = %d (expected %d)", rec.Code, http.StatusBadRequest)
		}
	})
}

func TestHandleRun_OversizedBody(t *testing.T) {
	hub := stream.NewHub()
	handler := &RunHandler{Hub: hub}

	padding := maxRunRequestBodyBytes + 1 - len(`{"k":""}`)
	body := strings.NewReader(`{"k":"` + strings.Repeat("v", padding) + `"}`)
	req := httptest.NewRequest(http.MethodPost, "/run", body)
	rec := httptest.NewRecorder()
	handler.HandleRun(rec, req)

	if rec.Code != http.StatusRequestEntityTooLarge {
		t.Fatalf("status = %d (expected %d): body = %q", rec.Code, http.StatusRequestEntityTooLarge, rec.Body.String())
	}
}

func TestHandleRun_Valid(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer upstream.Close()

	hub := stream.NewHub()
	handler := &RunHandler{Hub: hub}

	body := `{"url":"` + upstream.URL + `","method":"GET","headers":{},"body":"","concurrency":1}`
	req := httptest.NewRequest(http.MethodPost, "/run", strings.NewReader(body))
	rec := httptest.NewRecorder()
	handler.HandleRun(rec, req)

	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d (expected %d): body = %q", rec.Code, http.StatusOK, rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), upstream.URL) {
		t.Fatalf("response does not include URL: %q", rec.Body.String())
	}
	if !strings.Contains(rec.Body.String(), `"runId":`) {
		t.Fatalf("response does not include runId: %q", rec.Body.String())
	}
}

func TestStreamHandler_Headers(t *testing.T) {
	hub := stream.NewHub()
	handler := &StreamHandler{Hub: hub}

	rec := &flushRecorder{httptest.NewRecorder()}
	req := httptest.NewRequest(http.MethodGet, "/stream", nil)
	ctx, cancel := context.WithCancel(req.Context())
	req = req.WithContext(ctx)

	go func() {
		time.Sleep(5 * time.Millisecond)
		cancel()
	}()
	handler.ServeHTTP(rec, req)

	if ct := rec.Header().Get("Content-Type"); ct != "text/event-stream" {
		t.Fatalf("Content-Type = %q", ct)
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-cache" {
		t.Fatalf("Cache-Control = %q", cc)
	}
	if conn := rec.Header().Get("Connection"); conn != "" {
		t.Fatalf("Connection header must not be set, got %q", conn)
	}
	if body := rec.Body.String(); !strings.HasPrefix(body, "retry: 3000") {
		t.Fatalf("stream does not open with a retry hint: %q", body)
	}
}

func TestStreamHandler_Heartbeat(t *testing.T) {
	old := streamHeartbeatInterval
	streamHeartbeatInterval = 5 * time.Millisecond
	t.Cleanup(func() { streamHeartbeatInterval = old })

	hub := stream.NewHub()
	handler := &StreamHandler{Hub: hub}

	rec := &flushRecorder{httptest.NewRecorder()}
	req := httptest.NewRequest(http.MethodGet, "/stream", nil)
	ctx, cancel := context.WithTimeout(req.Context(), 40*time.Millisecond)
	defer cancel()
	req = req.WithContext(ctx)

	handler.ServeHTTP(rec, req)

	if body := rec.Body.String(); !strings.Contains(body, ": keepalive") {
		t.Fatalf("stream did not emit a heartbeat: %q", body)
	}
}

func TestStreamHandler_Integration(t *testing.T) {
	hub := stream.NewHub()
	handler := &StreamHandler{Hub: hub}

	rec := &flushRecorder{httptest.NewRecorder()}
	req := httptest.NewRequest(http.MethodGet, "/stream", nil)
	ctx, cancel := context.WithCancel(req.Context())
	req = req.WithContext(ctx)

	done := make(chan struct{})
	go func() {
		handler.ServeHTTP(rec, req)
		close(done)
	}()

	time.Sleep(5 * time.Millisecond)

	hub.Broadcast(model.Event{Type: "result", Data: model.Result{Status: 200, Latency: 100 * time.Millisecond}})

	time.Sleep(10 * time.Millisecond)
	cancel()

	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("handler did not exit after cancellation")
	}

	body := strings.TrimRight(rec.Body.String(), "\n")
	lines := strings.Split(body, "\n")

	eventIdx := -1
	for i, line := range lines {
		if strings.HasPrefix(line, "event: result") {
			eventIdx = i
			break
		}
	}
	if eventIdx == -1 || eventIdx+1 >= len(lines) {
		t.Fatalf("expected an event: result frame, got: %q", body)
	}
	if !strings.Contains(lines[eventIdx+1], `"status":200`) {
		t.Fatalf("data line = %q", lines[eventIdx+1])
	}
	if !strings.Contains(lines[eventIdx+1], `"latencyNs"`) {
		t.Fatalf("data line missing latencyNs: %q", lines[eventIdx+1])
	}
}
