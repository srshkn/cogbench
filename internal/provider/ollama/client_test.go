package ollama

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"reflect"
	"testing"

	"cogbench/internal/config"
)

func TestRequestOptionalFields(t *testing.T) {
	for _, tc := range []struct {
		name    string
		options config.OllamaConfig
		want    map[string]any
	}{
		{"omitted", config.OllamaConfig{}, map[string]any{"model": "m", "prompt": "p", "stream": false}},
		{"think level", config.OllamaConfig{Think: "high"}, map[string]any{"model": "m", "prompt": "p", "stream": false, "think": "high"}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var got map[string]any
			server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
					t.Error(err)
				}
				w.Write([]byte(`{"response":"ok"}`))
			}))
			defer server.Close()
			if _, err := NewClient(&server.URL).Request(context.Background(), "m", "p", tc.options); err != nil {
				t.Fatal(err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %#v, want %#v", got, tc.want)
			}
		})
	}
}
