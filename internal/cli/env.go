// Package cli is every subcommand of capataz. A command reaches the outside world only through
// Env, so a test gives it a forge, a clock and a home of its own.
package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"time"

	"github.com/spf13/cobra"
)

// Version is set by the build.
var Version = "dev"

// Env is what a command may touch.
type Env struct {
	// Run starts a program and returns what it printed. When the program fails, the error is an
	// *exec.ExitError that holds what it wrote to its standard error.
	Run    func(ctx context.Context, name string, args ...string) ([]byte, error)
	Now    func() time.Time
	Sleep  func(ctx context.Context, d time.Duration) error
	Getenv func(key string) string
	// OnMemory says whether a folder's files are kept in memory.
	OnMemory func(path string) bool
	Stdin    io.Reader
	Stdout   io.Writer
	Stderr   io.Writer
}

// System is the Env of a real run.
func System() *Env {
	return &Env{
		Run: func(ctx context.Context, name string, args ...string) ([]byte, error) {
			return exec.CommandContext(ctx, name, args...).Output()
		},
		Now: time.Now,
		Sleep: func(ctx context.Context, d time.Duration) error {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(d):
				return nil
			}
		},
		Getenv:   os.Getenv,
		OnMemory: onMemory,
		Stdin:    os.Stdin,
		Stdout:   os.Stdout,
		Stderr:   os.Stderr,
	}
}

// Exit ends the program with a status that is part of a command's contract. Text, when there is
// any, goes to the standard error first.
type Exit struct {
	Code int
	Text string
}

func (e *Exit) Error() string { return fmt.Sprintf("exit %d: %s", e.Code, e.Text) }

// Usage is the status of a call the command does not understand.
const Usage = 64

func newRoot(env *Env) *cobra.Command {
	root := &cobra.Command{
		Use:           "capataz",
		Short:         "The tools of the capataz skill",
		Version:       Version,
		SilenceUsage:  true,
		SilenceErrors: true,
	}
	root.SetIn(env.Stdin)
	root.SetOut(env.Stdout)
	root.SetErr(env.Stderr)
	root.AddCommand(
		newHeavy(env),
		newPRWatch(env),
		newWaitFor(env),
		newWorktreeAudit(env),
		newBranchAudit(env),
		newPreflight(env),
		newUsageReport(env),
		newTmp(env),
		newGuard(env),
	)
	return root
}

// Main runs one command line and returns its exit status.
func Main(ctx context.Context, env *Env, args []string) int {
	root := newRoot(env)
	root.SetArgs(args)
	err := root.ExecuteContext(ctx)
	var exit *Exit
	switch {
	case err == nil:
		return 0
	case errors.As(err, &exit):
		if exit.Text != "" {
			fmt.Fprintln(env.Stderr, exit.Text)
		}
		return exit.Code
	case ctx.Err() != nil:
		// Interrupted: the status a shell gives a program that Ctrl-C ended.
		return 130
	default:
		// What cobra refuses (an unknown flag, a missing argument) is a usage error.
		fmt.Fprintln(env.Stderr, "capataz:", err)
		return Usage
	}
}
