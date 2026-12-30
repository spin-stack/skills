// Command capataz holds the tools of the capataz skill: one binary, a subcommand each.
package main

import (
	"context"
	"os"
	"os/signal"
	"syscall"

	"github.com/spin-stack/skills/plugins/capataz/internal/cli"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	os.Exit(cli.Main(ctx, cli.System(), os.Args[1:]))
}
