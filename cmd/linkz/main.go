package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"linkz/internal/cli"
)

func main() {
	os.Exit(run())
}

// run is separate from main so the deferred stop runs before os.Exit.
func run() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	return cli.Run(ctx, os.Args[1:], os.Stdout, os.Stderr)
}
