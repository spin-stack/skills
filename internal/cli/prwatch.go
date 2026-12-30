package cli

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os/exec"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

const watchHelp = `Prints a line each time a pull request changes, and returns when the first one needs its owner:
  0   one is GREEN, or every one is MERGED
  1   one is FAILED (a cancelled check counts), CONFLICT, BEHIND, CLOSED or CHANGES REQUESTED
  2   the time ran out, or --once and some still wait or could not be read
  3   gh failed five times in a row
  64  the call was not understood
Act on it, then start this again with the ones that remain. Leave out a pull request that is being
fixed: while it is red every call returns at once, and nobody watches the others.

With auto-merge armed, a green pull request waits for MERGED. One with no checks for two minutes is
green. GitHub says BEHIND only where the base requires an up-to-date branch. Needs gh.`

func newPRWatch(env *Env) *cobra.Command {
	w := &prWatch{env: env, last: map[string]watchState{}, checked: map[string]int64{}}
	cmd := &cobra.Command{
		Use:   "pr-watch [number]...",
		Short: "Wait until a pull request or a branch needs its owner",
		Long:  watchHelp,
		RunE: func(cmd *cobra.Command, args []string) error {
			if !w.mine && strings.Join(args, "")+strings.Join(w.branches, "") == "" {
				return watchUsage(cmd, errors.New("nothing to watch"))
			}
			w.prs = args
			return w.run(cmd.Context())
		},
	}
	cmd.SetFlagErrorFunc(watchUsage)
	flags := cmd.Flags()
	flags.StringVarP(&w.repo, "repo", "R", "", "the repository, as `owner/repo`, when it is not the one of this folder")
	flags.UintVarP(&w.seconds, "interval", "i", 45, "`seconds` between two rounds")
	flags.UintVarP(&w.minutes, "time", "t", 120, "`minutes` until the time runs out")
	flags.BoolVar(&w.once, "once", false, "look one time and return")
	flags.BoolVar(&w.mine, "mine", false, `your open pull requests, read again on each round. It cannot leave
one out: pass the numbers while one is being fixed`)
	flags.StringArrayVar(&w.branches, "branch", nil, "the newest run of each workflow on the branch of this `name`, scheduled\n"+
		`ones too, among its last 300 runs. A red one returns 1, except a run
started by hand that somebody cancelled. A branch that passes is watched
until the time ends. Repeat it for more branches`)
	return cmd
}

func watchUsage(cmd *cobra.Command, err error) error {
	return &Exit{Code: Usage, Text: fmt.Sprintf("%v\n%s\n\n%s", err, cmd.Long, cmd.UsageString())}
}

// watchNeed is what a pull request or a branch asks of its owner.
type watchNeed int

const (
	watchWaits   watchNeed = iota // nothing yet: it still changes by itself
	watchSettled                  // nothing: merged, or a branch that passes
	watchGreen
	watchRed
)

type watchState struct {
	need watchNeed
	text string // one line, or one for each red workflow of a branch
}

type prWatch struct {
	env              *Env
	repo             string
	seconds, minutes uint
	once, mine       bool
	branches, prs    []string

	last    map[string]watchState // what was printed for each label
	checked map[string]int64      // when each pull request was last seen with checks, or first seen
}

type watchRound struct {
	needs  map[watchNeed]bool
	open   []string // the pull requests to read on the next round
	failed bool
}

func (w *prWatch) run(ctx context.Context) error {
	interrupted := &Exit{Code: 130}
	end := w.env.Now().Unix() + int64(w.minutes)*60
	failures := 0
	for {
		clock := w.env.Now().Unix()
		round := w.round(ctx, clock)
		if ctx.Err() != nil {
			return interrupted
		}
		if round.needs[watchRed] {
			return &Exit{Code: 1}
		}
		if round.needs[watchGreen] || len(w.prs) > 0 && len(round.open) == 0 {
			return nil
		}
		if round.failed {
			failures++
		} else {
			failures = 0
		}
		switch {
		case failures == 5:
			return &Exit{Code: 3, Text: "gh failed 5 times in a row"}
		case w.once && !round.failed && !round.needs[watchWaits]:
			return nil
		case w.once || clock >= end:
			return &Exit{Code: 2}
		}
		w.prs = round.open
		if w.env.Sleep(ctx, time.Duration(w.seconds)*time.Second) != nil {
			return interrupted
		}
	}
}

// round reads everything once and prints what changed.
func (w *prWatch) round(ctx context.Context, clock int64) watchRound {
	round := watchRound{needs: map[watchNeed]bool{}}
	fail := func(err error) {
		fmt.Fprint(w.env.Stderr, watchErrorText(err))
		round.failed = true
	}
	saw := func(label string, now watchState) {
		if w.last[label] != now {
			for line := range strings.SplitSeq(now.text, "\n") {
				fmt.Fprintln(w.env.Stdout, w.env.Now().Format("15:04"), label, line)
			}
		}
		w.last[label] = now
		round.needs[now.need] = true
	}

	if w.mine {
		numbers, err := w.readMine(ctx)
		if err != nil {
			fail(err)
		}
		for _, pr := range numbers {
			if !slices.Contains(w.prs, pr) {
				w.prs = append(w.prs, pr)
			}
		}
	}
	for _, pr := range w.prs {
		now, err := w.readPull(ctx, pr, clock)
		if err != nil {
			fail(err)
		} else {
			saw("#"+pr, now)
		}
		if err != nil || now.need != watchSettled {
			round.open = append(round.open, pr)
		}
	}
	for _, branch := range w.branches {
		now, err := w.readBranch(ctx, branch)
		if err != nil {
			fail(err)
		} else {
			saw(branch, now)
		}
	}
	return round
}

func (w *prWatch) readMine(ctx context.Context) ([]string, error) {
	var list []struct {
		Number int `json:"number"`
	}
	err := w.ask(ctx, &list, "pr", "list", "--author", "@me", "--state", "open", "-L", "100", "--json", "number")
	if err != nil {
		return nil, err
	}
	var numbers []string
	for _, pr := range list {
		numbers = append(numbers, strconv.Itoa(pr.Number))
	}
	return numbers, nil
}

type watchCheck struct {
	Name   string `json:"name"`
	Bucket string `json:"bucket"`
}

type watchPull struct {
	State            string    `json:"state"`
	Mergeable        string    `json:"mergeable"`
	MergeStateStatus string    `json:"mergeStateStatus"`
	ReviewDecision   string    `json:"reviewDecision"`
	AutoMergeRequest *struct{} `json:"autoMergeRequest"`
}

func (w *prWatch) readPull(ctx context.Context, pr string, clock int64) (watchState, error) {
	var checks []watchCheck
	err := w.ask(ctx, &checks, "pr", "checks", pr, "--json", "name,workflow,event,bucket")
	// With no checks gh exits 1, as it does for an error.
	if err != nil && !strings.Contains("\n"+watchErrorText(err), "\nno checks reported") {
		return watchState{}, err
	}
	var pull watchPull
	err = w.ask(ctx, &pull, "pr", "view", pr, "--json", "state,mergeable,mergeStateStatus,reviewDecision,autoMergeRequest")
	if err != nil {
		return watchState{}, err
	}
	if _, seen := w.checked[pr]; !seen || len(checks) > 0 {
		w.checked[pr] = clock
	}
	return watchPullState(checks, pull, clock-w.checked[pr]), nil
}

// watchPullState says where a pull request stands after quiet seconds without a check.
func watchPullState(checks []watchCheck, pull watchPull, quiet int64) watchState {
	var bad []string
	pending := 0
	for _, check := range checks {
		switch check.Bucket {
		case "fail", "cancel":
			bad = append(bad, check.Name)
		case "pending":
			pending++
		}
	}
	switch {
	case pull.State == "MERGED":
		return watchState{watchSettled, "MERGED"}
	case pull.State != "OPEN":
		return watchState{watchRed, pull.State}
	case len(bad) > 0:
		slices.Sort(bad)
		return watchState{watchRed, "FAILED " + strings.Join(slices.Compact(bad), ", ")}
	case pull.Mergeable == "CONFLICTING":
		return watchState{watchRed, "CONFLICT"}
	case pull.MergeStateStatus == "BEHIND":
		return watchState{watchRed, "BEHIND"}
	case pull.ReviewDecision == "CHANGES_REQUESTED":
		return watchState{watchRed, "CHANGES REQUESTED"}
	case pending > 0:
		return watchState{watchWaits, fmt.Sprintf("WAITING %d of %d checks", pending, len(checks))}
	case pull.AutoMergeRequest != nil:
		return watchState{watchWaits, "WAITING green, auto-merge armed"}
	case len(checks) == 0 && quiet < 120:
		return watchState{watchWaits, "WAITING no checks yet"}
	case pull.Mergeable == "UNKNOWN":
		return watchState{watchWaits, "WAITING for the merge check"}
	}
	text := "GREEN"
	if len(checks) == 0 {
		text += ", no checks"
	}
	if pull.ReviewDecision == "REVIEW_REQUIRED" {
		text += ", review required"
	}
	if pull.MergeStateStatus == "BLOCKED" {
		text += ", merge blocked"
	}
	return watchState{watchGreen, text}
}

type watchRun struct {
	WorkflowName string `json:"workflowName"`
	Status       string `json:"status"`
	Conclusion   string `json:"conclusion"`
	Event        string `json:"event"`
	URL          string `json:"url"`
	CreatedAt    string `json:"createdAt"`
}

func (w *prWatch) readBranch(ctx context.Context, branch string) (watchState, error) {
	var runs []watchRun
	err := w.ask(ctx, &runs, "run", "list", "--branch", branch, "-L", "300", "--json", "workflowName,status,conclusion,event,url,createdAt")
	if err != nil {
		return watchState{}, err
	}
	return watchBranchState(runs), nil
}

// watchBranchState says where a branch stands, by the newest run of each workflow.
func watchBranchState(runs []watchRun) watchState {
	newest := map[string]watchRun{}
	for _, run := range runs {
		// The runs of a fork whose own branch has this name are listed too, all of them as
		// pull_request events.
		if strings.HasPrefix(run.Event, "pull_request") {
			continue
		}
		if run.CreatedAt >= newest[run.WorkflowName].CreatedAt {
			newest[run.WorkflowName] = run
		}
	}
	var bad []string
	left := 0
	for _, name := range slices.Sorted(maps.Keys(newest)) {
		switch run := newest[name]; {
		case run.Status != "completed":
			left++
		case slices.Contains([]string{"success", "skipped", "neutral"}, run.Conclusion):
		case run.Event == "workflow_dispatch" && run.Conclusion == "cancelled":
		default:
			bad = append(bad, "FAILED "+name+" "+run.URL)
		}
	}
	switch {
	case len(bad) > 0:
		return watchState{watchRed, strings.Join(bad, "\n")}
	case len(newest) == 0:
		return watchState{watchWaits, "WAITING no runs"}
	case left > 0:
		return watchState{watchWaits, fmt.Sprintf("WAITING %d of %d workflows", left, len(newest))}
	}
	return watchState{watchSettled, "PASSING"}
}

// ask runs gh and decodes its answer.
func (w *prWatch) ask(ctx context.Context, answer any, args ...string) error {
	if w.repo != "" {
		args = append(args, "-R", w.repo)
	}
	out, err := w.env.Run(ctx, "gh", args...)
	if err != nil {
		return err
	}
	if err := json.Unmarshal(out, answer); err != nil {
		return fmt.Errorf("gh %s: %w", strings.Join(args, " "), err)
	}
	return nil
}

// watchErrorText is what gh wrote to its standard error, or why there is no answer from it.
func watchErrorText(err error) string {
	var exit *exec.ExitError
	if errors.As(err, &exit) {
		return string(exit.Stderr)
	}
	return err.Error() + "\n"
}
