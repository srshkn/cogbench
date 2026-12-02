package cli

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

type GenerateRequest struct {
	Model  string `json:"model"`
	Prompt string `json:"prompt"`
	Stream bool   `json:"stream"`
}

type GenerateResponse struct {
	Response string `json:"response"`
	Error    string `json:"error"`
}

func newRunCmd() *cobra.Command {
	var model string
	var host string

	cmd := &cobra.Command{
		Use:   "run [prompt]",
		Short: "Send a prompt to Ollama",
		Args:  cobra.ExactArgs(1),

		RunE: func(cmd *cobra.Command, args []string) error {
			payload := GenerateRequest{
				Model:  model,
				Prompt: args[0],
				Stream: false,
			}

			body, err := json.Marshal(payload)
			if err != nil {
				return err
			}

			url := strings.TrimRight(host, "/") + "/api/generate"

			req, err := http.NewRequestWithContext(
				cmd.Context(),
				http.MethodPost,
				url,
				bytes.NewReader(body),
			)
			if err != nil {
				return err
			}

			req.Header.Set("Content-Type", "application/json")

			client := &http.Client{
				Timeout: 5 * time.Minute,
			}

			resp, err := client.Do(req)
			if err != nil {
				return err
			}
			defer resp.Body.Close()

			var result GenerateResponse

			if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
				return err
			}

			if resp.StatusCode != http.StatusOK {
				return fmt.Errorf(
					"ollama error (%d): %s",
					resp.StatusCode,
					result.Error,
				)
			}

			fmt.Fprintln(cmd.OutOrStdout(), result.Response)
			return nil
		},
	}

	cmd.Flags().StringVar(
		&model, "model", "qwen2.5:0.5b", "Model name",
	)

	cmd.Flags().StringVar(
		&host, "host", "http://localhost:11434", "Ollama URL",
	)

	return cmd
}
