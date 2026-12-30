package cli

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/spf13/cobra"
)

func newBranchAudit(env *Env) *cobra.Command {
	var base string
	cmd := &cobra.Command{
		Use:                   "branch-audit [-b base-ref] [repo]",
		DisableFlagsInUseLine: true,
		Short:                 "What each branch of origin holds and whether it looks safe to delete",
		Long: `What each branch of origin holds and whether it looks safe to delete. It deletes nothing, and
fetches origin first so that the list is current. Needs git, and gh for the PR column.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return branchAudit(cmd.Context(), env, base, args)
		},
	}
	cmd.Flags().StringVarP(&base, "base", "b", "", "the ref to compare with (default origin/HEAD, or origin/main)")
	return cmd
}

// branchVerdict reads a branch of origin and its pull request.
func branchVerdict(ctx context.Context, env *Env, ref, base string, pr auditPR) string {
	if pr.State == "OPEN" {
		return "keep: open PR"
	}
	_, err := gitText(ctx, env, "merge-base", "--is-ancestor", ref, base)
	fmt.Fprint(env.Stderr, complaint(err))
	switch {
	case err == nil || pr.State == "MERGED":
		return "delete: merged"
	case pr.State == "CLOSED":
		return "look: PR closed, not merged"
	default:
		return "look: no PR"
	}
}

func branchAudit(ctx context.Context, env *Env, base string, args []string) error {
	if err := enterRepo(args); err != nil {
		return err
	}
	if _, err := gitText(ctx, env, "fetch", "--prune", "--quiet", "origin"); err != nil {
		return exitWith(err)
	}
	base, err := auditBase(ctx, env, base)
	if err != nil {
		return err
	}
	prs := auditPRs(ctx, env)
	refs, err := gitText(ctx, env, "for-each-ref", "refs/remotes/origin",
		"--format=%(refname:short)%09%(committerdate:short)%09%(authorname)")
	if err != nil {
		return exitWith(err)
	}

	var rows []string
	for line := range strings.Lines(refs) {
		ref, rest, _ := strings.Cut(strings.TrimSuffix(line, "\n"), "\t")
		if ref == "origin" || ref == "origin/HEAD" || ref == base || ref == "origin/"+base {
			continue
		}
		branch := strings.TrimPrefix(ref, "origin/")
		pr := prs[branch]
		rows = append(rows, strings.Join([]string{rest, pr.String(), branchVerdict(ctx, env, ref, base, pr), branch}, "\t"))
	}
	if err := stoppedBySignal(ctx); err != nil {
		return err
	}
	slices.Sort(rows)
	fmt.Fprintln(env.Stdout, "LAST\tAUTHOR\tPR\tVERDICT\tBRANCH")
	for _, row := range rows {
		fmt.Fprintln(env.Stdout, row)
	}
	return nil
}
