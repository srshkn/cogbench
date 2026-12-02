package app

import (
	"context"

	"cogbench/internal/cli"
)

type workerPool interface {
	Run(ctx context.Context, handler func(ctx context.Context) error) error
}

type app struct {
	db     cli.DBManager
	worker workerPool
}

func New(db cli.DBManager, worker workerPool) *app {
	return &app{
		db:     db,
		worker: worker,
	}
}

func (a *app) Run(
	ctx context.Context,
) error {
	return cli.Execute(ctx, a.db, a.worker)
}
