package app

import (
	"context"
	"fmt"
	"os"

	"cogbench/internal/cli"
	"cogbench/internal/monitoring"
	"cogbench/internal/prompt"
	"cogbench/internal/provider/ollama"
	"cogbench/internal/storage/db"
	"cogbench/internal/workers"
)

type CLI interface {
	Execute(ctx context.Context) error
}

type workerPool interface {
	Run(ctx context.Context, handler func(ctx context.Context) error) error
}

type app struct {
	cmd     CLI
	db      cli.DBManager
	worker  workerPool
	logFile *os.File
}

func New() (*app, int) {

	// -------------------------------------------------------------------------
	// Database Manager

	dbManager, err := db.NewManager()
	if err != nil {
		fmt.Fprintln(os.Stderr, "")
		return nil, 1
	}

	// -------------------------------------------------------------------------
	// Worker pool

	workerPool, err := workers.NewPool(4)
	if err != nil {
		fmt.Fprintln(os.Stderr, "")
		return nil, 1
	}

	// -------------------------------------------------------------------------
	// Propmpt helper

	hp := prompt.NewHelper()

	// -------------------------------------------------------------------------
	// Provider

	provider := ollama.NewClient(nil)

	// -------------------------------------------------------------------------
	// Monitofing

	file, err := monitoring.Open()
	if err != nil {
		fmt.Fprintln(os.Stderr, err)
		return nil, 1
	}

	logger := monitoring.New(file)

	// -------------------------------------------------------------------------
	// CLI

	cmd, err := cli.New(
		dbManager,
		provider,
		hp,
		workerPool,
		logger,
	)
	if err != nil {
		file.Close()
		fmt.Fprintln(os.Stderr, err)
		return nil, 1
	}

	return &app{
		cmd:     cmd,
		db:      dbManager,
		worker:  workerPool,
		logFile: file,
	}, 0
}

func (a *app) Run(
	ctx context.Context,
) error {
	return a.cmd.Execute(ctx)
}

func (a *app) Close() error {
	return a.logFile.Close()
}
