// Command helper runs the independent local privileged executor (solomast-helper).
package main

import (
	"context"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"syscall"

	"solomast/internal/helper"
	"solomast/internal/platform/redact"
)

func main() {
	if err := run(context.Background()); err != nil {
		fmt.Fprintf(os.Stderr, "solomast-helper: %v\n", err)
		os.Exit(1)
	}
}

func run(parent context.Context) error {
	ctx, stop := signal.NotifyContext(parent, syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	logger := slog.New(slog.NewTextHandler(os.Stdout, &slog.HandlerOptions{
		ReplaceAttr: redact.ReplaceAttr,
	}))
	srv := helper.NewServer(logger, helper.Policy{AllowedActions: map[string]struct{}{}})
	return srv.Run(ctx)
}
