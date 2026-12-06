package ollama

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"cogbench/internal/config"
	"cogbench/internal/provider"
)

type ollama struct {
	baseURL string
	client  *http.Client
}

func NewClient(url *string) *ollama {
	var baseURL string
	if url != nil {
		baseURL = *url
	} else {
		baseURL = provider.BaseAddresse[provider.Ollama]
	}

	return &ollama{
		baseURL: strings.TrimRight(baseURL, "/"),
		client: &http.Client{
			Timeout: 5 * time.Minute,
		},
	}
}

// BaseURL returns the address used for Ollama requests.
func (c *ollama) BaseURL() string {
	return c.baseURL
}

func (c *ollama) Request(
	ctx context.Context,
	model, prompt string,
	options config.OllamaConfig,
) (string, error) {
	payload := struct {
		Model     string         `json:"model"`
		Prompt    string         `json:"prompt"`
		Stream    bool           `json:"stream"`
		System    *string        `json:"system,omitempty"`
		Format    *string        `json:"format,omitempty"`
		Think     any            `json:"think,omitempty"`
		KeepAlive *string        `json:"keep_alive,omitempty"`
		Options   map[string]any `json:"options,omitempty"`
	}{Model: model, Prompt: prompt, System: options.System, Format: options.Format,
		Think: options.Think, KeepAlive: options.KeepAlive, Options: make(map[string]any)}
	if options.Temperature != nil {
		payload.Options["temperature"] = *options.Temperature
	}
	if options.Seed != nil {
		payload.Options["seed"] = *options.Seed
	}
	if options.NumPredict != nil {
		payload.Options["num_predict"] = *options.NumPredict
	}
	if options.NumCtx != nil {
		payload.Options["num_ctx"] = *options.NumCtx
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return "", err
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost,
		c.baseURL+"/api/generate", bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	var result struct {
		Response string `json:"response"`
		Error    string `json:"error"`
	}
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return "", err
	}
	if resp.StatusCode != http.StatusOK || result.Error != "" {
		return "", fmt.Errorf("ollama (%d): %s", resp.StatusCode, result.Error)
	}
	return result.Response, nil
}

func (o *ollama) ListModels(
	ctx context.Context,
) ([]Model, error) {
	req, err := http.NewRequestWithContext(
		ctx,
		http.MethodGet,
		o.baseURL+"/api/tags",
		nil,
	)
	if err != nil {
		return nil, err
	}

	resp, err := o.client.Do(req)
	if err != nil {
		return nil, fmt.Errorf(
			"ollama is unavailable: %w", err,
		)
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf(
			"ollama returned HTTP %d",
			resp.StatusCode,
		)
	}

	result := ListModelsResponse{}

	if err := json.NewDecoder(
		io.LimitReader(resp.Body, 8<<20),
	).Decode(&result); err != nil {
		return nil, fmt.Errorf("decode Ollama models: %w", err)
	}

	return result.Models, nil
}
