package cli

import (
	"context"
	"fmt"

	genDB "cogbench/internal/generated/db"
	"cogbench/internal/services"

	"github.com/spf13/cobra"
)

type logger interface {
	Write(event map[string]any) error
}

type workerPool interface {
	Run(ctx context.Context, handler func(ctx context.Context) error) error
}

type DBManager interface {
	genDB.Querier
	Transaction(ctx context.Context, fn func(q *genDB.Queries) error) error
}

type cli struct {
	cmd *cobra.Command
}

func New(
	db DBManager,
	provider services.Provider,
	prompt services.PromptHelper,
	worker workerPool,
	logger logger,
) (*cli, error) {

	svcEval, err := services.NewEval(
		db,
		provider,
		prompt,
		worker,
		logger,
	)
	if err != nil {
		return nil, fmt.Errorf("initialize eval service: %w", err)
	}

	rootCmd := newRootCmd()

	rootCmd.AddCommand(newEvalCmd(svcEval))
	rootCmd.AddCommand(newExportCmd(db))

	return &cli{
		cmd: rootCmd,
	}, nil
}

func (c *cli) Execute(ctx context.Context) error {
	return c.cmd.ExecuteContext(ctx)
}
