package cli

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// tmpBench runs a command line on a machine where the named folders are memory.
func tmpBench(t *testing.T, stdin string, vars map[string]string, memory ...string) (stdout, stderr string, code int) {
	t.Helper()
	var out, complaints bytes.Buffer
	env := System()
	env.Stdin, env.Stdout, env.Stderr = strings.NewReader(stdin), &out, &complaints
	env.Getenv = func(key string) string { return vars[key] }
	env.OnMemory = func(path string) bool {
		for _, m := range memory {
			if path == m {
				return true
			}
		}
		return false
	}
	args := strings.Fields(vars["ARGS"])
	code = Main(context.Background(), env, args)
	return out.String(), complaints.String(), code
}

func TestTmpIsTheFolderInUseWhenItIsOnDisk(t *testing.T) {
	out, _, code := tmpBench(t, "", map[string]string{"ARGS": "tmp", "TMPDIR": "/somewhere"}, "/tmp")
	if out != "/somewhere\n" || code != 0 {
		t.Errorf("got %q, status %d", out, code)
	}
}

func TestTmpLeavesMemoryForDisk(t *testing.T) {
	if !isFolder("/var/tmp") {
		t.Skip("no /var/tmp here")
	}
	want := fmt.Sprintf("/var/tmp/capataz-%d", os.Getuid())
	for name, vars := range map[string]map[string]string{
		"no TMPDIR":        {"ARGS": "tmp"},
		"TMPDIR in memory": {"ARGS": "tmp", "TMPDIR": "/dev/shm"},
	} {
		out, _, code := tmpBench(t, "", vars, "/tmp", "/dev/shm")
		if out != want+"\n" || code != 0 || !isFolder(want) {
			t.Errorf("%s: got %q, status %d", name, out, code)
		}
	}
}

func TestTmpFallsBackToTheCacheWhenVarTmpIsMemoryToo(t *testing.T) {
	cache := t.TempDir()
	out, _, code := tmpBench(t, "", map[string]string{"ARGS": "tmp", "XDG_CACHE_HOME": cache}, "/tmp", "/var/tmp")
	want := filepath.Join(cache, fmt.Sprintf("capataz-%d", os.Getuid()))
	if out != want+"\n" || code != 0 || !isFolder(want) {
		t.Errorf("got %q, status %d", out, code)
	}
}

func TestGuard(t *testing.T) {
	bash := func(command string) string {
		return fmt.Sprintf(`{"tool_name":"Bash","tool_input":{"command":%q}}`, command)
	}
	file := func(path string) string {
		return fmt.Sprintf(`{"tool_name":"Write","tool_input":{"file_path":%q,"content":"x"}}`, path)
	}
	cases := []struct {
		name, call string
		refused    bool
	}{
		{"a file under /tmp", file("/tmp/out.json"), true},
		{"a file that climbs back into /tmp", file("/var/../tmp/x"), true},
		{"a file under /var/tmp", file("/var/tmp/x"), false},
		{"a file whose name ends in tmp", file("/home/u/project/tmp/x"), false},
		{"a notebook under /tmp", `{"tool_input":{"notebook_path":"/tmp/n.ipynb"}}`, true},
		{"a redirect", bash("go test ./... > /tmp/test.log 2>&1"), true},
		{"a clone", bash("git clone https://example.com/r /tmp/r"), true},
		{"a folder made there", bash("cd /x && mkdir -p /tmp/work"), true},
		{"a change of folder", bash("cd /tmp && tar xf a.tgz"), true},
		{"a copy by a variable", bash("OUT=/tmp/o cp a b"), true},
		{"a look that writes through a redirect", bash("cat /etc/hosts > /tmp/hosts"), true},
		{"a look", bash("ls -la /tmp | head"), false},
		{"a clean-up", bash("sudo rm -rf /tmp/old && df -h /tmp"), false},
		{"/var/tmp", bash("mkdir -p /var/tmp/work && cd /var/tmp/work"), false},
		{"a name that ends in tmp", bash("mkdir build/tmp && touch ./tmp/x"), false},
		{"mktemp with no folder set", bash("d=$(mktemp -d)"), true},
		{"nothing about it", bash("go build ./..."), false},
		{"a call it cannot read", "not json", false},
	}
	for _, c := range cases {
		_, stderr, code := tmpBench(t, c.call, map[string]string{"ARGS": "guard"}, "/tmp")
		if c.refused && (code != 2 || !strings.Contains(stderr, "/tmp is memory") || !strings.Contains(stderr, "capataz-")) {
			t.Errorf("%s: status %d, said %q, want it refused with the folder to use", c.name, code, stderr)
		}
		if !c.refused && (code != 0 || stderr != "") {
			t.Errorf("%s: status %d, said %q, want it allowed", c.name, code, stderr)
		}
	}
}

func TestGuardAllowsMktempWhenTheFolderInUseIsOnDisk(t *testing.T) {
	call := `{"tool_input":{"command":"d=$(mktemp -d)"}}`
	if _, stderr, code := tmpBench(t, call, map[string]string{"ARGS": "guard", "TMPDIR": "/var/tmp"}, "/tmp"); code != 0 {
		t.Errorf("status %d, said %q", code, stderr)
	}
}

func TestGuardAllowsEverythingWhereTmpIsOnDisk(t *testing.T) {
	call := `{"tool_input":{"command":"echo x > /tmp/x","file_path":"/tmp/x"}}`
	if _, stderr, code := tmpBench(t, call, map[string]string{"ARGS": "guard"}); code != 0 || stderr != "" {
		t.Errorf("status %d, said %q", code, stderr)
	}
}

func TestHeavyMovesTemporaryFilesOffMemory(t *testing.T) {
	if !isFolder("/var/tmp") {
		t.Skip("no /var/tmp here")
	}
	b := newHeavyBench(t)
	b.env.OnMemory = func(path string) bool { return path == "/tmp" }
	real := b.env.Getenv
	b.env.Getenv = func(key string) string {
		if key == "TMPDIR" {
			return ""
		}
		return real(key)
	}
	want := fmt.Sprintf("/var/tmp/capataz-%d", os.Getuid())
	if code := b.run(t, "heavy", "sh", "-c", `test "$TMPDIR" = `+want); code != 0 {
		t.Errorf("the command did not get TMPDIR=%s: status %d, said %q", want, code, &b.stderr)
	}
	if !strings.Contains(b.stderr.String(), "heavy: /tmp is memory, temporary files go to "+want) {
		t.Errorf("said %q", &b.stderr)
	}
}
