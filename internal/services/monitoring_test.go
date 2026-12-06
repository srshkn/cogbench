package services

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"cogbench/internal/generated/db"
	"cogbench/internal/monitoring"
	"cogbench/internal/provider/ollama"
)

type failedWriter struct{}

func (failedWriter) Write([]byte) (int, error) { return 0, errors.New("disk full") }

func TestInferenceMonitoring(t *testing.T) {
	for _, tc := range []struct {
		name      string
		status    int
		body      string
		wantEvent string
	}{
		{"success", 200, `{"response":"secret answer","prompt_eval_count":0,"eval_count":3,"total_duration":50}`, "inference.completed"},
		{"http error", 500, `{"error":"secret error"}`, "inference.failed"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(tc.status); io.WriteString(w, tc.body) }))
			defer server.Close()
			svc := &service{client: ollama.NewClient(&server.URL)}
			data := db.GetJobExecutionDataRow{ExperimentID: 1, JobID: 2, AttemptCount: 1, ModelName: "model", ProviderName: "ollama", Question: "secret prompt", ModelConfig: `{"temperature":0,"system":"secret system"}`}
			var buf bytes.Buffer
			_, requestErr, logErr := svc.execute(context.Background(), data, monitoring.New(&buf))
			if logErr != nil || (requestErr != nil) != (tc.status != 200) {
				t.Fatalf("request error: %v, log error: %v", requestErr, logErr)
			}
			if strings.Contains(buf.String(), "secret") {
				t.Fatalf("sensitive content in log: %s", buf.String())
			}
			dec := json.NewDecoder(&buf)
			var start, end map[string]any
			if err := dec.Decode(&start); err != nil {
				t.Fatal(err)
			}
			if err := dec.Decode(&end); err != nil {
				t.Fatal(err)
			}
			if start["event"] != "inference.started" || end["event"] != tc.wantEvent || end["http_status"] != float64(tc.status) || start["job_id"] != float64(2) {
				t.Fatalf("unexpected events: %v %v", start, end)
			}
			if tc.status == 200 && (end["input_tokens"] != float64(0) || end["output_tokens"] != float64(3)) {
				t.Fatalf("missing token statistics: %v", end)
			}
		})
	}
}

func TestInferenceDoesNotSendWhenLogFails(t *testing.T) {
	called := false
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { called = true }))
	defer server.Close()
	svc := &service{client: ollama.NewClient(&server.URL)}
	_, _, err := svc.execute(context.Background(), db.GetJobExecutionDataRow{ProviderName: "ollama", ModelConfig: "{}"}, monitoring.New(failedWriter{}))
	if err == nil || called {
		t.Fatalf("log error %v, request sent %v", err, called)
	}
}

type failAfterFirst struct{ writes int }

func (w *failAfterFirst) Write(p []byte) (int, error) {
	w.writes++
	if w.writes > 1 {
		return 0, errors.New("disk full")
	}
	return len(p), nil
}

func TestInferenceFailsWhenCompletionLogFails(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { io.WriteString(w, `{"response":"ok"}`) }))
	defer server.Close()
	svc := &service{client: ollama.NewClient(&server.URL)}
	_, _, err := svc.execute(context.Background(), db.GetJobExecutionDataRow{ProviderName: "ollama", ModelConfig: "{}"}, monitoring.New(&failAfterFirst{}))
	if err == nil {
		t.Fatal("expected logging failure")
	}
}

func TestInferenceNetworkFailureLogged(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	url := server.URL
	server.Close()
	var buf bytes.Buffer
	svc := &service{client: ollama.NewClient(&url)}
	_, requestErr, logErr := svc.execute(context.Background(), db.GetJobExecutionDataRow{ProviderName: "ollama", ModelConfig: "{}"}, monitoring.New(&buf))
	if requestErr == nil || logErr != nil || !strings.Contains(buf.String(), `"error_category":"network"`) {
		t.Fatalf("request: %v, log: %v, events: %s", requestErr, logErr, buf.String())
	}
}
