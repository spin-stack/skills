package cli

import (
	"context"
	"errors"
	"os"
	"os/exec"
	"os/signal"
	"strings"
	"syscall"
)

// runChild runs cmd to its end and passes a SIGTERM on to it.
//
// Ctrl-C needs no passing on: the terminal sends it to the whole process group, where the child
// is too, and many programs take a second one as "stop without cleaning up".
func runChild(ctx context.Context, cmd *exec.Cmd) error {
	term := make(chan os.Signal, 1)
	signal.Notify(term, syscall.SIGTERM)
	defer signal.Stop(term)
	if ctx.Err() != nil {
		return interrupted(ctx)
	}
	err := cmd.Start()
	if errors.Is(err, syscall.ENOEXEC) {
		// A script with no #! line: a shell runs it itself, and so does nice.
		cmd = &exec.Cmd{
			Path: "/bin/sh", Args: append([]string{"sh", cmd.Path}, cmd.Args[1:]...),
			Env: cmd.Env, Stdin: cmd.Stdin, Stdout: cmd.Stdout, Stderr: cmd.Stderr,
		}
		err = cmd.Start()
	}
	if err != nil {
		return err
	}
	done := make(chan error, 1)
	go func() { done <- cmd.Wait() }()
	for {
		select {
		case err := <-done:
			return err
		case <-term:
			_ = cmd.Process.Signal(syscall.SIGTERM) // It fails only when the child has already ended.
		}
	}
}

// interrupted is the status a shell gives a program that a signal ended, for a signal that came
// while no child was there to answer it.
func interrupted(ctx context.Context) error {
	sig := syscall.SIGINT
	// signal.NotifyContext tells which signal it was only in the text of the cause.
	if strings.HasPrefix(context.Cause(ctx).Error(), syscall.SIGTERM.String()) {
		sig = syscall.SIGTERM
	}
	return &Exit{Code: 128 + int(sig)}
}
