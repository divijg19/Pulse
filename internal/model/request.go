package model

type RunRequest struct {
	URL         string            `json:"url"`
	Method      string            `json:"method"`
	Headers     map[string]string `json:"headers"`
	Body        string            `json:"body"`
	Concurrency int               `json:"concurrency"`
	// RunID correlates streamed results with the run that produced them. The
	// server generates one when the client omits it; clients that want to
	// filter overlapping runs can supply their own.
	RunID string `json:"runId,omitempty"`
}
