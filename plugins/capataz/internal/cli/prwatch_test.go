package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"
)

// watchWorld is a gh that answers from a table and a clock that only a sleep moves, from noon.
type watchWorld struct {
	t       *testing.T
	answers map[string][]string // by command line: an answer for each call, the last one repeated
	calls   []string
	slept   time.Duration
	out     bytes.Buffer // both outputs, in the order they were written
	stdout  bytes.Buffer
	stderr  bytes.Buffer
}

// watchGhFails starts an answer that gh writes to its standard error before it exits 1.
const watchGhFails = "!"

func (world *watchWorld) env() *Env {
	return &Env{
		Run: func(_ context.Context, name string, args ...string) ([]byte, error) {
			call := strings.Join(args, " ")
			world.calls = append(world.calls, call)
			answers := world.answers[call]
			if name != "gh" || len(answers) == 0 {
				world.t.Fatalf("no answer for: %s %s", name, call)
			}
			if len(answers) > 1 {
				world.answers[call] = answers[1:]
			}
			if text, fails := strings.CutPrefix(answers[0], watchGhFails); fails {
				return nil, &exec.ExitError{Stderr: []byte(text + "\n")}
			}
			return []byte(answers[0] + "\n"), nil
		},
		Now: func() time.Time { return time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC).Add(world.slept) },
		Sleep: func(_ context.Context, d time.Duration) error {
			world.slept += d
			if d <= 0 || world.slept > 24*time.Hour {
				world.t.Fatalf("a sleep of %s after %s: the watch does not end", d, world.slept-d)
			}
			return nil
		},
		Stdout: io.MultiWriter(&world.out, &world.stdout),
		Stderr: io.MultiWriter(&world.out, &world.stderr),
	}
}

func (world *watchWorld) watch(args ...string) int {
	return Main(context.Background(), world.env(), append([]string{"pr-watch"}, args...))
}

func watchChecks(pr string) string {
	return "pr checks " + pr + " --json name,workflow,event,bucket"
}

func watchView(pr string) string {
	return "pr view " + pr + " --json state,mergeable,mergeStateStatus,reviewDecision,autoMergeRequest"
}

func watchRuns(branch string) string {
	return "run list --branch " + branch + " -L 300 --json workflowName,status,conclusion,event,url,createdAt"
}

const watchList = "pr list --author @me --state open -L 100 --json number"

func watchJSON(value any) string {
	text, err := json.Marshal(value)
	if err != nil {
		panic(err)
	}
	return string(text)
}

// watchSomeChecks takes name:bucket or name:bucket:event.
func watchSomeChecks(checks ...string) string {
	list := []map[string]string{}
	for _, check := range checks {
		part := append(strings.Split(check, ":"), "pull_request")
		list = append(list, map[string]string{"name": part[0], "bucket": part[1], "event": part[2], "workflow": "CI"})
	}
	return watchJSON(list)
}

// watchSomePull takes state, mergeable, mergeStateStatus and, when there is one, reviewDecision.
func watchSomePull(fields ...string) string {
	fields = append(fields, "")
	return watchJSON(map[string]any{"state": fields[0], "mergeable": fields[1], "mergeStateStatus": fields[2],
		"reviewDecision": fields[3], "autoMergeRequest": nil})
}

// watchSomeRuns takes workflow:status:conclusion:hour:event for each run.
func watchSomeRuns(runs ...string) string {
	list := []map[string]string{}
	for _, run := range runs {
		part := strings.Split(run, ":")
		list = append(list, map[string]string{"workflowName": part[0], "status": part[1], "conclusion": part[2],
			"createdAt": "2026-01-01T" + part[3] + ":00:00Z", "event": part[4], "url": "u" + part[3]})
	}
	return watchJSON(list)
}

var (
	watchPass   = watchSomeChecks("test:pass", "lint:skipping")
	watchGoing  = watchSomeChecks("test:pending", "lint:pass")
	watchFailed = watchSomeChecks("test:fail", "lint:pass")
	watchClean  = watchSomePull("OPEN", "MERGEABLE", "CLEAN")
	watchMerged = watchSomePull("MERGED", "UNKNOWN", "UNKNOWN")
	watchArmed  = strings.Replace(watchClean, `"autoMergeRequest":null`, `"autoMergeRequest":{"mergeMethod":"SQUASH"}`, 1)
)

const watchNone = "!no checks reported on the 'topic' branch"

func TestPRWatch(t *testing.T) {
	type answers = map[string][]string
	checks7, view7, checks8, view8 := watchChecks("7"), watchView("7"), watchChecks("8"), watchView("8")
	main, next := watchRuns("main"), watchRuns("next")
	pass, going, failed, clean, merged := watchPass, watchGoing, watchFailed, watchClean, watchMerged
	const e = "!HTTP 504"

	for _, test := range []struct {
		name    string
		answers answers
		args    string
		want    int
		output  []string
		slept   time.Duration
	}{
		// One pull request, each state.
		{
			name:    "green",
			answers: answers{checks7: {going, pass}, view7: {clean}},
			args:    "7",
			want:    0,
			output:  []string{"12:00 #7 WAITING 1 of 2 checks", "12:00 #7 GREEN"},
			slept:   45 * time.Second,
		},
		{
			name:    "fails",
			answers: answers{checks7: {going, failed}, view7: {clean}},
			args:    "7",
			want:    1,
			output:  []string{"12:00 #7 WAITING 1 of 2 checks", "12:00 #7 FAILED test"},
			slept:   45 * time.Second,
		},
		{
			name:    "cancelled and failed",
			answers: answers{checks7: {watchSomeChecks("test:cancel", "lint:fail", "slow:pending")}, view7: {clean}},
			args:    "7",
			want:    1,
			output:  []string{"12:00 #7 FAILED lint, test"},
		},
		{
			name:    "same job on two events",
			answers: answers{checks7: {watchSomeChecks("test:fail:push", "test:pass:pull_request")}, view7: {clean}},
			args:    "7",
			want:    1,
			output:  []string{"12:00 #7 FAILED test"},
		},
		{
			name:    "same job red on two events",
			answers: answers{checks7: {watchSomeChecks("test:fail:push", "test:fail:pull_request")}, view7: {clean}},
			args:    "7",
			want:    1,
			output:  []string{"12:00 #7 FAILED test"},
		},
		{
			name:    "conflict",
			answers: answers{checks7: {pass}, view7: {watchSomePull("OPEN", "CONFLICTING", "DIRTY")}},
			args:    "7",
			want:    1,
			output:  []string{"12:00 #7 CONFLICT"},
		},
		{
			name:    "behind",
			answers: answers{checks7: {going}, view7: {watchSomePull("OPEN", "MERGEABLE", "BEHIND")}},
			args:    "7",
			want:    1,
			output:  []string{"12:00 #7 BEHIND"},
		},
		{
			name:    "changes requested",
			answers: answers{checks7: {pass}, view7: {watchSomePull("OPEN", "MERGEABLE", "BLOCKED", "CHANGES_REQUESTED")}},
			args:    "7",
			want:    1,
			output:  []string{"12:00 #7 CHANGES REQUESTED"},
		},
		{
			name:    "closed",
			answers: answers{checks7: {pass}, view7: {watchSomePull("CLOSED", "UNKNOWN", "UNKNOWN")}},
			args:    "7",
			want:    1,
			output:  []string{"12:00 #7 CLOSED"},
		},
		{
			name: "blocked on review",
			answers: answers{checks7: {pass}, view7: {
				watchSomePull("OPEN", "UNKNOWN", "UNKNOWN"),
				watchSomePull("OPEN", "MERGEABLE", "BLOCKED", "REVIEW_REQUIRED"),
			}},
			args:   "7",
			want:   0,
			output: []string{"12:00 #7 WAITING for the merge check", "12:00 #7 GREEN, review required, merge blocked"},
			slept:  45 * time.Second,
		},
		{
			name:    "auto-merge waits",
			answers: answers{checks7: {pass}, view7: {watchArmed, merged}},
			args:    "7",
			want:    0,
			output:  []string{"12:00 #7 WAITING green, auto-merge armed", "12:00 #7 MERGED"},
			slept:   45 * time.Second,
		},
		{
			name:    "checks appear late",
			answers: answers{checks7: {watchNone, pass}, view7: {clean}},
			args:    "7",
			want:    0,
			output:  []string{"12:00 #7 WAITING no checks yet", "12:00 #7 GREEN"},
			slept:   45 * time.Second,
		},
		{
			name:    "no checks at all",
			answers: answers{checks7: {watchNone}, view7: {clean}},
			args:    "7",
			want:    0,
			output:  []string{"12:00 #7 WAITING no checks yet", "12:02 #7 GREEN, no checks"},
			slept:   135 * time.Second,
		},
		{
			name:    "no checks for two minutes to the second",
			answers: answers{checks7: {watchNone}, view7: {clean}},
			args:    "-i 120 7",
			want:    0,
			output:  []string{"12:00 #7 WAITING no checks yet", "12:02 #7 GREEN, no checks"},
			slept:   2 * time.Minute,
		},
		{
			name:    "no checks for less than two minutes",
			answers: answers{checks7: {watchNone}, view7: {clean}},
			args:    "-i 59 -t 1 7",
			want:    2,
			output:  []string{"12:00 #7 WAITING no checks yet"},
			slept:   118 * time.Second,
		},
		{
			name:    "a push clears the checks",
			answers: answers{checks7: {going, going, watchNone, pass}, view7: {clean}},
			args:    "-i 100 7",
			want:    0,
			output:  []string{"12:00 #7 WAITING 1 of 2 checks", "12:03 #7 WAITING no checks yet", "12:05 #7 GREEN"},
			slept:   5 * time.Minute,
		},

		// Several pull requests: the first that needs its owner ends the wait.
		{
			name:    "one green, one running",
			answers: answers{checks7: {pass}, view7: {clean}, checks8: {going}, view8: {clean}},
			args:    "7 8",
			want:    0,
			output:  []string{"12:00 #7 GREEN", "12:00 #8 WAITING 1 of 2 checks"},
		},
		{
			name:    "one green, one red",
			answers: answers{checks7: {pass}, view7: {clean}, checks8: {failed}, view8: {clean}},
			args:    "7 8",
			want:    1,
			output:  []string{"12:00 #7 GREEN", "12:00 #8 FAILED test"},
		},
		{
			name: "merged is dropped",
			answers: answers{
				checks7: {pass}, view7: {merged, "!merged is not read again"},
				checks8: {going, going, pass}, view8: {clean},
			},
			args:   "7 8",
			want:   0,
			output: []string{"12:00 #7 MERGED", "12:00 #8 WAITING 1 of 2 checks", "12:01 #8 GREEN"},
			slept:  90 * time.Second,
		},

		// The open pull requests of the user, read on each round. One that leaves the list was merged
		// or closed.
		{
			name:    "mine",
			answers: answers{watchList: {"[]", `[{"number":7}]`, "[]"}, checks7: {going}, view7: {clean, merged}},
			args:    "--mine",
			want:    0,
			output:  []string{"12:00 #7 WAITING 1 of 2 checks", "12:01 #7 MERGED"},
			slept:   90 * time.Second,
		},
		{
			name:    "mine, with none open",
			answers: answers{watchList: {"[]"}},
			args:    "--mine --once",
			want:    0,
		},
		{
			name:    "mine, and the list cannot be read",
			answers: answers{watchList: {e}, main: {watchSomeRuns("CI:completed:success:01:push")}},
			args:    "--mine --once --branch main",
			want:    2,
			output:  []string{"HTTP 504", "12:00 main PASSING"},
		},

		// A branch: the newest run of each workflow, never the runs of a fork's branch of the same name.
		{
			name: "branch nightly red",
			answers: answers{main: {watchSomeRuns("CI:completed:failure:01:push", "CI:completed:success:02:push",
				"Nightly:completed:failure:03:schedule")}},
			args:   "--branch main",
			want:   1,
			output: []string{"12:00 main FAILED Nightly u03"},
		},
		{
			name:    "branch runs listed from the newest",
			answers: answers{main: {watchSomeRuns("CI:completed:failure:02:push", "CI:completed:success:01:push")}},
			args:    "--branch main",
			want:    1,
			output:  []string{"12:00 main FAILED CI u02"},
		},
		{
			name: "branch turns red",
			answers: answers{main: {
				watchSomeRuns("CI:in_progress::02:push", "Lint:completed:skipped:01:push"),
				watchSomeRuns("Lint:completed:timed_out:03:push", "CI:completed:cancelled:02:push"),
			}},
			args:   "--branch main",
			want:   1,
			output: []string{"12:00 main WAITING 1 of 2 workflows", "12:00 main FAILED CI u02", "12:00 main FAILED Lint u03"},
			slept:  45 * time.Second,
		},
		{
			name:    "branch passes",
			answers: answers{main: {watchSomeRuns("CI:completed:success:01:push", "CI:completed:action_required:02:pull_request")}},
			args:    "--once --branch main",
			want:    0,
			output:  []string{"12:00 main PASSING"},
		},
		{
			name:    "branch run cancelled by hand",
			answers: answers{main: {watchSomeRuns("CI:completed:success:01:push", "Release:completed:cancelled:02:workflow_dispatch")}},
			args:    "--once --branch main",
			want:    0,
			output:  []string{"12:00 main PASSING"},
		},
		{
			name:    "branch run started by hand that fails",
			answers: answers{main: {watchSomeRuns("Release:completed:failure:02:workflow_dispatch")}},
			args:    "--once --branch main",
			want:    1,
			output:  []string{"12:00 main FAILED Release u02"},
		},
		{
			name:    "branch is watched until the end",
			answers: answers{main: {watchSomeRuns("CI:completed:neutral:01:push")}},
			args:    "-i 1800 --branch main",
			want:    2,
			output:  []string{"12:00 main PASSING"},
			slept:   2 * time.Hour,
		},
		{
			name:    "branch without runs",
			answers: answers{main: {"[]"}},
			args:    "--once --branch main",
			want:    2,
			output:  []string{"12:00 main WAITING no runs"},
		},
		{
			name:    "branch cannot be read",
			answers: answers{main: {e}},
			args:    "--once --branch main",
			want:    2,
			output:  []string{"HTTP 504"},
		},
		{
			name: "branches and a pull request",
			answers: answers{
				main:    {watchSomeRuns("CI:completed:failure:01:push")},
				next:    {watchSomeRuns("CI:completed:success:01:push")},
				checks7: {going}, view7: {clean},
			},
			args:   "--branch next 7 --branch main",
			want:   1,
			output: []string{"12:00 #7 WAITING 1 of 2 checks", "12:00 next PASSING", "12:00 main FAILED CI u01"},
		},

		// The time and the errors.
		{
			name:    "once",
			answers: answers{checks7: {going}, view7: {clean}},
			args:    "--once 7",
			want:    2,
			output:  []string{"12:00 #7 WAITING 1 of 2 checks"},
		},
		{
			name:    "time runs out",
			answers: answers{checks7: {going}, view7: {clean}},
			args:    "-i 1800 7",
			want:    2,
			output:  []string{"12:00 #7 WAITING 1 of 2 checks"},
			slept:   2 * time.Hour,
		},
		{
			name:    "two hours by default",
			answers: answers{checks7: {going, going, pass}, view7: {clean}},
			args:    "-i 3599 7",
			want:    0,
			output:  []string{"12:00 #7 WAITING 1 of 2 checks", "13:59 #7 GREEN"},
			slept:   7198 * time.Second,
		},
		{
			name:    "errors not in a row",
			answers: answers{checks7: {e, e, e, e, going, e, pass}, view7: {clean}},
			args:    "7",
			want:    0,
			output: []string{"HTTP 504", "HTTP 504", "HTTP 504", "HTTP 504", "12:03 #7 WAITING 1 of 2 checks",
				"HTTP 504", "12:04 #7 GREEN"},
			slept: 270 * time.Second,
		},
		{
			name:    "gh down",
			answers: answers{checks7: {pass}, view7: {e}},
			args:    "7",
			want:    3,
			output:  []string{"HTTP 504", "HTTP 504", "HTTP 504", "HTTP 504", "HTTP 504", "gh failed 5 times in a row"},
			slept:   3 * time.Minute,
		},
	} {
		t.Run(test.name, func(t *testing.T) {
			world := &watchWorld{t: t, answers: test.answers}
			got := world.watch(strings.Fields(test.args)...)
			want := ""
			for _, line := range test.output {
				want += line + "\n"
			}
			if got != test.want || world.out.String() != want || world.slept != test.slept {
				t.Errorf("status %d after %s, wanted %d after %s\noutput:\n%swanted:\n%s",
					got, world.slept, test.want, test.slept, world.out.String(), want)
			}
		})
	}
}

// Every call goes to the repository of -R, and a pull request that is both given and listed is
// read one time.
func TestPRWatchCallsToGh(t *testing.T) {
	const repo = " -R owner/repo"
	world := &watchWorld{t: t, answers: map[string][]string{
		watchList + repo:            {`[{"number":8},{"number":7}]`},
		watchChecks("7") + repo:     {watchGoing},
		watchView("7") + repo:       {watchClean},
		watchChecks("8") + repo:     {watchGoing},
		watchView("8") + repo:       {watchClean},
		watchRuns("a,b/c") + repo:   {"[]"},
		watchRuns("release") + repo: {"[]"},
	}}
	got := world.watch("-R", "owner/repo", "--once", "--mine", "--branch", "a,b/c", "--branch", "release", "7")
	want := []string{watchList, watchChecks("7"), watchView("7"), watchChecks("8"), watchView("8"), watchRuns("a,b/c"), watchRuns("release")}
	for i := range want {
		want[i] += repo
	}
	if got != 2 || !slices.Equal(world.calls, want) {
		t.Errorf("status %d, calls:\n%s\nwanted 2 and:\n%s", got, strings.Join(world.calls, "\n"), strings.Join(want, "\n"))
	}
}

// What changed goes to the standard output, and what gh complains about to the standard error.
func TestPRWatchOutputs(t *testing.T) {
	world := &watchWorld{t: t, answers: map[string][]string{
		watchChecks("7"): {"!HTTP 504"},
		watchChecks("8"): {watchGoing}, watchView("8"): {watchClean},
	}}
	got := world.watch("--once", "7", "8")
	if got != 2 || world.stdout.String() != "12:00 #8 WAITING 1 of 2 checks\n" || world.stderr.String() != "HTTP 504\n" {
		t.Errorf("status %d\nstdout:\n%sstderr:\n%s", got, world.stdout.String(), world.stderr.String())
	}
}

func TestPRWatchUsage(t *testing.T) {
	for _, test := range []struct {
		args []string
		says string
	}{
		{nil, "nothing to watch"},
		{[]string{"--once"}, "nothing to watch"},
		{[]string{""}, "nothing to watch"},
		{[]string{"--nope", "7"}, "unknown flag: --nope"},
		{[]string{"7", "-i"}, "flag needs an argument: 'i' in -i"},
		{[]string{"-i", "-1", "7"}, `invalid argument "-1" for "-i, --interval" flag`},
		{[]string{"-t", "soon", "7"}, `invalid argument "soon" for "-t, --time" flag`},
	} {
		t.Run(strings.Join(test.args, " "), func(t *testing.T) {
			world := &watchWorld{t: t}
			got := world.watch(test.args...)
			text := world.stderr.String()
			if got != Usage || world.stdout.Len() > 0 || !strings.HasPrefix(text, test.says) || !strings.Contains(text, watchHelp) {
				t.Errorf("status %d\nstdout:\n%sstderr:\n%s", got, world.stdout.String(), text)
			}
		})
	}
}

// An answer that is not from gh, or none at all, counts as a failure of gh.
func TestPRWatchUnreadableAnswers(t *testing.T) {
	for _, test := range []struct {
		name string
		out  string
		err  error
		says string
	}{
		{"not JSON", "<html>", nil, "gh " + watchChecks("7") + ": invalid character '<'"},
		{"no gh", "", &exec.Error{Name: "gh", Err: exec.ErrNotFound}, `exec: "gh": executable file not found in $PATH`},
	} {
		t.Run(test.name, func(t *testing.T) {
			world := &watchWorld{t: t}
			env := world.env()
			env.Run = func(context.Context, string, ...string) ([]byte, error) { return []byte(test.out), test.err }
			got := Main(context.Background(), env, []string{"pr-watch", "7"})
			lines := strings.Split(world.stderr.String(), "\n")
			if got != 3 || len(lines) != 7 || lines[5] != "gh failed 5 times in a row" || world.stdout.Len() > 0 {
				t.Fatalf("status %d\nstdout:\n%sstderr:\n%s", got, world.stdout.String(), world.stderr.String())
			}
			for _, line := range lines[:5] {
				if !strings.HasPrefix(line, test.says) {
					t.Errorf("got %q, wanted %q", line, test.says)
				}
			}
		})
	}
}

// A watch that somebody stops has no answer: its status is none of the contract.
func TestPRWatchInterrupted(t *testing.T) {
	for _, during := range []string{"gh", "sleep"} {
		t.Run(during, func(t *testing.T) {
			ctx, stop := context.WithCancel(context.Background())
			defer stop()
			world := &watchWorld{t: t, answers: map[string][]string{
				watchChecks("7"): {watchGoing}, watchView("7"): {watchClean},
			}}
			env := world.env()
			run, args := env.Run, []string{"pr-watch", "7"}
			if during == "gh" {
				args = append(args, "--once")
				env.Run = func(ctx context.Context, name string, args ...string) ([]byte, error) {
					stop()
					return run(ctx, name, args...)
				}
			}
			env.Sleep = func(ctx context.Context, _ time.Duration) error {
				stop()
				return ctx.Err()
			}
			if got := Main(ctx, env, args); got != 130 {
				t.Errorf("status %d, wanted 130\n%s", got, world.out.String())
			}
		})
	}
}
