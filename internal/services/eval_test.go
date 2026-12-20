package services

import (
	"context"
	"database/sql"
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"reflect"
	"testing"

	generated "cogbench/internal/generated/db"
	"cogbench/internal/prompt"
	"cogbench/internal/provider/ollama"
	workerpool "cogbench/internal/workers"
	_ "modernc.org/sqlite"
)

type testRepo struct {
	*generated.Queries
	db *sql.DB
}

func (r *testRepo) Transaction(ctx context.Context, fn func(*generated.Queries) error) error {
	tx, err := r.db.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if err := fn(r.Queries.WithTx(tx)); err != nil {
		return err
	}
	return tx.Commit()
}

func TestEvalSendsSavedModelConfig(t *testing.T) {
	var got map[string]any
	var calls int
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/api/tags":
			w.Write([]byte(`{"models":[{"model":"test"}]}`))
		case "/api/generate":
			calls++
			if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
				t.Error(err)
			}
			w.Write([]byte(`{"response":"answer"}`))
		default:
			t.Errorf("unexpected path: %s", r.URL.Path)
		}
	}))
	defer server.Close()
	pool, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	pool.SetMaxOpenConns(1)
	if _, err := pool.Exec("PRAGMA foreign_keys = ON"); err != nil {
		t.Fatal(err)
	}
	migration, err := os.ReadFile("../storage/db/migrations/000001_init.up.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(string(migration)); err != nil {
		t.Fatal(err)
	}
	repo := &testRepo{Queries: generated.New(pool), db: pool}
	worker, err := workerpool.NewPool(1)
	if err != nil {
		t.Fatal(err)
	}
	client := ollama.NewClient(&server.URL)
	svc, err := NewEval(repo, client, prompt.NewHelper(), worker, func() (io.WriteCloser, error) { return os.Create(filepath.Join(t.TempDir(), "events.jsonl")) })
	if err != nil {
		t.Fatal(err)
	}
	path := filepath.Join(t.TempDir(), "config.yml")
	contents := `schema_version: "0.0"
providers:
  - name: ollama
    models:
      - name: test
        config:
          temperature: 0
          seed: 0
          num_predict: 10
          num_ctx: 4096
          system: instruction
          format: json
          think: false
          keep_alive: 5m
experiments:
  - name: test
    repeat: 1
    modes: [direct]
    tasks:
      - questions:
          - template: question
`
	if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
	count, err := svc.StartEval(context.Background(), &path, nil)
	if err != nil || count != 1 {
		t.Fatalf("count %d, error %v", count, err)
	}
	server.Close()
	if calls != 1 {
		t.Fatalf("generation calls = %d, want 1", calls)
	}
	var answer string
	if err := pool.QueryRow("SELECT raw_response FROM job_results").Scan(&answer); err != nil {
		t.Fatal(err)
	}
	if answer != "answer" {
		t.Fatalf("saved response = %q, want answer", answer)
	}
	want := map[string]any{"model": "test", "prompt": "Ответь кратко: question", "stream": false, "system": "instruction", "format": "json", "think": false, "keep_alive": "5m", "options": map[string]any{"temperature": float64(0), "seed": float64(0), "num_predict": float64(10), "num_ctx": float64(4096)}}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %#v, want %#v", got, want)
	}
}
