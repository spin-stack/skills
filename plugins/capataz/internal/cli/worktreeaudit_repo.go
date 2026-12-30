package cli

// What the audits and the preflight share about a repository.

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"strings"
)

// enterRepo makes the repository in a command's arguments the current folder. gh has no option for
// the folder it works on, so the process moves there, as the user would.
func enterRepo(args []string) error {
	if len(args) == 0 || args[0] == "" {
		return nil
	}
	if err := os.Chdir(args[0]); err != nil {
		return &Exit{Code: 1, Text: err.Error()}
	}
	return nil
}

// gitText is what git printed, without the last newline. It is not empty for every failure.
func gitText(ctx context.Context, env *Env, args ...string) (string, error) {
	out, err := env.Run(ctx, "git", args...)
	return strings.TrimRight(string(out), "\n"), err
}

// complaint is what a failed program wrote to its standard error.
func complaint(err error) string {
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return string(exit.Stderr)
	}
	if err != nil {
		return err.Error() + "\n"
	}
	return ""
}

// exitWith ends the command as the program that failed did.
func exitWith(err error) error {
	code := 1
	var exit *exec.ExitError
	if errors.As(err, &exit) && exit.ExitCode() > 0 {
		code = exit.ExitCode()
	}
	return &Exit{Code: code, Text: strings.TrimRight(complaint(err), "\n")}
}

// stoppedBySignal is the end of a command that a signal stopped, or nil.
func stoppedBySignal(ctx context.Context) error {
	if ctx.Err() == nil {
		return nil
	}
	return &Exit{Code: 130, Text: "interrupted"}
}

// worktreePaths lists the folders of a repository's worktrees, the main checkout first.
func worktreePaths(ctx context.Context, env *Env) ([]string, error) {
	list, err := gitText(ctx, env, "worktree", "list", "--porcelain")
	if err != nil {
		return nil, exitWith(err)
	}
	var paths []string
	for line := range strings.Lines(list) {
		if path, ok := strings.CutPrefix(line, "worktree "); ok {
			paths = append(paths, strings.TrimSuffix(path, "\n"))
		}
	}
	return paths, nil
}

// auditBase is the ref an audit compares with: the one named, or origin/HEAD, or origin/main.
func auditBase(ctx context.Context, env *Env, named string) (string, error) {
	base := named
	if base == "" {
		var err error
		if base, err = gitText(ctx, env, "symbolic-ref", "--short", "refs/remotes/origin/HEAD"); err != nil {
			base = "origin/main"
		}
	}
	if _, err := gitText(ctx, env, "rev-parse", "--verify", "--quiet", base+"^{commit}"); err != nil {
		return "", &Exit{Code: 1, Text: fmt.Sprintf("no such base: %s (use -b)", base)}
	}
	return base, nil
}

// auditPR is a pull request as gh lists it. The zero value is a branch without one.
type auditPR struct {
	Number int    `json:"number"`
	State  string `json:"state"`
	Branch string `json:"headRefName"`
}

func (p auditPR) String() string {
	if p == (auditPR{}) {
		return "-"
	}
	return fmt.Sprintf("#%d %s", p.Number, p.State)
}

// auditPRs is the newest pull request of each branch. Without the forge there are none, and it says so.
func auditPRs(ctx context.Context, env *Env) map[string]auditPR {
	out, _ := env.Run(ctx, "gh", "pr", "list", "--state", "all", "--limit", "1000", "--json", "number,state,headRefName")
	var listed []auditPR
	if json.Unmarshal(out, &listed) != nil {
		fmt.Fprintln(env.Stderr, "warning: no pull requests read, the PR column is empty")
	}
	newest := map[string]auditPR{}
	for _, pr := range listed {
		if _, ok := newest[pr.Branch]; !ok {
			newest[pr.Branch] = pr
		}
	}
	return newest
}
