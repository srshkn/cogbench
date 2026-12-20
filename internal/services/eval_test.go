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
	"strings"
	"testing"

	generated "cogbench/internal/generated/db"
	"cogbench/internal/prompt"
	"cogbench/internal/protocol"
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
	svc, pool := newTestEval(t, server.URL)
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

func newTestEval(t *testing.T, url string) (*service, *sql.DB) {
	t.Helper()
	pool, err := sql.Open("sqlite", filepath.Join(t.TempDir(), "test.db"))
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Close() })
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
	client := ollama.NewClient(&url)
	svc, err := NewEval(repo, client, prompt.NewHelper(), worker, func() (io.WriteCloser, error) { return os.Create(filepath.Join(t.TempDir(), "events.jsonl")) })
	if err != nil {
		t.Fatal(err)
	}
	return svc, pool
}

func TestEvalMultistage(t *testing.T) {
	var prompts []string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/api/tags" {
			io.WriteString(w, `{"models":[{"model":"test"}]}`)
			return
		}
		var body struct{ Prompt string }
		if err := json.NewDecoder(r.Body).Decode(&body); err != nil {
			t.Error(err)
			return
		}
		prompts = append(prompts, body.Prompt)
		switch len(prompts) {
		case 1:
			io.WriteString(w, `{"response":"discard"}`)
		case 2:
			http.Error(w, `{"error":"failed"}`, 500)
		case 3:
			io.WriteString(w, `{"response":"initial"}`)
		case 4:
			io.WriteString(w, `{"response":"review"}`)
		default:
			io.WriteString(w, `{"response":"final"}`)
		}
	}))
	defer server.Close()
	svc, pool := newTestEval(t, server.URL)
	path := filepath.Join(t.TempDir(), "config.yml")
	contents := `schema_version: "0.0"
providers:
  - name: ollama
    models: [{name: test}]
experiments:
  - name: chain
    protocol: multistage
    repeat: 2
    modes: [cot]
    tasks:
      - stages:
          - prompt: solve
          - prompt: check
          - prompt: finish
`
	if err := os.WriteFile(path, []byte(contents), 0600); err != nil {
		t.Fatal(err)
	}
	var answers []string
	count, err := svc.StartEval(context.Background(), &path, func(r Result) error {
		answers = append(answers, r.Answer)
		return nil
	})
	server.Close()
	if err == nil || !strings.Contains(err.Error(), "1 jobs failed") || count != 1 {
		t.Fatalf("count %d, error %v", count, err)
	}
	if !reflect.DeepEqual(answers, []string{"final"}) {
		t.Fatalf("callback answers: %v", answers)
	}
	first := "Реши задачу пошагово: solve"
	want := []string{
		first,
		"Вопрос: solve\nОтвет: discard\n\ncheck",
		first,
		"Вопрос: solve\nОтвет: initial\n\ncheck",
		"Вопрос: solve\nОтвет: initial\n\nВопрос: check\nОтвет: review\n\nfinish",
	}
	if !reflect.DeepEqual(prompts, want) {
		t.Fatalf("got %q, want %q", prompts, want)
	}
	var raw, parsed string
	if err := pool.QueryRow("SELECT raw_response, parsed_response FROM job_results").Scan(&raw, &parsed); err != nil {
		t.Fatal(err)
	}
	var turns []protocol.Response
	if err := json.Unmarshal([]byte(parsed), &turns); err != nil {
		t.Fatal(err)
	}
	expected := []protocol.Response{
		{Model: "test", Prompt: "solve", Content: "initial"},
		{Model: "test", Prompt: "check", Content: "review"},
		{Model: "test", Prompt: "finish", Content: "final"},
	}
	if raw != "final" || !reflect.DeepEqual(turns, expected) {
		t.Fatalf("saved raw %q, parsed %s", raw, parsed)
	}
}
