package model

import "time"

type Result struct {
	Sequence          int               `json:"sequence,omitempty"`
	Status            int               `json:"status"`
	Latency           time.Duration     `json:"latencyNs"`
	Timestamp         time.Time         `json:"timestamp"`
	Error             string            `json:"error,omitempty"`
	ResponseHeaders   map[string]string `json:"responseHeaders,omitempty"`
	ResponseBody      string            `json:"responseBody,omitempty"`
	ResponseTruncated bool              `json:"responseTruncated,omitempty"`
	RequestMethod     string            `json:"requestMethod,omitempty"`
	RequestURL        string            `json:"requestUrl,omitempty"`
	RunID             string            `json:"runId,omitempty"`

	// ID uniquely identifies a result within a TUI session. It is assigned on
	// receipt, never serialized, and lets comparison state track an exact
	// result even when two requests produce identical responses.
	ID int64 `json:"-"`
}
