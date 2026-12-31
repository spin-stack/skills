package cli

import (
	"cmp"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"maps"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"
)

func newPreflight(env *Env) *cobra.Command {
	return &cobra.Command{
		Use:                   "preflight [repo]",
		DisableFlagsInUseLine: true,
		Short:                 "What a run should know before it starts",
		Long: `What a run should know before it starts. It only reads, and a part that cannot be read says so and
does not stop the rest.

Prints the user's standing orders, the logins, the room on this machine, what the host lets an agent
do without asking, the state of the repository, and the other sessions at work on it. Needs git, and
gh for the parts about the forge.`,
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			return runPreflight(cmd.Context(), env, args)
		},
	}
}

// preflight is what every part reads from: the checkout it was called in, and the repository's
// worktrees, the main checkout first.
type preflight struct {
	*Env
	root      string
	worktrees []string
}

func runPreflight(ctx context.Context, env *Env, args []string) error {
	if err := enterRepo(args); err != nil {
		return err
	}
	root, err := gitText(ctx, env, "rev-parse", "--show-toplevel")
	if err != nil {
		here, _ := os.Getwd()
		return &Exit{Code: 1, Text: "not a git repository: " + here}
	}
	worktrees, err := worktreePaths(ctx, env)
	if err != nil {
		return err
	}
	p := preflight{env, root, worktrees}
	for _, part := range []struct {
		title string
		print func(context.Context)
	}{
		{"standing orders", p.orders},
		{"logins", p.logins},
		{"machine", p.machine},
		{"what the host allows without asking (as the settings files of Claude Code and Codex have it)", p.host},
		{"repository", p.repository},
		{"other sessions (Claude Code transcripts of this repository changed in the last hour)", p.sessions},
	} {
		p.say("\n== %s", part.title)
		part.print(ctx)
	}
	return stoppedBySignal(ctx)
}

func (p preflight) say(format string, args ...any) { fmt.Fprintf(p.Stdout, format+"\n", args...) }

func (p preflight) orders(context.Context) {
	config := cmp.Or(p.Getenv("XDG_CONFIG_HOME"), filepath.Join(p.Getenv("HOME"), ".config"))
	path := filepath.Join(config, "capataz", "orders.md")
	text, err := os.ReadFile(path)
	switch {
	case err != nil && !errors.Is(err, os.ErrNotExist):
		p.say("not read: %v", err)
	case len(text) == 0:
		p.say("none: %s does not exist", path)
	default:
		p.Stdout.Write(text)
	}
	for _, name := range []string{"AGENTS.md", "CLAUDE.md"} {
		if rules := filepath.Join(p.root, name); isFile(rules) {
			p.say("repository rules: %s", rules)
		}
	}
}

var loginLine = regexp.MustCompile(`Logged in|not logged|Token scopes|expired`)

func (p preflight) logins(ctx context.Context) {
	out, err := p.Run(ctx, "gh", "auth", "status")
	said := false
	for line := range strings.Lines(string(out) + complaint(err)) {
		if loginLine.MatchString(line) {
			said = true
			p.say("%s", strings.TrimSpace(line))
		}
	}
	switch {
	case err != nil:
		p.say("gh: not logged in, or missing")
	case !said:
		// An old gh, such as 2.4, writes who it is to its standard error, which Run gives only for a failure.
		p.say("gh: logged in")
	}

	if p.Getenv("AWS_PROFILE")+p.Getenv("AWS_ACCESS_KEY_ID") == "" {
		return
	}
	out, err = p.Run(ctx, "aws", "sts", "get-caller-identity", "--query", "Arn", "--output", "text")
	if said := strings.TrimSpace(string(out) + complaint(err)); said != "" && !errors.Is(err, exec.ErrNotFound) {
		p.say("%s", said[strings.LastIndex(said, "\n")+1:])
	}
}

func (p preflight) machine(ctx context.Context) {
	if info, err := os.ReadFile("/proc/meminfo"); err == nil {
		for line := range strings.Lines(string(info)) {
			if field := strings.Fields(line); len(field) > 1 && field[0] == "MemAvailable:" {
				kib, _ := strconv.Atoi(field[1])
				p.say("memory free: %d GiB", kib>>20)
			}
		}
	}

	temp := cmp.Or(p.Getenv("TMPDIR"), "/tmp")
	// df fails when one of the folders is not there, and still prints the other. -P keeps macOS from
	// adding columns.
	var disks []string
	for _, disk := range p.df(ctx, "-P", "-h", p.root, temp) {
		disks = append(disks, fmt.Sprintf("disk free: %s on %s", disk[3], strings.Join(disk[5:], " ")))
	}
	slices.Sort(disks)
	for _, line := range slices.Compact(disks) {
		p.say("%s", line)
	}
	if disks == nil {
		p.say("disk free: not read")
	}
	if on := p.df(ctx, "-P", temp); len(on) > 0 && on[0][0] == "tmpfs" {
		p.say("%s is memory: run export TMPDIR=$(scripts/capataz tmp), and set TMPDIR to that folder in the host's settings", temp)
	}

	for _, program := range []string{"docker", "podman"} {
		running, err := p.Run(ctx, program, "ps", "-q")
		switch {
		case errors.Is(err, exec.ErrNotFound):
		case err != nil:
			p.say("%s containers running: not read", program)
		default:
			p.say("%s containers running: %d", program, strings.Count(string(running), "\n"))
		}
	}
}

// df is the columns of each file system that df prints.
func (p preflight) df(ctx context.Context, args ...string) [][]string {
	out, _ := p.Run(ctx, "df", args...)
	var rows [][]string
	for i, line := range strings.Split(string(out), "\n") {
		if columns := strings.Fields(line); i > 0 && len(columns) >= 6 {
			rows = append(rows, columns)
		}
	}
	return rows
}

var (
	allowsLanding = regexp.MustCompile(`gh pr merge|git push|gh release|gh workflow`)
	deniesLanding = regexp.MustCompile(`gh |git push`)
)

// The top-level keys of Codex's config.toml that decide what runs without asking, and the one of
// its workspace sandbox that decides whether a push can reach the network.
var (
	codexKey = regexp.MustCompile(`(?m)^(approval_policy|sandbox_mode)\s*=\s*(.+?)\s*$`)
	// The three ways TOML spells the key of that one table. A profile's table has another name.
	codexSandboxTable = regexp.MustCompile(`(?ms)^\[sandbox_workspace_write\][^\n]*\n(.*?)(?:^\[|\z)`)
	codexNetworkIn    = regexp.MustCompile(`(?m)^network_access\s*=\s*(true|false)`)
	codexNetworkTop   = regexp.MustCompile(`(?m)^sandbox_workspace_write(?:\.network_access\s*=\s*|\s*=\s*\{[^}\n]*\bnetwork_access\s*=\s*)(true|false)`)
)

// host is what the settings files of each host say. It reads files, not the session: a flag, a
// profile or a managed policy can change what this session is let do, and the output says so.
func (p preflight) host(context.Context) {
	found := p.claudeCode()
	found = p.codex() || found
	if !found {
		p.say("no settings found: ask the user what this host lets you merge and push")
		return
	}
	p.say("these are files, not this session: a flag, a profile or a managed policy can say otherwise, and a refusal is the last word")
}

func (p preflight) claudeCode() (found bool) {
	for _, path := range []string{
		filepath.Join(p.Getenv("HOME"), ".claude", "settings.json"),
		filepath.Join(p.worktrees[0], ".claude", "settings.json"),
		filepath.Join(p.worktrees[0], ".claude", "settings.local.json"),
	} {
		if !isFile(path) {
			continue
		}
		found = true
		var settings struct {
			Permissions struct {
				DefaultMode string   `json:"defaultMode"`
				Allow       []string `json:"allow"`
				Deny        []string `json:"deny"`
			} `json:"permissions"`
		}
		text, err := os.ReadFile(path)
		if err != nil || json.Unmarshal(text, &settings) != nil {
			p.say("Claude Code %s: not read", path)
			continue
		}
		p.say("Claude Code %s: mode %s", path, cmp.Or(settings.Permissions.DefaultMode, "default"))
		for _, rule := range settings.Permissions.Allow {
			if allowsLanding.MatchString(rule) {
				p.say("  allow %s", rule)
			}
		}
		for _, rule := range settings.Permissions.Deny {
			if deniesLanding.MatchString(rule) {
				p.say("  deny %s", rule)
			}
		}
	}
	return found
}

func (p preflight) codex() (found bool) {
	home := cmp.Or(p.Getenv("CODEX_HOME"), filepath.Join(p.Getenv("HOME"), ".codex"))
	for _, path := range []string{
		filepath.Join(home, "config.toml"),
		filepath.Join(p.worktrees[0], ".codex", "config.toml"),
	} {
		if !isFile(path) {
			continue
		}
		found = true
		text, err := os.ReadFile(path)
		if err != nil {
			p.say("Codex %s: not read", path)
			continue
		}
		p.say("Codex %s: %s", path, strings.Join(codexSettings(string(text)), ", "))
	}
	return found
}

// codexSettings is what a config.toml sets for every session: the keys before its first table,
// and the network access of the workspace sandbox's own table. What a profile sets is left out,
// since it holds only for a session started with that profile.
func codexSettings(text string) []string {
	top, _, _ := strings.Cut("\n"+text, "\n[")
	var said []string
	for _, m := range codexKey.FindAllStringSubmatch(top, -1) {
		said = append(said, m[1]+" "+strings.Trim(m[2], `"'`))
	}
	if m := codexNetworkTop.FindStringSubmatch(top); m != nil {
		said = append(said, "network_access "+m[1])
	} else if table := codexSandboxTable.FindStringSubmatch(text); table != nil {
		if m := codexNetworkIn.FindStringSubmatch(table[1]); m != nil {
			said = append(said, "network_access "+m[1])
		}
	}
	if said == nil {
		return []string{"neither approval_policy nor sandbox_mode is set, so Codex's defaults hold"}
	}
	return said
}

func (p preflight) repository(ctx context.Context) {
	if _, err := gitText(ctx, p.Env, "fetch", "--quiet", "origin"); err != nil {
		p.say("fetch failed: what follows may be old")
	}
	status, err := gitText(ctx, p.Env, "status", "--short", "--branch")
	fmt.Fprint(p.Stderr, complaint(err))
	branch, _, _ := strings.Cut(status, "\n")
	p.say("%s", branch)
	remote, _ := gitText(ctx, p.Env, "branch", "-r")
	branches := 0
	for line := range strings.Lines(remote) {
		if !strings.Contains(line, "HEAD") {
			branches++
		}
	}
	p.say("worktrees: %d, branches on origin: %d", len(p.worktrees), branches)
	p.pullRequests(ctx)
	p.baseRuns(ctx)
}

func (p preflight) pullRequests(ctx context.Context) {
	var open []struct {
		Number    int       `json:"number"`
		Title     string    `json:"title"`
		UpdatedAt time.Time `json:"updatedAt"`
		Author    struct {
			Login string `json:"login"`
		} `json:"author"`
	}
	if !p.gh(ctx, &open, "pr", "list", "--state", "open", "--limit", "100", "--json", "number,title,author,isDraft,updatedAt") {
		p.say("pull requests: not read")
		return
	}
	p.say("open pull requests: %d", len(open))
	for _, pr := range open {
		title := []rune(pr.Title)
		p.say("  #%d %s %s %s", pr.Number, pr.Author.Login, pr.UpdatedAt.Format(time.DateOnly), string(title[:min(70, len(title))]))
	}
}

func (p preflight) baseRuns(ctx context.Context) {
	head, _ := gitText(ctx, p.Env, "symbolic-ref", "--short", "refs/remotes/origin/HEAD")
	base := cmp.Or(strings.TrimPrefix(head, "origin/"), "main")
	type run struct {
		Workflow   string    `json:"workflowName"`
		Status     string    `json:"status"`
		Conclusion string    `json:"conclusion"`
		CreatedAt  time.Time `json:"createdAt"`
	}
	var runs []run
	if !p.gh(ctx, &runs, "run", "list", "--branch", base, "--limit", "20", "--json", "workflowName,status,conclusion,createdAt") {
		p.say("runs on the base branch: not read")
		return
	}
	newest := map[string]run{}
	for _, r := range runs {
		if !r.CreatedAt.Before(newest[r.Workflow].CreatedAt) {
			newest[r.Workflow] = r
		}
	}
	p.say("newest runs on the base branch:")
	for _, workflow := range slices.Sorted(maps.Keys(newest)) {
		r := newest[workflow]
		if r.Status == "completed" {
			r.Status = r.Conclusion
		}
		p.say("  %s: %s", workflow, r.Status)
	}
}

// gh reads the JSON that gh prints, and says whether it could.
func (p preflight) gh(ctx context.Context, into any, args ...string) bool {
	out, err := p.Run(ctx, "gh", args...)
	return err == nil && json.Unmarshal(out, into) == nil
}

func (p preflight) sessions(context.Context) {
	projects := projectsFolder(p.Env)
	name := projectName(p.worktrees[0])
	if !isFolder(filepath.Join(projects, name)) {
		p.say("none found")
		return
	}
	live := 0
	folders, _ := os.ReadDir(projects)
	for _, folder := range folders {
		// A worktree inside the repository has a folder of its own, whose name begins the same.
		if !strings.HasPrefix(folder.Name(), name) {
			continue
		}
		files, _ := os.ReadDir(filepath.Join(projects, folder.Name()))
		for _, file := range files {
			info, err := file.Info()
			if err == nil && strings.HasSuffix(file.Name(), ".jsonl") && p.Now().Sub(info.ModTime()) < time.Hour {
				live++
			}
		}
	}
	p.say("%d live, this one included if it runs under Claude Code", live)
}

func isFile(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}
