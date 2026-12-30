package cli

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"slices"
	"strings"
	"testing"
	"time"
)

// auditWorld is a machine for the audits, the preflight and the usage report: a home of its own,
// real git repositories, and answers for every other program. A program without an answer is not
// installed.
type auditWorld struct {
	t       *testing.T
	home    string
	env     map[string]string
	answers map[string]func(args []string) (string, error)
}

func newAuditWorld(t *testing.T) *auditWorld {
	t.Helper()
	t.Chdir(t.TempDir()) // a command moves to its repository
	// Under a git hook or git rebase --exec, GIT_DIR makes every git call act on that repository,
	// whatever its folder is.
	for _, setting := range os.Environ() {
		if key, _, _ := strings.Cut(setting, "="); strings.HasPrefix(key, "GIT_") {
			t.Setenv(key, "") // so that it comes back after the test
			os.Unsetenv(key)
		}
	}
	for key, value := range map[string]string{
		"GIT_CONFIG_GLOBAL": os.DevNull, "GIT_CONFIG_NOSYSTEM": "1",
		"GIT_AUTHOR_NAME": "Ana Díaz", "GIT_AUTHOR_EMAIL": "ana@example.com",
		"GIT_COMMITTER_NAME": "Ana Díaz", "GIT_COMMITTER_EMAIL": "ana@example.com",
		"GIT_AUTHOR_DATE": "2026-03-04T12:00:00Z", "GIT_COMMITTER_DATE": "2026-03-04T12:00:00Z",
	} {
		t.Setenv(key, value)
	}
	home := auditTemp(t)
	return &auditWorld{
		t: t, home: home, env: map[string]string{"HOME": home},
		answers: map[string]func([]string) (string, error){},
	}
}

// auditTemp is a temporary folder by the path git gives it.
func auditTemp(t *testing.T) string {
	t.Helper()
	dir, err := filepath.EvalSymlinks(t.TempDir())
	if err != nil {
		t.Fatal(err)
	}
	return dir
}

// answer makes a program print something, whatever its arguments are.
func (w *auditWorld) answer(program, out string) {
	w.answers[program] = func([]string) (string, error) { return out, nil }
}

// run runs a command line and returns what it printed and its exit status.
func (w *auditWorld) run(args ...string) (stdout, stderr string, code int) {
	w.t.Helper()
	var out, complaints bytes.Buffer
	env := System()
	real := env.Run
	env.Run = func(ctx context.Context, name string, args ...string) ([]byte, error) {
		if answer, ok := w.answers[name]; ok {
			text, err := answer(args)
			return []byte(text), err
		}
		if name == "git" {
			return real(ctx, name, args...)
		}
		return nil, &exec.Error{Name: name, Err: exec.ErrNotFound}
	}
	env.Getenv = func(key string) string { return w.env[key] }
	env.Stdout, env.Stderr = &out, &complaints
	code = Main(w.t.Context(), env, args)
	return out.String(), complaints.String(), code
}

func (w *auditWorld) git(dir string, args ...string) {
	w.t.Helper()
	if out, err := exec.Command("git", append([]string{"-C", dir}, args...)...).CombinedOutput(); err != nil {
		w.t.Fatalf("git %q: %v\n%s", args, err, out)
	}
}

func (w *auditWorld) write(path, text string) {
	w.t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		w.t.Fatal(err)
	}
	if err := os.WriteFile(path, []byte(text), 0o644); err != nil {
		w.t.Fatal(err)
	}
}

// writeAt writes a file that was last changed at a time.
func (w *auditWorld) writeAt(at time.Time, path, text string) {
	w.t.Helper()
	w.write(path, text)
	if err := os.Chtimes(path, at, at); err != nil {
		w.t.Fatal(err)
	}
}

// commit adds a file named after its text to a checkout.
func (w *auditWorld) commit(dir, name string) {
	w.t.Helper()
	w.write(filepath.Join(dir, name), name)
	w.git(dir, "add", name)
	w.git(dir, "commit", "-qm", name)
}

// clone makes an origin with one commit on main, and returns the path of a clone of it. The origin
// is beside the clone.
func (w *auditWorld) clone() string {
	w.t.Helper()
	dir := auditTemp(w.t)
	w.git(dir, "init", "-q", "--bare", "-b", "main", "origin.git")
	w.git(dir, "init", "-q", "-b", "main", "repo")
	repo := filepath.Join(dir, "repo")
	w.git(repo, "remote", "add", "origin", filepath.Join(dir, "origin.git"))
	w.commit(repo, "first")
	w.git(repo, "push", "-q", "-u", "origin", "main")
	w.git(repo, "remote", "set-head", "origin", "main")
	return repo
}

// failed is the error of a program that ended with a status and wrote text to its standard error.
func failed(t *testing.T, text string) error {
	t.Helper()
	_, err := exec.Command("sh", "-c", `printf %s "$1" >&2; exit 1`, "sh", text).Output()
	var exit *exec.ExitError
	if !errors.As(err, &exit) {
		t.Fatalf("no exit error: %v", err)
	}
	return err
}

func TestWorktreeAudit(t *testing.T) {
	w := newAuditWorld(t)
	repo := w.clone()
	at := func(name string) string { return filepath.Join(filepath.Dir(repo), name) }
	add := func(name string) string {
		w.git(repo, "worktree", "add", "-q", "-b", strings.ReplaceAll(name, " ", "-"), at(name))
		return at(name)
	}

	add("clean")
	add("unsaved")
	w.write(at("unsaved/first"), "changed")
	w.write(at("unsaved/new1"), "")
	w.write(at("unsaved/new2"), "")
	w.commit(add("local"), "local-work")
	for _, name := range []string{"pushed", "open", "squashed"} {
		w.commit(add(name), name+"-work")
		w.git(at(name), "push", "-q", "origin", name)
	}
	add("with space")
	add("gone")
	if err := os.RemoveAll(at("gone")); err != nil {
		t.Fatal(err)
	}
	w.git(repo, "worktree", "add", "-q", "--detach", at("detached"))

	w.answer("gh", `[
		{"number": 9, "state": "OPEN", "headRefName": "open"},
		{"number": 8, "state": "MERGED", "headRefName": "squashed"},
		{"number": 3, "state": "CLOSED", "headRefName": "squashed"}]`)
	sizes := map[string]string{
		"clean": "900K", "unsaved": "1.5G", "local": "20M", "pushed": "3.0M", "open": "2,5M",
		"squashed": "16K", "with space": "1023", "detached": "12K",
	}
	w.answers["du"] = func(args []string) (string, error) {
		path := args[len(args)-1]
		return sizes[filepath.Base(path)] + "\t" + path + "\n", failed(t, "du: cannot read one file")
	}

	chats := filepath.Join(w.home, ".claude", "projects", projectName(repo))
	day := func(d int) time.Time { return time.Date(2026, 5, d, 12, 0, 0, 0, time.Local) }
	w.writeAt(day(1), filepath.Join(chats, "old.jsonl"), `{"cwd":"`+at("open")+`"}`+"\n"+`{"cwd":"`+at("clean")+`"}`)
	w.writeAt(day(2), filepath.Join(chats, "s", "subagents", "agent.jsonl"), "{}\n"+`{"file":"`+at("open")+`/open-work"}`)
	w.writeAt(day(3), filepath.Join(chats, "near.jsonl"), `{"cwd":"`+at("clean")+`-too"}`)
	w.writeAt(day(4), filepath.Join(chats, "notes.txt"), `{"cwd":"`+at("clean")+`"}`)

	stdout, stderr, code := w.run("worktree-audit", repo)
	want := strings.Join([]string{
		"SIZE\tUNSAVED\tELSEWHERE\tMERGED\tPR\tUSED\tVERDICT\tWORKTREE",
		"1.5G\t1+2\tyes\tyes\t-\t-\tkeep: unsaved files\t" + at("unsaved"),
		"20M\t0+0\tno\tno\t-\t-\tkeep: commits only here\t" + at("local"),
		"3.0M\t0+0\tyes\tno\t-\t-\tlook: not merged\t" + at("pushed"),
		"2,5M\t0+0\tyes\tno\t#9 OPEN\t2026-05-02\tkeep: open PR\t" + at("open"),
		"900K\t0+0\tyes\tyes\t-\t2026-05-01\tmerged: check nobody uses it\t" + at("clean"),
		"16K\t0+0\tyes\tno\t#8 MERGED\t-\tmerged: check nobody uses it\t" + at("squashed"),
		"12K\t0+0\tyes\tyes\t-\t-\tmerged: check nobody uses it\t" + at("detached"),
		"1023\t0+0\tyes\tyes\t-\t-\tmerged: check nobody uses it\t" + at("with space"),
		"-\t-\t-\t-\t-\t-\tgone: git worktree prune\t" + at("gone"),
		"",
	}, "\n")
	if stdout != want || stderr != "" || code != 0 {
		t.Errorf("exit %d, stderr %q\ngot:\n%s\nwant:\n%s", code, stderr, stdout, want)
	}

	// Against the branch it holds, nothing of the worktree is missing.
	stdout, _, code = w.run("worktree-audit", "-b", "local", repo)
	row := "20M\t0+0\tno\tyes\t-\t-\tmerged: check nobody uses it\t" + at("local")
	if !slices.Contains(strings.Split(stdout, "\n"), row) || code != 0 {
		t.Errorf("-b local: exit %d, no row %q in:\n%s", code, row, stdout)
	}
}

func TestWorktreeAuditWithoutForgeOrTranscripts(t *testing.T) {
	w := newAuditWorld(t)
	repo := w.clone()
	tree := filepath.Join(filepath.Dir(repo), "tree")
	w.git(repo, "worktree", "add", "-q", tree)
	w.git(repo, "remote", "set-head", "origin", "--delete") // the base falls back to origin/main
	w.answer("du", "4.0K\t"+tree+"\n")
	t.Chdir(repo)

	stdout, stderr, code := w.run("worktree-audit")
	want := "SIZE\tUNSAVED\tELSEWHERE\tMERGED\tPR\tUSED\tVERDICT\tWORKTREE\n" +
		"4.0K\t0+0\tyes\tyes\t-\t-\tmerged: check nobody uses it\t" + tree + "\n"
	if stdout != want || code != 0 {
		t.Errorf("exit %d\ngot:\n%s\nwant:\n%s", code, stdout, want)
	}
	if want := "warning: no pull requests read, the PR column is empty\n"; stderr != want {
		t.Errorf("stderr %q, want %q", stderr, want)
	}
}

func TestAuditsRefuse(t *testing.T) {
	w := newAuditWorld(t)
	repo, plain := w.clone(), auditTemp(t)
	for _, command := range []string{"worktree-audit", "branch-audit"} {
		for _, c := range []struct {
			name   string
			args   []string
			code   int
			stderr string
		}{
			{"a base that is not there", []string{"-b", "nope", repo}, 1, "no such base: nope (use -b)"},
			{"a folder that is not a repository", []string{plain}, 128, "not a git repository"},
			{"a folder that is not there", []string{filepath.Join(plain, "nope")}, 1, "no such file"},
			{"an option it does not have", []string{"-x"}, Usage, "-x"},
		} {
			stdout, stderr, code := w.run(append([]string{command}, c.args...)...)
			if stdout != "" || code != c.code || !strings.Contains(stderr, c.stderr) {
				t.Errorf("%s, %s: exit %d (want %d), stdout %q, stderr %q", command, c.name, code, c.code, stdout, stderr)
			}
		}
	}
}

func TestProjectName(t *testing.T) {
	for path, want := range map[string]string{
		"/home/ana/my.repo_2": "-home-ana-my-repo-2",
		"/home/ana/año":       "-home-ana-a-o",
	} {
		if got := projectName(path); got != want {
			t.Errorf("projectName(%q) = %q, want %q", path, got, want)
		}
	}
}

// A worktree that git cannot read may hold anything: the table must not say it can go.
func TestWorktreeAuditKeepsWhatItCannotRead(t *testing.T) {
	w := newAuditWorld(t)
	repo := w.clone()
	tree := filepath.Join(filepath.Dir(repo), "tree")
	w.git(repo, "worktree", "add", "-q", tree)
	if err := os.WriteFile(filepath.Join(repo, ".git", "worktrees", "tree", "index"), []byte("broken"), 0o644); err != nil {
		t.Fatal(err)
	}
	w.answer("du", "4.0K\t"+tree+"\n")
	w.answer("gh", "[]")

	stdout, _, code := w.run("worktree-audit", repo)
	want := "SIZE\tUNSAVED\tELSEWHERE\tMERGED\tPR\tUSED\tVERDICT\tWORKTREE\n" +
		"4.0K\t?\tyes\tyes\t-\t-\tkeep: git status failed here\t" + tree + "\n"
	if stdout != want || code != 0 {
		t.Errorf("exit %d\ngot:\n%s\nwant:\n%s", code, stdout, want)
	}
}
