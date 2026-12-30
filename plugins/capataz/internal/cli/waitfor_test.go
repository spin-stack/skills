package cli

import (
	"os"
	"path/filepath"
	"strings"
	"syscall"
	"testing"
	"time"
)

func TestWaitForReturnsWhenTheCommandSucceeds(t *testing.T) {
	b := newHeavyBench(t)
	tries := filepath.Join(t.TempDir(), "tries")
	third := `echo x >>"$0"; n=$(wc -l <"$0"); echo try $n; echo to stderr >&2; [ $n -ge 3 ]`
	if code := b.run(t, "wait-for", "sh", "-c", third, tries); code != 0 {
		t.Errorf("status %d, stderr %q", code, &b.stderr)
	}
	if got := strings.Join(strings.Fields(b.stdout.String()), " "); got != "try 3 to stderr" {
		t.Errorf("stdout %q, want the output of the last try", &b.stdout)
	}
	if b.slept != time.Minute {
		t.Errorf("it slept %v, want twice the default of 30s", b.slept)
	}
}

func TestWaitForEndsWhenTheTimeRunsOut(t *testing.T) {
	for _, c := range []struct {
		name           string
		args           []string
		stdout, stderr string
		slept          time.Duration
	}{
		{"defaults", []string{"sh", "-c", "echo no; echo why >&2; exit 1"},
			"no\nwhy\n", "wait_for: not yet after 60 minutes\n", time.Hour},
		{"-i and -t", []string{"-i", "40", "-t2", "sh", "-c", "echo no; exit 1"},
			"no\n", "wait_for: not yet after 2 minutes\n", 2 * time.Minute},
		{"one try", []string{"-t", "0", "false"},
			"\n", "wait_for: not yet after 0 minutes\n", 0},
		{"no such command", []string{"-t", "1", "capataz-no-such-command"},
			"wait_for: exec: \"capataz-no-such-command\": executable file not found in $PATH\n",
			"wait_for: not yet after 1 minutes\n", time.Minute},
	} {
		t.Run(c.name, func(t *testing.T) {
			b := newHeavyBench(t)
			if code := b.run(t, append([]string{"wait-for"}, c.args...)...); code != 2 {
				t.Errorf("status %d, want 2", code)
			}
			if b.stdout.String() != c.stdout || b.stderr.String() != c.stderr {
				t.Errorf("stdout %q and stderr %q, want %q and %q", &b.stdout, &b.stderr, c.stdout, c.stderr)
			}
			if b.slept != c.slept {
				t.Errorf("it slept %v, want %v", b.slept, c.slept)
			}
		})
	}
}

func TestWaitForPrintsTheOutputAsAShellCaptureDoes(t *testing.T) {
	for output, want := range map[string]string{`a\nb\n\n\n`: "a\nb\n", `a`: "a\n", ``: "\n"} {
		b := newHeavyBench(t)
		if code := b.run(t, "wait-for", "printf", output); code != 0 || b.stdout.String() != want {
			t.Errorf("%q: status %d, stdout %q, want 0 and %q", output, code, &b.stdout, want)
		}
	}
}

func TestWaitForGivesTheCommandItsFlags(t *testing.T) {
	b := newHeavyBench(t)
	if code := b.run(t, "wait-for", "-i", "5", "echo", "-i", "x", "-t", "--help"); code != 0 || b.stdout.String() != "-i x -t --help\n" {
		t.Errorf("status %d, stdout %q, stderr %q", code, &b.stdout, &b.stderr)
	}
}

func TestWaitForRefusesWhatItCannotUse(t *testing.T) {
	for _, args := range [][]string{{}, {"-i", "5"}, {"-i", "x", "true"}, {"-i", "-1", "true"}, {"-i", "nan", "true"}, {"-t", "1.5", "true"}, {"-x", "true"}} {
		b := newHeavyBench(t)
		if code := b.run(t, append([]string{"wait-for"}, args...)...); code != Usage || b.stderr.Len() == 0 {
			t.Errorf("%v: status %d, stderr %q, want 64 and a reason", args, code, &b.stderr)
		}
	}
}

func TestWaitForStopsAtASignal(t *testing.T) {
	for sig, want := range map[syscall.Signal]int{syscall.SIGINT: 130, syscall.SIGTERM: 143} {
		b := newHeavyBench(t)
		if code := b.runUntilSignal(t, sig, "wait-for", "false"); code != want {
			t.Errorf("%v between two tries: status %d, want %d", sig, code, want)
		}
	}

	marks := t.TempDir()
	p := startProgram(t, buildCapataz(t), "wait-for", "-t", "0", "sh", "-c",
		`cd "$0"; trap 'echo >stopped; exit 1' TERM; echo >ready
n=0; while [ $((n += 1)) -lt 100 ]; do sleep 0.05; done`, marks)
	for tries := 0; ; tries++ {
		if _, err := os.Stat(filepath.Join(marks, "ready")); err == nil {
			break
		}
		if tries == 200 {
			t.Fatal("the command did not start")
		}
		time.Sleep(25 * time.Millisecond)
	}
	p.cmd.Process.Signal(syscall.SIGTERM)
	if got := p.status(t); got != 143 {
		t.Errorf("SIGTERM in a try: status %d, want 143", got)
	}
	if _, err := os.Stat(filepath.Join(marks, "stopped")); err != nil {
		t.Error("SIGTERM did not reach the command")
	}
}
