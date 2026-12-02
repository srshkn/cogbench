package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"os/signal"
	"runtime"
	"syscall"

	"cogbench/internal/app"
	"cogbench/internal/storage/db"
	"cogbench/internal/workers"
)

// maxProcs limits the number of OS threads executing Go code simultaneously.
const (
	maxProcs = 5
)

func run() int {
	runtime.GOMAXPROCS(maxProcs)

	// -------------------------------------------------------------------------
	// Context

	ctx, stop := signal.NotifyContext(
		context.Background(),
		os.Interrupt,
		syscall.SIGTERM,
	)
	defer stop()

	// -------------------------------------------------------------------------
	// Database Manager

	dbManager, err := db.NewManager()
	if err != nil {
		fmt.Fprintln(os.Stderr, "")
		return 1
	}

	// -------------------------------------------------------------------------
	// Worker pool

	workerPool, err := workers.NewPool(4)
	if err != nil {
		fmt.Fprintln(os.Stderr, "")
		return 1
	}

	// -------------------------------------------------------------------------
	// App

	cli := app.New(dbManager, workerPool)

	// -------------------------------------------------------------------------
	// Run

	if err := cli.Run(ctx); err != nil {
		if errors.Is(err, context.Canceled) {
			fmt.Fprintln(os.Stderr, "Execution stopped")
			return 130
		}

		fmt.Fprintln(os.Stderr, err)
		return 1
	}

	return 0
}

// -------------------------------------------------------------------------
// Start

func main() {
	os.Exit(run())
}
