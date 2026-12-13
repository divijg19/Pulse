package engine

import (
	"context"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/divijg19/pulse/internal/model"
	"github.com/divijg19/pulse/internal/runconfig"
)

const maxResponseBodyBytes int64 = 10 * 1024

// newDefaultTransport clones the standard transport and widens its idle
// connection pool to match the maximum run concurrency. The stock pool keeps
// only two idle connections per host, so a 100-request run against one host
// would tear down and re-dial connections constantly.
func newDefaultTransport() *http.Transport {
	transport := http.DefaultTransport.(*http.Transport).Clone()
	transport.MaxIdleConns = runconfig.MaxConcurrency * 2
	transport.MaxIdleConnsPerHost = runconfig.MaxConcurrency
	transport.IdleConnTimeout = 90 * time.Second
	return transport
}

var defaultClient = &http.Client{
	Timeout:   30 * time.Second,
	Transport: newDefaultTransport(),
}

func ExecuteSingle(ctx context.Context, cli *http.Client, url string, method string, headers map[string]string, body string) model.Result {
	start := time.Now()

	var requestBody io.Reader
	if body != "" {
		requestBody = strings.NewReader(body)
	}

	req, err := http.NewRequestWithContext(ctx, method, url, requestBody)
	if err != nil {
		return model.Result{Status: 0, Latency: time.Since(start), Timestamp: start, Error: err.Error(), RequestMethod: method, RequestURL: url}
	}
	for key, value := range headers {
		if key == "" {
			continue
		}
		req.Header.Set(key, value)
	}

	resp, err := cli.Do(req)
	if err != nil {
		return model.Result{Status: 0, Latency: time.Since(start), Timestamp: start, Error: err.Error(), RequestMethod: method, RequestURL: url}
	}
	defer resp.Body.Close()
	// Drain response body for TCP connection reuse; errors are benign.
	defer func() { _, _ = io.Copy(io.Discard, resp.Body) }()

	bodyBytes, err := io.ReadAll(io.LimitReader(resp.Body, maxResponseBodyBytes+1))
	truncated := int64(len(bodyBytes)) > maxResponseBodyBytes
	if truncated {
		bodyBytes = bodyBytes[:maxResponseBodyBytes]
	}
	if err != nil {
		return model.Result{
			Status:            resp.StatusCode,
			Latency:           time.Since(start),
			Timestamp:         start,
			Error:             err.Error(),
			ResponseHeaders:   flattenHeaders(resp.Header),
			ResponseTruncated: truncated,
			RequestMethod:     method,
			RequestURL:        url,
		}
	}

	return model.Result{
		Status:            resp.StatusCode,
		Latency:           time.Since(start),
		Timestamp:         start,
		ResponseHeaders:   flattenHeaders(resp.Header),
		ResponseBody:      string(bodyBytes),
		ResponseTruncated: truncated,
		RequestMethod:     method,
		RequestURL:        url,
	}
}

func flattenHeaders(headers http.Header) map[string]string {
	flattened := make(map[string]string, len(headers))
	for key, values := range headers {
		flattened[key] = strings.Join(values, ", ")
	}
	return flattened
}
