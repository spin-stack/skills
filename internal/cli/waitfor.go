package cli

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"time"

	"github.com/spf13/cobra"
)

func newWaitFor(env *Env) *cobra.Command {
	var seconds float64
	var minutes int
	cmd := &cobra.Command{
		Use:   "wait-for [-i seconds] [-t minutes] <command>...",
		Short: "Return when a command succeeds",
		Long: `capataz wait-for [-i seconds] [-t minutes] <command>...: return when the command succeeds.

For what pr-watch does not watch: a release that appears, the version an installation
reports, a secret somebody has to add.
  capataz wait-for gh release view v1.4.0 -R owner/repo
  capataz wait-for sh -c 'curl -fsS https://host/version | grep -q 1.4.0'
For a run that can also fail, use what ends either way: gh run watch <id> --exit-status.
Exit 0 when it succeeded, with its output. Exit 2 when the time ran out (-t, default 60 minutes),
with the output of the last try.`,
		DisableFlagsInUseLine: true,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return &Exit{Code: Usage, Text: cmd.Long}
			}
			if !(seconds >= 0) {
				return &Exit{Code: Usage, Text: fmt.Sprintf("wait_for: -i %v is not a number of seconds", seconds)}
			}
			return waitFor(cmd.Context(), env, args, time.Duration(seconds*float64(time.Second)), minutes)
		},
	}
	cmd.Flags().Float64VarP(&seconds, "interval", "i", 30, "seconds between two tries")
	cmd.Flags().IntVarP(&minutes, "timeout", "t", 60, "minutes to keep trying")
	// The first word that is not a flag is the command, and what follows belongs to it.
	cmd.Flags().SetInterspersed(false)
	return cmd
}

func waitFor(ctx context.Context, env *Env, command []string, every time.Duration, minutes int) error {
	for end := env.Now().Add(time.Duration(minutes) * time.Minute); ; {
		var out bytes.Buffer
		cmd := exec.Command(command[0], command[1:]...)
		cmd.Stdin, cmd.Stdout, cmd.Stderr = env.Stdin, &out, &out
		err := runChild(ctx, cmd)
		if err != nil && ctx.Err() != nil {
			return interrupted(ctx)
		}
		if _, ran := errors.AsType[*exec.ExitError](err); err != nil && !ran {
			fmt.Fprintln(&out, "wait_for:", err)
		}
		if err == nil || !env.Now().Before(end) {
			fmt.Fprintf(env.Stdout, "%s\n", bytes.TrimRight(out.Bytes(), "\n"))
			if err == nil {
				return nil
			}
			return &Exit{Code: 2, Text: fmt.Sprintf("wait_for: not yet after %d minutes", minutes)}
		}
		if env.Sleep(ctx, every) != nil {
			return interrupted(ctx)
		}
	}
}
