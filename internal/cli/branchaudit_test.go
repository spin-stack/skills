package cli

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestBranchAudit(t *testing.T) {
	w := newAuditWorld(t)
	repo := w.clone()
	origin := filepath.Join(filepath.Dir(repo), "origin.git")
	push := func(day, author, branch string) {
		t.Setenv("GIT_COMMITTER_DATE", day+"T12:00:00Z")
		t.Setenv("GIT_AUTHOR_NAME", author)
		w.git(repo, "switch", "-q", "-c", branch, "main")
		w.commit(repo, strings.ReplaceAll(branch, "/", "-")+"-work")
		w.git(repo, "push", "-q", "origin", branch)
	}
	push("2026-03-05", "Zoe", "fix/merged")
	w.git(repo, "switch", "-q", "main")
	w.git(repo, "merge", "-q", "--ff-only", "fix/merged")
	w.git(repo, "push", "-q", "origin", "main")
	push("2026-03-09", "Ana Díaz", "open")
	push("2026-03-08", "Ana Díaz", "squashed")
	push("2026-03-07", "Ana Díaz", "closed")
	push("2026-03-07", "Bea", "alone")
	push("2026-03-10", "Bea", "deleted")
	w.git(repo, "switch", "-q", "-c", "only-local", "main")
	w.commit(repo, "only-local-work")

	// Since the last fetch, origin lost one branch and got another.
	w.git(origin, "branch", "-q", "-D", "deleted")
	w.git(origin, "branch", "-q", "new", "alone")

	w.answer("gh", `[
		{"number": 9, "state": "OPEN", "headRefName": "open"},
		{"number": 8, "state": "MERGED", "headRefName": "squashed"},
		{"number": 7, "state": "CLOSED", "headRefName": "closed"},
		{"number": 2, "state": "MERGED", "headRefName": "closed"}]`)

	stdout, stderr, code := w.run("branch-audit", repo)
	want := strings.Join([]string{
		"LAST\tAUTHOR\tPR\tVERDICT\tBRANCH",
		"2026-03-05\tZoe\t-\tdelete: merged\tfix/merged",
		"2026-03-07\tAna Díaz\t#7 CLOSED\tlook: PR closed, not merged\tclosed",
		"2026-03-07\tBea\t-\tlook: no PR\talone",
		"2026-03-07\tBea\t-\tlook: no PR\tnew",
		"2026-03-08\tAna Díaz\t#8 MERGED\tdelete: merged\tsquashed",
		"2026-03-09\tAna Díaz\t#9 OPEN\tkeep: open PR\topen",
		"",
	}, "\n")
	if stdout != want || stderr != "" || code != 0 {
		t.Errorf("exit %d, stderr %q\ngot:\n%s\nwant:\n%s", code, stderr, stdout, want)
	}

	// Another base is what the verdicts are about, and is not a row itself.
	stdout, _, code = w.run("branch-audit", "-b", "origin/alone", repo)
	if code != 0 || !strings.Contains(stdout, "\tdelete: merged\tnew\n") || strings.Contains(stdout, "\talone\n") {
		t.Errorf("-b origin/alone: exit %d\n%s", code, stdout)
	}
}

func TestBranchAuditWithoutForge(t *testing.T) {
	w := newAuditWorld(t)
	repo := w.clone()
	w.git(repo, "push", "-q", "origin", "main:same")
	stdout, stderr, code := w.run("branch-audit", repo)
	want := "LAST\tAUTHOR\tPR\tVERDICT\tBRANCH\n2026-03-04\tAna Díaz\t-\tdelete: merged\tsame\n"
	if stdout != want || code != 0 {
		t.Errorf("exit %d\ngot:\n%s\nwant:\n%s", code, stdout, want)
	}
	if want := "warning: no pull requests read, the PR column is empty\n"; stderr != want {
		t.Errorf("stderr %q, want %q", stderr, want)
	}
}

// A list that origin did not confirm is not printed.
func TestBranchAuditNeedsTheFetch(t *testing.T) {
	w := newAuditWorld(t)
	repo := w.clone()
	w.git(repo, "remote", "set-url", "origin", filepath.Join(repo, "nowhere"))
	stdout, stderr, code := w.run("branch-audit", repo)
	if stdout != "" || code != 128 || !strings.Contains(stderr, "nowhere") {
		t.Errorf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

// The base is never a branch to delete, however it is named.
func TestBranchAuditLeavesOutItsBase(t *testing.T) {
	w := newAuditWorld(t)
	repo := w.clone()
	w.answer("gh", "[]")
	stdout, _, code := w.run("branch-audit", "-b", "main", repo)
	if want := "LAST\tAUTHOR\tPR\tVERDICT\tBRANCH\n"; stdout != want || code != 0 {
		t.Errorf("exit %d\ngot:\n%s\nwant:\n%s", code, stdout, want)
	}
}
