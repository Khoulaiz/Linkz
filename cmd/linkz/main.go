package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"linkz/internal/cli"
)

// version and commit are set by the release build:
//
//	go build -ldflags "-X main.version=1.2.3 -X main.commit=abc1234" ./cmd/linkz
var (
	version = "dev"
	commit  = "unknown"
)

func main() {
	os.Exit(run())
}

// run is separate from main so the deferred stop runs before os.Exit.
func run() int {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	return cli.Run(ctx, cli.FormatVersion(version, commit), os.Args[1:], os.Stdout, os.Stderr)
}
