package export

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"

	"github.com/divijg19/pulse/internal/model"
)

// Export writes the captured results to a timestamped JSON file in dir (or the
// current working directory when dir is empty) and returns the written path.
// Results are serialized with their natural JSON tags so the file round-trips
// with the in-memory model.
//
// The file is created exclusively with 0600 permissions: exported results may
// contain sensitive response data, and two exports within the same second must
// not overwrite each other.
func Export(results []model.Result, dir string) (string, error) {
	if len(results) == 0 {
		return "", fmt.Errorf("no results to export")
	}

	now := time.Now()
	base := fmt.Sprintf("pulse-results-%s", now.Format("20060102-150405"))

	payload := struct {
		ExportedAt time.Time      `json:"exportedAt"`
		Count      int            `json:"count"`
		Results    []model.Result `json:"results"`
	}{
		ExportedAt: now,
		Count:      len(results),
		Results:    results,
	}

	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return "", err
	}

	if dir != "" {
		if err := os.MkdirAll(dir, 0755); err != nil {
			return "", err
		}
	}

	for attempt := 0; ; attempt++ {
		name := base + ".json"
		if attempt > 0 {
			name = fmt.Sprintf("%s-%d.json", base, attempt)
		}
		path := name
		if dir != "" {
			path = filepath.Join(dir, name)
		}

		file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0600)
		if errors.Is(err, fs.ErrExist) {
			continue
		}
		if err != nil {
			return "", err
		}

		_, writeErr := file.Write(data)
		closeErr := file.Close()
		if writeErr != nil {
			return "", writeErr
		}
		if closeErr != nil {
			return "", closeErr
		}
		return path, nil
	}
}
