package cli

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/spf13/cobra"
)

// notStarted is the status of a command that did not run, because of the wait or the free memory.
const notStarted = 75

func newHeavy(env *Env) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "heavy <command>...",
		Short: "Run a build, a suite or a container in its turn, inside a memory limit",
		Long: `capataz heavy <command>...: run a build, a suite or a container in its turn, inside a memory limit.

All agents of this user share the turns. With a systemd user session the command gets its own
scope, so when it passes the limit the kernel ends it alone, and not the terminal or the user's
programs. Where that session is missing, it runs with what the machine has and says so.
It does not hold what a daemon starts for it: give a container its own --memory. A heavy
started by a command that is already inside one runs at once.

HEAVY_MEM    limit in GiB, and what must be free to start (default 8)
HEAVY_SLOTS  how many may run at the same time (default 1)
HEAVY_WAIT   seconds to wait for a turn (default 1500)
Exit 75: not started, because of the wait or the free memory. Otherwise the command's own status.`,
		RunE: func(cmd *cobra.Command, args []string) error {
			if len(args) == 0 {
				return &Exit{Code: Usage, Text: cmd.Long}
			}
			return heavy(cmd.Context(), env, args)
		},
	}
	// The first word that is not a flag is the command, and what follows belongs to it.
	cmd.Flags().SetInterspersed(false)
	return cmd
}

func heavy(ctx context.Context, env *Env, command []string) error {
	if env.Getenv("HEAVY_HELD") != "" {
		return runHeavy(ctx, env, command)
	}
	mem, err := wholeNumber(env, "HEAVY_MEM", 8)
	if err != nil {
		return err
	}
	slots, err := wholeNumber(env, "HEAVY_SLOTS", 1)
	if err != nil {
		return err
	}
	wait, err := wholeNumber(env, "HEAVY_WAIT", 1500)
	if err != nil {
		return err
	}

	turn, err := takeTurn(ctx, env, slots, time.Duration(wait)*time.Second)
	if err != nil {
		return err
	}
	defer turn.Close()

	if free, known := freeGiB(); known && free < mem {
		return &Exit{Code: notStarted, Text: fmt.Sprintf("heavy: %d GiB free, it needs %d: not started", free, mem)}
	}

	run := append([]string{"nice", "-n", "19"}, command...)
	scope := []string{"systemd-run", "--user", "--scope", "--quiet", "--collect"}
	// A newer systemd replaces $NAME in the command before it runs it, which empties a shell
	// loop's own variables. The option that stops it does not exist before systemd 254.
	asWritten := append(slices.Clone(scope), "--expand-environment=no")
	limit := []string{"-p", fmt.Sprintf("MemoryMax=%dG", mem), "-p", "MemorySwapMax=0", "--"}
	if _, err := env.Run(ctx, asWritten[0], append(asWritten[1:], "--", "true")...); err == nil {
		run = slices.Concat(asWritten, limit, run)
	} else if _, err := env.Run(ctx, scope[0], append(scope[1:], "--", "true")...); err == nil {
		run = slices.Concat(scope, limit, run)
	} else if ctx.Err() == nil {
		fmt.Fprintln(env.Stderr, "heavy: no systemd user session, running without the memory limit")
	}
	return runHeavy(ctx, env, run)
}

// wholeNumber reads a setting from the environment.
func wholeNumber(env *Env, name string, byDefault int) (int, error) {
	value := env.Getenv(name)
	if value == "" {
		return byDefault, nil
	}
	n, err := strconv.Atoi(value)
	if err != nil {
		return 0, &Exit{Code: Usage, Text: fmt.Sprintf("heavy: %s=%s is not a whole number", name, value)}
	}
	return n, nil
}

// takeTurn waits for a free turn and holds it until the file it returns is closed. The files are
// opened close-on-exec, so a process the command leaves behind does not hold the turn.
func takeTurn(ctx context.Context, env *Env, slots int, wait time.Duration) (*os.File, error) {
	const writable = 2 // access(2)'s W_OK
	dir := env.Getenv("XDG_RUNTIME_DIR")
	if dir == "" {
		dir = fmt.Sprintf("/run/user/%d", os.Getuid())
	}
	if info, err := os.Stat(dir); err != nil || !info.IsDir() || syscall.Access(dir, writable) != nil {
		if dir = env.Getenv("TMPDIR"); dir == "" {
			dir = "/tmp"
		}
	}
	for end := env.Now().Add(wait); ; {
		for n := 1; n <= slots; n++ {
			file, err := os.OpenFile(filepath.Join(dir, fmt.Sprintf("heavy.%d.lock", n)), os.O_WRONLY|os.O_CREATE, 0o666)
			if err != nil {
				return nil, &Exit{Code: 1, Text: "heavy: " + err.Error()}
			}
			err = syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
			if err == nil {
				return file, nil
			}
			file.Close()
			if !errors.Is(err, syscall.EWOULDBLOCK) {
				return nil, &Exit{Code: 1, Text: fmt.Sprintf("heavy: lock %s: %v", file.Name(), err)}
			}
		}
		if !env.Now().Before(end) {
			return nil, &Exit{Code: notStarted, Text: "heavy: every turn is still taken"}
		}
		if env.Sleep(ctx, time.Second) != nil {
			return nil, interrupted(ctx)
		}
	}
}

// freeGiB is the memory a new program can get, where the kernel tells it.
func freeGiB() (gib int, known bool) {
	info, _ := os.ReadFile("/proc/meminfo")
	for line := range strings.Lines(string(info)) {
		if field := strings.Fields(line); len(field) > 1 && field[0] == "MemAvailable:" {
			kib, err := strconv.Atoi(field[1])
			return kib >> 20, err == nil
		}
	}
	return 0, false
}

// runHeavy runs the command on this terminal and ends with its status, as a shell would tell it.
func runHeavy(ctx context.Context, env *Env, command []string) error {
	cmd := exec.Command(command[0], command[1:]...)
	cmd.Env = append(os.Environ(), "HEAVY_HELD=1")
	// A build or a suite writes more temporary files than anything else an agent starts.
	if dir, moved, err := diskTemp(env); err == nil && moved {
		fmt.Fprintf(env.Stderr, "heavy: %s is memory, temporary files go to %s\n", cmp.Or(env.Getenv("TMPDIR"), "/tmp"), dir)
		cmd.Env = append(cmd.Env, "TMPDIR="+dir)
	}
	cmd.Stdin, cmd.Stdout, cmd.Stderr = env.Stdin, env.Stdout, env.Stderr
	err := runChild(ctx, cmd)
	var ended *exec.ExitError
	var stopped *Exit
	switch {
	case err == nil:
		return nil
	case errors.As(err, &stopped):
		return stopped
	case errors.As(err, &ended):
		if status := ended.Sys().(syscall.WaitStatus); status.Signaled() {
			return &Exit{Code: 128 + int(status.Signal()), Text: "heavy: " + ended.Error()}
		}
		return &Exit{Code: ended.ExitCode()}
	case errors.Is(err, exec.ErrNotFound), errors.Is(err, fs.ErrNotExist):
		return &Exit{Code: 127, Text: "heavy: " + err.Error()}
	default:
		return &Exit{Code: 126, Text: "heavy: " + err.Error()}
	}
}
