package cli

import (
	"cogbench/internal/monitoring"
	"context"
	"fmt"
	"io"

	"github.com/spf13/cobra"

	"cogbench/internal/prompt"
	"cogbench/internal/provider/ollama"
	"cogbench/internal/services"

	genDB "cogbench/internal/generated/db"
)

type workerPool interface {
	Run(ctx context.Context, handler func(ctx context.Context) error) error
}

type DBManager interface {
	genDB.Querier
	Transaction(ctx context.Context, fn func(q *genDB.Queries) error) error
}

func Execute(
	ctx context.Context,
	db DBManager,
	worker workerPool,
) error {
	rootCmd := &cobra.Command{
		Use:           "cog",
		Short:         "CLI for experimenting with LLMs",
		SilenceUsage:  true,
		SilenceErrors: true,
	}

	client := ollama.NewClient(nil)

	prmptHalper := prompt.NewHelper()

	evlSVC, err := services.NewEval(db, client, prmptHalper, worker, func() (io.WriteCloser, error) { return monitoring.Open() })
	if err != nil {
		return fmt.Errorf("initialize eval service: %w", err)
	}

	rootCmd.AddCommand(newRunCmd())
	rootCmd.AddCommand(newEvalCmd(evlSVC))
	rootCmd.AddCommand(newExportCmd(db))

	return rootCmd.ExecuteContext(ctx)
}
