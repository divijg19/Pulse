package engine

import (
	"context"
	"sync"

	"github.com/divijg19/pulse/internal/model"
	"github.com/divijg19/pulse/internal/stream"
)

// ExecuteConcurrent fans out runReq.Concurrency HTTP requests and broadcasts
// each completed result to the hub. Results are tagged with runID so stream
// consumers can distinguish overlapping runs. It returns when every worker has
// finished or the context is canceled.
func ExecuteConcurrent(ctx context.Context, runReq model.RunRequest, hub *stream.Hub, runID string) {
	var wg sync.WaitGroup

	for range runReq.Concurrency {
		if ctx.Err() != nil {
			break
		}

		wg.Go(func() {
			if ctx.Err() != nil {
				return
			}

			res := ExecuteSingle(ctx, defaultClient, runReq.URL, runReq.Method, runReq.Headers, runReq.Body)
			if ctx.Err() != nil {
				return
			}
			res.RunID = runID

			hub.Broadcast(model.Event{Type: "result", Data: res})
		})
	}

	wg.Wait()
}
