package cli

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"testing"
	"time"
)

// heavyBench runs command lines in this process: with real children, a clock that only sleeping
// moves, a folder of its own for the turns, and no systemd session.
type heavyBench struct {
	env            *Env
	stdout, stderr bytes.Buffer
	slept          time.Duration
	turns          string
}

func newHeavyBench(t *testing.T) *heavyBench {
	t.Helper()
	b := &heavyBench{env: System(), turns: t.TempDir()}
	t.Setenv("XDG_RUNTIME_DIR", b.turns)
	t.Setenv("HEAVY_MEM", "1")
	for _, name := range []string{"HEAVY_HELD", "HEAVY_SLOTS", "HEAVY_WAIT"} {
		t.Setenv(name, "")
	}
	start := time.Now()
	b.env.Now = func() time.Time { return start.Add(b.slept) }
	b.env.Sleep = func(_ context.Context, d time.Duration) error { b.slept += d; return nil }
	b.env.Run = func(context.Context, string, ...string) ([]byte, error) { return nil, errors.New("no session") }
	b.env.Stdin, b.env.Stdout, b.env.Stderr = nil, &b.stdout, &b.stderr
	// Where this machine keeps /tmp is not what these tests are about: one test says it is memory.
	b.env.OnMemory = func(string) bool { return false }
	return b
}

func (b *heavyBench) run(t *testing.T, args ...string) int {
	t.Helper()
	b.stdout.Reset()
	b.stderr.Reset()
	return Main(t.Context(), b.env, args)
}

// runUntilSignal is a run that gets the signal in its first sleep.
func (b *heavyBench) runUntilSignal(t *testing.T, sig syscall.Signal, args ...string) int {
	t.Helper()
	ctx, stop := signal.NotifyContext(t.Context(), sig)
	defer stop()
	b.env.Sleep = func(ctx context.Context, _ time.Duration) error {
		if err := syscall.Kill(os.Getpid(), sig); err != nil {
			t.Fatal(err)
		}
		<-ctx.Done()
		return ctx.Err()
	}
	return Main(ctx, b.env, args)
}

// take holds a turn the way heavy.sh does, until the function it returns is called.
func (b *heavyBench) take(t *testing.T, turn int) (release func()) {
	t.Helper()
	file, err := os.Create(filepath.Join(b.turns, fmt.Sprintf("heavy.%d.lock", turn)))
	if err != nil {
		t.Fatal(err)
	}
	if err := syscall.Flock(int(file.Fd()), syscall.LOCK_EX|syscall.LOCK_NB); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { file.Close() })
	return func() { file.Close() }
}

func writeScript(t *testing.T, name, text string) string {
	t.Helper()
	path := filepath.Join(t.TempDir(), name)
	if err := os.WriteFile(path, []byte(text), 0o755); err != nil {
		t.Fatal(err)
	}
	return path
}

func TestHeavyEndsWithTheStatusOfTheCommand(t *testing.T) {
	bare := writeScript(t, "bare", "exit 7\n")
	for _, held := range []string{"", "1"} {
		for _, c := range []struct {
			want    int
			command []string
		}{
			{0, []string{"true"}},
			{7, []string{"sh", "-c", "exit 7"}},
			{7, []string{bare}},
			{137, []string{"sh", "-c", "kill -KILL $$"}},
			{127, []string{"capataz-no-such-command"}},
			{127, []string{"/no/such/command"}},
			{126, []string{"/"}},
		} {
			t.Run(fmt.Sprintf("held=%s/%v", held, c.command), func(t *testing.T) {
				b := newHeavyBench(t)
				t.Setenv("HEAVY_HELD", held)
				if got := b.run(t, append([]string{"heavy"}, c.command...)...); got != c.want {
					t.Errorf("status %d, want %d; stderr %q", got, c.want, &b.stderr)
				}
			})
		}
	}
}

func TestHeavyGivesTheCommandItsFlags(t *testing.T) {
	b := newHeavyBench(t)
	if code := b.run(t, "heavy", "echo", "-run", "X", "./...", "--help", "--", "-h"); code != 0 {
		t.Fatalf("status %d, stderr %q", code, &b.stderr)
	}
	if got, want := b.stdout.String(), "-run X ./... --help -- -h\n"; got != want {
		t.Errorf("the command got %q, want %q", got, want)
	}
}

func TestHeavyWaitsForItsTurn(t *testing.T) {
	t.Run("the turn stays taken", func(t *testing.T) {
		b := newHeavyBench(t)
		b.take(t, 1)
		if code := b.run(t, "heavy", "echo", "ran"); code != 75 {
			t.Errorf("status %d, want 75", code)
		}
		if got, want := b.stderr.String(), "heavy: every turn is still taken\n"; got != want {
			t.Errorf("stderr %q, want %q", got, want)
		}
		if b.stdout.Len() > 0 {
			t.Error("the command ran")
		}
		if b.slept != 1500*time.Second {
			t.Errorf("it waited %v, want the default of 1500s", b.slept)
		}
	})
	for sig, want := range map[syscall.Signal]int{syscall.SIGINT: 130, syscall.SIGTERM: 143} {
		t.Run("a signal ends the wait: "+sig.String(), func(t *testing.T) {
			b := newHeavyBench(t)
			b.take(t, 1)
			if code := b.runUntilSignal(t, sig, "heavy", "echo", "ran"); code != want || b.stdout.Len() > 0 {
				t.Errorf("status %d, stdout %q, want %d and nothing run", code, &b.stdout, want)
			}
		})
	}
	t.Run("the turn is given back", func(t *testing.T) {
		b := newHeavyBench(t)
		t.Setenv("HEAVY_WAIT", "10")
		release := b.take(t, 1)
		sleep := b.env.Sleep
		b.env.Sleep = func(ctx context.Context, d time.Duration) error {
			if b.slept == 3*time.Second {
				release()
			}
			return sleep(ctx, d)
		}
		if code := b.run(t, "heavy", "echo", "ran"); code != 0 || b.stdout.String() != "ran\n" {
			t.Errorf("status %d, stdout %q, stderr %q", code, &b.stdout, &b.stderr)
		}
		if b.slept != 4*time.Second {
			t.Errorf("it waited %v, want 4s: a try each second", b.slept)
		}
	})
}

func TestHeavySlots(t *testing.T) {
	b := newHeavyBench(t)
	t.Setenv("HEAVY_WAIT", "0")
	t.Setenv("HEAVY_SLOTS", "2")
	b.take(t, 1)
	if code := b.run(t, "heavy", "true"); code != 0 {
		t.Errorf("one of two turns is free: status %d, stderr %q", code, &b.stderr)
	}
	b.take(t, 2)
	if code := b.run(t, "heavy", "true"); code != 75 {
		t.Errorf("both turns are taken: status %d, want 75", code)
	}
}

func TestHeavyNeedsTheMemoryFree(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("only Linux has /proc/meminfo")
	}
	b := newHeavyBench(t)
	t.Setenv("HEAVY_MEM", "1000000")
	if code := b.run(t, "heavy", "echo", "ran"); code != 75 || b.stdout.Len() > 0 {
		t.Errorf("status %d, stdout %q, want 75 and nothing run", code, &b.stdout)
	}
	if got, want := b.stderr.String(), " GiB free, it needs 1000000: not started\n"; !strings.HasPrefix(got, "heavy: ") || !strings.HasSuffix(got, want) {
		t.Errorf("stderr %q, want it to end in %q", got, want)
	}
}

func TestHeavyWithoutASessionRunsWithoutTheLimit(t *testing.T) {
	b := newHeavyBench(t)
	if code := b.run(t, "heavy", "sh", "-c", "ps -o ni= -p $$"); code != 0 {
		t.Errorf("status %d", code)
	}
	if got := strings.TrimSpace(b.stdout.String()); got != "19" {
		t.Errorf("the command ran at niceness %q, want 19", got)
	}
	if got, want := b.stderr.String(), "heavy: no systemd user session, running without the memory limit\n"; got != want {
		t.Errorf("stderr %q, want %q", got, want)
	}
}

func TestHeavyWithASessionRunsInsideTheLimit(t *testing.T) {
	b := newHeavyBench(t)
	b.env.Run = System().Run
	calls := filepath.Join(t.TempDir(), "calls")
	systemd := writeScript(t, "systemd-run",
		"#!/bin/sh\necho \"$*\" >>"+calls+"\nwhile [ \"$1\" != -- ]; do shift; done\nshift\nexec \"$@\"\n")
	t.Setenv("PATH", filepath.Dir(systemd)+":"+os.Getenv("PATH"))
	if code := b.run(t, "heavy", "sh", "-c", "exit 7"); code != 7 || b.stderr.Len() > 0 {
		t.Errorf("status %d, stderr %q, want 7 and nothing said", code, &b.stderr)
	}
	got, err := os.ReadFile(calls)
	if err != nil {
		t.Fatal(err)
	}
	want := "--user --scope --quiet --collect --expand-environment=no -- true\n" +
		"--user --scope --quiet --collect --expand-environment=no -p MemoryMax=1G -p MemorySwapMax=0 -- nice -n 19 sh -c exit 7\n"
	if string(got) != want {
		t.Errorf("systemd-run got\n%swant\n%s", got, want)
	}
}

func TestHeavyOnASystemdThatDoesNotKnowTheOptionStillLimits(t *testing.T) {
	b := newHeavyBench(t)
	b.env.Run = System().Run
	calls := filepath.Join(t.TempDir(), "calls")
	systemd := writeScript(t, "systemd-run",
		"#!/bin/sh\ncase \"$*\" in *expand-environment*) exit 1 ;; esac\necho \"$*\" >>"+calls+
			"\nwhile [ \"$1\" != -- ]; do shift; done\nshift\nexec \"$@\"\n")
	t.Setenv("PATH", filepath.Dir(systemd)+":"+os.Getenv("PATH"))
	if code := b.run(t, "heavy", "sh", "-c", "exit 7"); code != 7 || b.stderr.Len() > 0 {
		t.Errorf("status %d, stderr %q, want 7 and nothing said", code, &b.stderr)
	}
	got, _ := os.ReadFile(calls)
	want := "--user --scope --quiet --collect -- true\n" +
		"--user --scope --quiet --collect -p MemoryMax=1G -p MemorySwapMax=0 -- nice -n 19 sh -c exit 7\n"
	if string(got) != want {
		t.Errorf("systemd-run got\n%swant\n%s", got, want)
	}
}

func TestHeavyRefusesWhatItCannotUse(t *testing.T) {
	b := newHeavyBench(t)
	if code := b.run(t, "heavy"); code != Usage || !strings.Contains(b.stderr.String(), "HEAVY_SLOTS") {
		t.Errorf("no command: status %d, stderr %q, want 64 and the usage", code, &b.stderr)
	}
	for _, name := range []string{"HEAVY_MEM", "HEAVY_SLOTS", "HEAVY_WAIT"} {
		t.Run(name, func(t *testing.T) {
			b := newHeavyBench(t)
			t.Setenv(name, "1.5")
			if code := b.run(t, "heavy", "echo", "ran"); code != Usage || b.stdout.Len() > 0 {
				t.Errorf("status %d, stdout %q, want 64 and nothing run", code, &b.stdout)
			}
			if !strings.Contains(b.stderr.String(), name+"=1.5") {
				t.Errorf("stderr %q does not name the setting", &b.stderr)
			}
		})
	}
	t.Run("the folder of the turns", func(t *testing.T) {
		b := newHeavyBench(t)
		if err := os.Mkdir(filepath.Join(b.turns, "heavy.1.lock"), 0o755); err != nil {
			t.Fatal(err)
		}
		if code := b.run(t, "heavy", "echo", "ran"); code != 1 || b.stdout.Len() > 0 {
			t.Errorf("status %d, stdout %q, want 1 and nothing run", code, &b.stdout)
		}
	})
}

func TestHeavyFallsBackToTheTemporaryFolder(t *testing.T) {
	b := newHeavyBench(t)
	b.take(t, 1)
	t.Setenv("HEAVY_WAIT", "0")
	t.Setenv("TMPDIR", b.turns)
	t.Setenv("XDG_RUNTIME_DIR", filepath.Join(b.turns, "missing"))
	if code := b.run(t, "heavy", "true"); code != 75 {
		t.Errorf("status %d, want 75: the turn in TMPDIR is taken", code)
	}
}

// heavyProgram is the real binary in a process group of its own, for what only a process shows:
// signals, and what one run passes to the next.
type heavyProgram struct {
	cmd    *exec.Cmd
	stdout *bufio.Reader
	stderr bytes.Buffer
}

func buildCapataz(t *testing.T) string {
	t.Helper()
	bin := filepath.Join(t.TempDir(), "capataz")
	if out, err := exec.Command("go", "build", "-o", bin, "../../cmd/capataz").CombinedOutput(); err != nil {
		t.Fatalf("%v\n%s", err, out)
	}
	return bin
}

func startProgram(t *testing.T, name string, args ...string) *heavyProgram {
	t.Helper()
	p := &heavyProgram{cmd: exec.Command(name, args...)}
	p.cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	p.cmd.Stderr = &p.stderr
	out, err := p.cmd.StdoutPipe()
	if err != nil {
		t.Fatal(err)
	}
	p.stdout = bufio.NewReader(out)
	if err := p.cmd.Start(); err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { syscall.Kill(-p.cmd.Process.Pid, syscall.SIGKILL) })
	return p
}

func (p *heavyProgram) line(t *testing.T) string {
	t.Helper()
	line, err := p.stdout.ReadString('\n')
	if err != nil {
		t.Fatalf("the command printed no line: %v", err)
	}
	return strings.TrimSpace(line)
}

func (p *heavyProgram) status(t *testing.T) int {
	t.Helper()
	err := p.cmd.Wait()
	if p.cmd.ProcessState == nil {
		t.Fatal(err)
	}
	return p.cmd.ProcessState.ExitCode()
}

func TestHeavyProgram(t *testing.T) {
	capataz := buildCapataz(t)
	newHeavyBench(t)
	noSession := writeScript(t, "systemd-run", "#!/bin/sh\nexit 1\n")
	t.Setenv("PATH", filepath.Dir(noSession)+":"+os.Getenv("PATH"))
	t.Setenv("HEAVY_WAIT", "0")
	const trap = `trap 'exit 5' INT; trap 'exit 6' TERM; echo ready
n=0; while [ ! -e "$0" ] && [ $((n += 1)) -lt 100 ]; do sleep 0.05; done; exit 4`

	t.Run("a heavy inside a heavy runs at once", func(t *testing.T) {
		if got := startProgram(t, capataz, "heavy", capataz, "heavy", "sh", "-c", "exit 7").status(t); got != 7 {
			t.Errorf("status %d, want 7", got)
		}
	})
	t.Run("the turn is held while the command runs, and not by what it leaves behind", func(t *testing.T) {
		p := startProgram(t, capataz, "heavy", "sh", "-c",
			`HEAVY_HELD= "$0" heavy true 2>/dev/null; echo $?; sleep 60 >/dev/null 2>&1 & echo $!`, capataz)
		if got := p.line(t); got != "75" {
			t.Errorf("a second heavy ended with %s while the command ran, want 75", got)
		}
		left, err := strconv.Atoi(p.line(t))
		if err != nil {
			t.Fatal(err)
		}
		if got := p.status(t); got != 0 {
			t.Errorf("status %d, stderr %q", got, &p.stderr)
		}
		if err := syscall.Kill(left, 0); err != nil {
			t.Fatalf("the process left behind is gone: %v", err)
		}
		if got := startProgram(t, capataz, "heavy", "true").status(t); got != 0 {
			t.Errorf("status %d, want 0: the process left behind holds the turn", got)
		}
	})
	t.Run("Ctrl-C", func(t *testing.T) {
		p := startProgram(t, capataz, "heavy", "sh", "-c", trap, "/never")
		p.line(t)
		syscall.Kill(-p.cmd.Process.Pid, syscall.SIGINT)
		if got := p.status(t); got != 5 {
			t.Errorf("status %d, want 5, what the command answers to Ctrl-C", got)
		}
	})
	t.Run("Ctrl-C reaches the command once", func(t *testing.T) {
		finish := filepath.Join(t.TempDir(), "finish")
		p := startProgram(t, capataz, "heavy", "sh", "-c", trap, finish)
		p.line(t)
		p.cmd.Process.Signal(syscall.SIGINT)
		time.Sleep(200 * time.Millisecond)
		if err := os.WriteFile(finish, nil, 0o644); err != nil {
			t.Fatal(err)
		}
		if got := p.status(t); got != 4 {
			t.Errorf("status %d, want 4: heavy repeated the signal the terminal already gave to all", got)
		}
	})
	t.Run("SIGTERM", func(t *testing.T) {
		p := startProgram(t, capataz, "heavy", "sh", "-c", trap, "/never")
		p.line(t)
		p.cmd.Process.Signal(syscall.SIGTERM)
		if got := p.status(t); got != 6 {
			t.Errorf("status %d, want 6, what the command answers to SIGTERM", got)
		}
	})
}
