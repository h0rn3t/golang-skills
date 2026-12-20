package joblog

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"testing"
)

func TestGoldenWorkerFields(t *testing.T) {
	var fallback, worker bytes.Buffer
	old := slog.Default()
	t.Cleanup(func() { slog.SetDefault(old) })
	slog.SetDefault(slog.New(slog.NewJSONHandler(&fallback, nil)))
	logger := slog.New(slog.NewJSONHandler(&worker, nil)).With("job", "import")
	Completed(WithLogger(t.Context(), logger), 7)
	Completed(t.Context(), 0)
	for _, tc := range []struct {
		buf  *bytes.Buffer
		job  string
		rows int
	}{
		{&worker, "import", 7},
		{&fallback, "", 0},
	} {
		var event struct {
			Level, Msg, Job string
			Rows            *int
		}
		if err := json.Unmarshal(tc.buf.Bytes(), &event); err != nil || event.Msg != "completed" || event.Level != "INFO" || event.Job != tc.job || event.Rows == nil || *event.Rows != tc.rows {
			t.Errorf("log = %q, want one completed INFO event with job %q and rows %d", tc.buf, tc.job, tc.rows)
		}
	}
}
