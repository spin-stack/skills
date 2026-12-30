// Package launcher tests the shell file that downloads and starts the program.
package launcher

import (
	"crypto/sha256"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

const program = "#!/bin/sh\necho ran \"$@\"\n"

// skill makes a copy of the launcher with sums of its own, and a curl that serves served.
func skill(t *testing.T, sum, served string) (launcher string, env []string) {
	t.Helper()
	dir := t.TempDir()
	src, err := os.ReadFile("../../plugins/capataz/skills/partieron/scripts/capataz")
	if err != nil {
		t.Fatal(err)
	}
	launcher = filepath.Join(dir, "capataz")
	name := fmt.Sprintf("capataz_%s_%s", runtime.GOOS, runtime.GOARCH)
	write(t, launcher, string(src))
	write(t, filepath.Join(dir, "capataz.sums"), fmt.Sprintf("# capataz 9.9.9\n%s  %s\n", sum, name))
	write(t, filepath.Join(dir, "served"), served)
	// The fake curl records its call and copies the served file to the path after -o.
	write(t, filepath.Join(dir, "bin", "curl"), `#!/bin/sh
echo "$@" >> "$FAKE/calls"
[ -s "$FAKE/served" ] || exit 22
while [ "$1" != -o ]; do shift; done
cp "$FAKE/served" "$2"
`)
	env = append(os.Environ(),
		"FAKE="+dir,
		"PATH="+filepath.Join(dir, "bin")+string(os.PathListSeparator)+os.Getenv("PATH"),
		"XDG_CACHE_HOME="+filepath.Join(dir, "cache"),
		"CAPATAZ_BIN=",
	)
	return launcher, env
}

func write(t *testing.T, path, text string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o755); err != nil {
		t.Fatal(err)
	}
}

func run(launcher string, env []string, args ...string) (string, int) {
	cmd := exec.Command(launcher, args...)
	cmd.Env = env
	out, err := cmd.CombinedOutput()
	code := 0
	if err != nil {
		code = cmd.ProcessState.ExitCode()
	}
	return string(out), code
}

func calls(t *testing.T, launcher string) string {
	t.Helper()
	text, _ := os.ReadFile(filepath.Join(filepath.Dir(launcher), "calls"))
	return string(text)
}

func sum(text string) string { return fmt.Sprintf("%x", sha256.Sum256([]byte(text))) }

func TestDownloadsOnceAndRuns(t *testing.T) {
	launcher, env := skill(t, sum(program), program)
	for range 2 {
		out, code := run(launcher, env, "heavy", "-x", "a b")
		if out != "ran heavy -x a b\n" || code != 0 {
			t.Fatalf("got %q, status %d", out, code)
		}
	}
	got := calls(t, launcher)
	want := "releases/download/capataz-v9.9.9/capataz_" + runtime.GOOS + "_" + runtime.GOARCH
	if strings.Count(got, "\n") != 1 || !strings.Contains(got, want) {
		t.Fatalf("curl was called with %q, wanted one call for %s", got, want)
	}
}

func TestRefusesAProgramThatIsNotTheOneBuilt(t *testing.T) {
	launcher, env := skill(t, sum(program), "#!/bin/sh\necho stolen\n")
	out, code := run(launcher, env, "heavy")
	if code != 69 || strings.Contains(out, "stolen") || !strings.Contains(out, "not run") {
		t.Fatalf("got %q, status %d", out, code)
	}
	// Nothing is kept: the next call asks again and does not run what failed the check.
	if out, code = run(launcher, env, "heavy"); code != 69 || strings.Contains(out, "stolen") {
		t.Fatalf("second call got %q, status %d", out, code)
	}
}

func TestSaysWhenItCannotDownload(t *testing.T) {
	launcher, env := skill(t, sum(program), "")
	out, code := run(launcher, env, "heavy")
	if code != 69 || !strings.Contains(out, "could not download https://github.com/spin-stack/skills/releases/download/capataz-v9.9.9/") {
		t.Fatalf("got %q, status %d", out, code)
	}
}

func TestRunsTheProgramItIsToldTo(t *testing.T) {
	launcher, env := skill(t, sum(program), "")
	other := filepath.Join(filepath.Dir(launcher), "other")
	write(t, other, "#!/bin/sh\necho other \"$@\"; exit 7\n")
	out, code := run(launcher, append(env, "CAPATAZ_BIN="+other), "x")
	if out != "other x\n" || code != 7 {
		t.Fatalf("got %q, status %d", out, code)
	}
}
