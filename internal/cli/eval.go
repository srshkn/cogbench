package cli

import (
	"context"
	"fmt"

	"cogbench/internal/services"

	"github.com/spf13/cobra"
)

type service interface {
	StartEval(ctx context.Context, configPath *string, onResult func(services.Result) error) (int, error)
}

func newEvalCmd(
	svc service,
) *cobra.Command {
	var configPath string

	cmd := &cobra.Command{
		Use:   "eval",
		Short: "Run an LLM experiment from YAML",
		RunE: func(cmd *cobra.Command, args []string) error {

			total, err := svc.StartEval(
				cmd.Context(),
				&configPath,
				func(r services.Result) error {
					_, err := fmt.Fprintf(
						cmd.OutOrStdout(),
						"\n[%d] Model: %s | Repeat: %d\nPrompt: %s\nAnswer: %s\n",
						r.Number, r.Model, r.Repeat, r.Prompt, r.Answer,
					)

					return err
				},
			)
			if err != nil {
				return err
			}

			_, err = fmt.Fprintf(
				cmd.OutOrStdout(),
				"\nCompleted: %d requests\n",
				total,
			)

			return err
		},
	}

	cmd.Flags().StringVarP(
		&configPath, "config", "c",
		"experiment.yaml", "YAML config path",
	)

	return cmd
}
