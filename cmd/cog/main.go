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
	// New App

	app, num := app.New()
	if num == 1 {
		return num
	}
	defer app.Close()

	// -------------------------------------------------------------------------
	// Run

	if err := app.Run(ctx); err != nil {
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
