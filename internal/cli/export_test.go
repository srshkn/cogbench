package cli

import (
	"bytes"
	"context"
	"database/sql"
	"encoding/csv"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	db "cogbench/internal/generated/db"
	_ "modernc.org/sqlite"
)

func TestExportExperiments(t *testing.T) {
	pool, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	schema, err := os.ReadFile("../storage/db/migrations/000001_init.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(string(schema)); err != nil {
		t.Fatal(err)
	}
	repo := db.New(pool)
	path := filepath.Join(t.TempDir(), "experiments.csv")
	count, _, err := exportExperiments(context.Background(), repo, path)
	if err != nil || count != 0 {
		t.Fatalf("empty export: count=%d err=%v", count, err)
	}
	records := readExport(t, path)
	if len(records) != 1 {
		t.Fatalf("empty export has %d rows", len(records))
	}
	if err := os.Remove(path); err != nil {
		t.Fatal(err)
	}

	fixture := `
INSERT INTO experiments (id, name, schema_version, engine_version, repeat_count, config_snapshot) VALUES
    (1, 'test', '0.0', '1', 1, '{}'), (2, 'empty', '0.0', '1', 1, '{}');
INSERT INTO providers (id, name) VALUES (1, 'ollama');
INSERT INTO models (id, name, provider_id) VALUES (1, 'model', 1);
INSERT INTO experiment_models (id, experiment_id, model_id, config) VALUES (1, 1, 1, '{}');
INSERT INTO tasks (id, experiment_id, variant_index, question, variables) VALUES (1, 1, 0, 'question, "quoted"
next line', '{}');
INSERT INTO jobs (id, experiment_id, task_id, experiment_model_id, mode, repeat_index, status, error_message) VALUES
    (1, 1, 1, 1, 'direct', 0, 'completed', NULL), (2, 1, 1, 1, 'direct', 1, 'failed', 'failure');
INSERT INTO job_results (job_id, raw_response, latency_ms) VALUES (1, 'answer', 42);`
	if _, err := pool.Exec(fixture); err != nil {
		t.Fatal(err)
	}
	count, _, err = exportExperiments(context.Background(), repo, path)
	if err != nil || count != 2 {
		t.Fatalf("export: count=%d err=%v", count, err)
	}
	records = readExport(t, path)
	if len(records) != 4 {
		t.Fatalf("got %d rows", len(records))
	}
	columns := make(map[string]int)
	for i, name := range records[0] {
		columns[name] = i
	}
	check := func(row int, column, want string) {
		t.Helper()
		if got := records[row][columns[column]]; got != want {
			t.Errorf("row %d %s: got %q want %q", row, column, got, want)
		}
	}
	check(1, "question", "question, \"quoted\"\nnext line")
	check(1, "raw_response", "answer")
	check(1, "latency_ms", "42")
	check(2, "status", "failed")
	check(2, "error_message", "failure")
	check(2, "raw_response", "")
	check(3, "experiment", "empty")
	check(3, "job_id", "")

	before, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	_, nextPath, err := exportExperiments(context.Background(), repo, path)
	if err != nil || nextPath != filepath.Join(filepath.Dir(path), "experiments_1.csv") {
		t.Fatalf("numbered export: path=%q err=%v", nextPath, err)
	}
	after, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	if string(before) != string(after) {
		t.Fatal("existing file changed")
	}
}

func readExport(t *testing.T, path string) [][]string {
	t.Helper()
	data, err := os.ReadFile(path)
	if err != nil {
		t.Fatal(err)
	}
	rows, err := csv.NewReader(strings.NewReader(string(data))).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	return rows
}

type cancellingExportRepository struct {
	cancel context.CancelFunc
}

func (r cancellingExportRepository) ListExperimentExport(context.Context) ([]db.ListExperimentExportRow, error) {
	r.cancel()
	return []db.ListExperimentExportRow{{ExperimentID: 1}}, nil
}

func TestExportRemovesIncompleteFileOnCancellation(t *testing.T) {
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	path := filepath.Join(t.TempDir(), "experiments.csv")
	_, _, err := exportExperiments(ctx, cancellingExportRepository{cancel: cancel}, path)
	if !errors.Is(err, context.Canceled) {
		t.Fatalf("expected cancellation, got %v", err)
	}
	if _, err := os.Stat(path); !os.IsNotExist(err) {
		t.Fatalf("incomplete export exists or cannot be checked: %v", err)
	}
}

type emptyExportRepository struct{}

func (emptyExportRepository) ListExperimentExport(context.Context) ([]db.ListExperimentExportRow, error) {
	return nil, nil
}

func TestExportCommandNames(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "report.csv")
	for i, args := range [][]string{{"--name", path}, {"-n", path}, {"-n", path}} {
		cmd := newExportCmd(emptyExportRepository{})
		var output bytes.Buffer
		cmd.SetOut(&output)
		cmd.SetArgs(args)
		if err := cmd.Execute(); err != nil {
			t.Fatal(err)
		}
		suffix := []string{"", "_1", "_2"}[i]
		candidate := filepath.Join(dir, "report"+suffix+".csv")
		if !strings.Contains(output.String(), candidate+"\n") {
			t.Fatalf("unexpected output: %s", output.String())
		}
	}
	for _, suffix := range []string{"", "_1", "_2"} {
		if _, err := os.Stat(filepath.Join(dir, "report"+suffix+".csv")); err != nil {
			t.Fatal(err)
		}
	}
}

func TestExportCommandDefaultName(t *testing.T) {
	originalDir, err := os.Getwd()
	if err != nil {
		t.Fatal(err)
	}
	if err := os.Chdir(t.TempDir()); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() {
		if err := os.Chdir(originalDir); err != nil {
			t.Error(err)
		}
	})
	for _, name := range []string{"experiments.csv", "experiments_1.csv"} {
		cmd := newExportCmd(emptyExportRepository{})
		var output bytes.Buffer
		cmd.SetOut(&output)
		if err := cmd.Execute(); err != nil {
			t.Fatal(err)
		}
		if !strings.Contains(output.String(), name+"\n") {
			t.Fatalf("unexpected output: %s", output.String())
		}
		if _, err := os.Stat(name); err != nil {
			t.Fatal(err)
		}
	}
}

func TestExportRejectsUnsupportedExtension(t *testing.T) {
	for _, name := range []string{"report", "report.txt", "report.CSV", ""} {
		cmd := newExportCmd(emptyExportRepository{})
		cmd.SetArgs([]string{"--name", name})
		if err := cmd.Execute(); err == nil || !strings.Contains(err.Error(), ".csv") {
			t.Errorf("name %q: expected extension error, got %v", name, err)
		}
	}
}
