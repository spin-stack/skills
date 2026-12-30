package cli

import (
	"cmp"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/spf13/cobra"
)

func newWorktreeAudit(env *Env) *cobra.Command {
	var base string
	cmd := &cobra.Command{
		Use:                   "worktree-audit [-b base-ref] [repo]",
		DisableFlagsInUseLine: true,
		Short:                 "What each git worktree holds and whether it looks safe to remove",
		Long: `What each git worktree holds and whether it looks safe to remove. It deletes nothing.

UNSAVED counts changed tracked files and untracked files. ELSEWHERE says whether the head commit is
on some remote branch. USED is the day of the newest Claude Code transcript that names the path.
Needs git, and gh for the PR column.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return worktreeAudit(cmd.Context(), env, base, args)
		},
	}
	cmd.Flags().StringVarP(&base, "base", "b", "", "the ref to compare with (default origin/HEAD, or origin/main)")
	return cmd
}

// worktreeRow is a line of the table. Its zero columns are those of a worktree whose folder is gone.
type worktreeRow struct {
	size, unsaved, elsewhere, merged, pr, used, verdict, path string

	complaints string // what git wrote to its standard error
}

func (r worktreeRow) String() string {
	columns := []string{r.size, r.unsaved, r.elsewhere, r.merged, r.pr, r.used, r.verdict, r.path}
	return strings.Join(columns, "\t")
}

func worktreeAudit(ctx context.Context, env *Env, base string, args []string) error {
	if err := enterRepo(args); err != nil {
		return err
	}
	paths, err := worktreePaths(ctx, env)
	if err != nil {
		return err
	}
	main, paths := paths[0], paths[1:]
	if base, err = auditBase(ctx, env, base); err != nil {
		return err
	}
	prs := auditPRs(ctx, env)

	rows := make([]worktreeRow, len(paths))
	inParallel(ctx, 4, len(paths), func(i int) { rows[i] = auditWorktree(ctx, env, paths[i], base, prs) })
	present := slices.DeleteFunc(slices.Clone(paths), func(path string) bool { return !isFolder(path) })
	used := lastUsed(ctx, filepath.Join(projectsFolder(env), projectName(main)), present)
	if err := stoppedBySignal(ctx); err != nil {
		return err
	}
	for i, row := range rows {
		if day, ok := used[row.path]; ok {
			rows[i].used = day
		}
	}
	slices.SortFunc(rows, func(a, b worktreeRow) int {
		return cmp.Or(cmp.Compare(duBytes(b.size), duBytes(a.size)), cmp.Compare(b.String(), a.String()))
	})

	fmt.Fprintln(env.Stdout, "SIZE\tUNSAVED\tELSEWHERE\tMERGED\tPR\tUSED\tVERDICT\tWORKTREE")
	for _, row := range rows {
		fmt.Fprint(env.Stderr, row.complaints)
		fmt.Fprintln(env.Stdout, row)
	}
	return nil
}

func auditWorktree(ctx context.Context, env *Env, path, base string, prs map[string]auditPR) worktreeRow {
	if !isFolder(path) {
		return worktreeRow{"-", "-", "-", "-", "-", "-", "gone: git worktree prune", path, ""}
	}
	row := worktreeRow{path: path, used: "-"}
	git := func(args ...string) string {
		out, err := gitText(ctx, env, args...)
		row.complaints += complaint(err)
		return out
	}
	// du fails when it cannot read one file, and still prints the size of the rest.
	du, _ := env.Run(ctx, "du", "-sh", path)
	size, _, _ := strings.Cut(string(du), "\t")
	row.size = strings.TrimSpace(size)

	head := git("-C", path, "rev-parse", "HEAD")
	pr := prs[git("-C", path, "branch", "--show-current")]
	row.pr = pr.String()

	changed, untracked := 0, 0
	status, statusErr := gitText(ctx, env, "-C", path, "status", "--porcelain")
	row.complaints += complaint(statusErr)
	for line := range strings.Lines(status) {
		if strings.HasPrefix(line, "??") {
			untracked++
		} else {
			changed++
		}
	}
	row.unsaved = fmt.Sprintf("%d+%d", changed, untracked)
	if statusErr != nil {
		// Nothing is known about its files, so nothing says it may go.
		row.unsaved = "?"
	}

	remotes, _ := gitText(ctx, env, "branch", "-r", "--contains", head)
	_, err := gitText(ctx, env, "merge-base", "--is-ancestor", head, base)
	row.complaints += complaint(err)
	elsewhere, merged := remotes != "", err == nil
	row.elsewhere, row.merged = yesNo(elsewhere), yesNo(merged)

	switch {
	case statusErr != nil:
		row.verdict = "keep: git status failed here"
	case changed+untracked > 0:
		row.verdict = "keep: unsaved files"
	case pr.State == "OPEN":
		row.verdict = "keep: open PR"
	case merged || pr.State == "MERGED":
		row.verdict = "merged: check nobody uses it"
	case !elsewhere:
		row.verdict = "keep: commits only here"
	default:
		row.verdict = "look: not merged"
	}
	return row
}

func isFolder(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

func yesNo(b bool) string {
	if b {
		return "yes"
	}
	return "no"
}

// duBytes is the number behind a size that du -h wrote, which may have a decimal comma. What is not
// a size is 0.
func duBytes(size string) float64 {
	const units = "BKMGTPE"
	n, _ := strconv.ParseFloat(strings.Replace(strings.TrimRight(size, units), ",", ".", 1), 64)
	if size != "" {
		for range strings.IndexByte(units, size[len(size)-1]) {
			n *= 1024
		}
	}
	return n
}
