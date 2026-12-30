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
	// Started in the background by a script, a program has Ctrl-C ignored, and so must its children.
	signals := []os.Signal{syscall.SIGTERM}
	if !signal.Ignored(os.Interrupt) {
		signals = append(signals, os.Interrupt)
	}
	ctx, stop := signal.NotifyContext(context.Background(), signals...)
	defer stop()
	os.Exit(cli.Main(ctx, cli.System(), os.Args[1:]))
}
