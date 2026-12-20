package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestOllamaConfigValidation(t *testing.T) {
	for _, tc := range []struct {
		name, config string
		valid        bool
	}{
		{"all fields", "temperature: 0\n          seed: 0\n          num_predict: 0\n          num_ctx: 4096\n          system: hi\n          format: json\n          think: false\n          keep_alive: 5m", true},
		{"think level", "think: high", true},
		{"unknown", "temprature: 1", false},
		{"wrong type", "num_ctx: wrong", false},
		{"think number", "think: 1", false},
		{"format", "format: xml", false},
	} {
		t.Run(tc.name, func(t *testing.T) {
			content := "schema_version: '0.0'\nproviders:\n  - name: ollama\n    models:\n      - name: model\n        config:\n          " + tc.config + "\nexperiments:\n  - name: test\n    repeat: 1\n    modes: [direct]\n    tasks:\n      - questions:\n          - template: hi\n"
			path := filepath.Join(t.TempDir(), "config.yml")
			if err := os.WriteFile(path, []byte(content), 0600); err != nil {
				t.Fatal(err)
			}
			cfg, err := New(&path)
			if (err == nil) != tc.valid {
				t.Fatalf("error = %v", err)
			}
			if tc.name == "all fields" && err == nil {
				opts := cfg.Providers[0].Models[0].Options.(*OllamaConfig)
				if opts.Temperature == nil || *opts.Temperature != 0 || opts.Think != false || opts.NumCtx == nil || *opts.NumCtx != 4096 {
					t.Fatalf("options = %+v", opts)
				}
			}
			if tc.name == "unknown" && err != nil && !strings.Contains(err.Error(), "temprature") {
				t.Fatal(err)
			}
		})
	}
}

func TestMultistageConfig(t *testing.T) {
	path := "../../example.yml"
	cfg, err := New(&path)
	if err != nil {
		t.Fatal(err)
	}
	task := &cfg.Experiments[1].Tasks[0]
	if len(task.Stages) != 2 {
		t.Fatalf("got %d stages", len(task.Stages))
	}
	for _, invalid := range []Task{
		{},
		{Stages: []Stage{{Prompt: "start"}, {Prompt: " "}}},
		{Stages: task.Stages, Vars: []map[string]string{}},
		{Stages: task.Stages, Questions: []Question{{Template: "question"}}},
	} {
		*task = invalid
		if err := cfg.validat(); err == nil {
			t.Errorf("accepted invalid task %+v", invalid)
		}
	}
}
