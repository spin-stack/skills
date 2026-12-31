package cli

import (
	"path/filepath"
	"regexp"
	"strings"
	"testing"
	"time"
)

// preflightParts runs the command and returns what each part printed. The memory of the machine
// that runs the test is written as "N GiB".
func preflightParts(w *auditWorld, args ...string) map[string]string {
	w.t.Helper()
	stdout, stderr, code := w.run(append([]string{"preflight"}, args...)...)
	if code != 0 || stderr != "" {
		w.t.Fatalf("exit %d, stderr %q", code, stderr)
	}
	stdout = regexp.MustCompile(`(?m)^memory free: \d+ GiB\n`).ReplaceAllString(stdout, "")
	parts := map[string]string{}
	for part := range strings.SplitSeq(stdout, "\n== ") {
		title, text, _ := strings.Cut(part, "\n")
		title, _, _ = strings.Cut(title, " (")
		parts[title] = text
	}
	return parts
}

func checkParts(t *testing.T, got, want map[string]string) {
	t.Helper()
	for title, text := range want {
		if strings.TrimSpace(got[title]) != strings.TrimSpace(text) {
			t.Errorf("%s\ngot:\n%s\nwant:\n%s", title, got[title], text)
		}
	}
}

func TestPreflight(t *testing.T) {
	w := newAuditWorld(t)
	repo := w.clone()
	w.git(repo, "push", "-q", "origin", "main:other")
	tree := filepath.Join(filepath.Dir(repo), "tree")
	w.git(repo, "worktree", "add", "-q", "-b", "tree", tree)
	w.write(filepath.Join(tree, "AGENTS.md"), "")
	w.write(filepath.Join(tree, "first"), "changed")

	w.env["TMPDIR"], w.env["AWS_PROFILE"] = "/scratch", "dev"
	w.write(filepath.Join(w.home, ".config", "capataz", "orders.md"), "Never merge on Friday.\n")
	w.write(filepath.Join(w.home, ".claude", "settings.json"), `{"permissions": {
		"allow": ["Bash(gh pr merge:*)", "Bash(ls)", "Bash(git push:*)"],
		"deny": ["Bash(gh repo delete:*)", "Bash(rm:*)"]}}`)
	w.write(filepath.Join(repo, ".claude", "settings.json"), `{"permissions": {"defaultMode": "plan"}}`)
	w.write(filepath.Join(repo, ".claude", "settings.local.json"), `{"permissions": [`)
	w.write(filepath.Join(w.home, ".codex", "config.toml"), "model = \"x\"\napproval_policy = \"on-request\"\nsandbox_mode = \"workspace-write\"\n\n"+
		"[profiles.offline.sandbox_workspace_write]\nnetwork_access = false\n\n[sandbox_workspace_write]\nwritable_roots = []\nnetwork_access = true\n\n"+
		"[profiles.loose]\napproval_policy = \"never\"\n\n[profiles.loose.sandbox_workspace_write]\nnetwork_access = false\n")
	w.write(filepath.Join(repo, ".codex", "config.toml"), "model = \"y\"\n")

	projects := filepath.Join(w.home, ".claude", "projects")
	w.writeAt(time.Now().Add(-59*time.Minute), filepath.Join(projects, projectName(repo), "a.jsonl"), "")
	w.writeAt(time.Now().Add(-61*time.Minute), filepath.Join(projects, projectName(repo), "b.jsonl"), "")
	w.write(filepath.Join(projects, projectName(repo), "a", "subagents", "c.jsonl"), "")
	w.write(filepath.Join(projects, projectName(repo+"/.wt/x"), "d.jsonl"), "")
	w.write(filepath.Join(projects, projectName(repo+"/.wt/x"), "notes.txt"), "")
	w.write(filepath.Join(projects, "-another", "e.jsonl"), "")

	w.answer("docker", "0a1b\n2c3d\n")
	w.answer("aws", "arn:aws:iam::1:user/ana\n")
	w.answers["df"] = func(args []string) (string, error) {
		if args[1] == "-h" {
			return "Filesystem Size Used Avail Capacity Mounted on\n" +
				"/dev/sda 899G 700G 199G 78% /home\n" +
				"/dev/sda 899G 700G 199G 78% /home\n" +
				"tmpfs 32G 1G 31G 4% /my disk\n", nil
		}
		return "Filesystem 1024-blocks Used Available Capacity Mounted on\ntmpfs 32 1 31 4% /my disk\n", nil
	}
	long := strings.Repeat("ñ", 71)
	w.answers["gh"] = func(args []string) (string, error) {
		switch strings.Join(args[:2], " ") {
		case "auth status":
			return "github.com\n  ✓ Logged in to github.com account ana\n  - Active account: true\n  - Token scopes: 'repo'\n", nil
		case "pr list":
			return `[{"number": 12, "title": "` + long + `", "updatedAt": "2026-05-06T23:59:59Z", "author": {"login": "ana"}},
				{"number": 11, "title": "short", "updatedAt": "2026-05-05T00:00:00Z", "author": {"login": "app/bot"}}]`, nil
		default:
			if branch := args[3]; branch != "main" {
				t.Errorf("runs of %s, want main", branch)
			}
			return `[{"workflowName": "Nightly", "status": "in_progress", "conclusion": "", "createdAt": "2026-05-06T01:00:00Z"},
				{"workflowName": "CI", "status": "completed", "conclusion": "failure", "createdAt": "2026-05-06T02:00:00Z"},
				{"workflowName": "CI", "status": "completed", "conclusion": "success", "createdAt": "2026-05-06T03:00:00Z"},
				{"workflowName": "Nightly", "status": "completed", "conclusion": "success", "createdAt": "2026-05-05T01:00:00Z"}]`, nil
		}
	}

	checkParts(t, preflightParts(w, tree), map[string]string{
		"standing orders": "Never merge on Friday.\nrepository rules: " + filepath.Join(tree, "AGENTS.md"),
		"logins":          "✓ Logged in to github.com account ana\n- Token scopes: 'repo'\narn:aws:iam::1:user/ana",
		"machine": "disk free: 199G on /home\ndisk free: 31G on /my disk\n" +
			"/scratch is memory: run export TMPDIR=$(scripts/capataz tmp), and set TMPDIR to that folder in the host's settings\ndocker containers running: 2",
		"what the host allows without asking": "Claude Code " + filepath.Join(w.home, ".claude/settings.json") + ": mode default\n" +
			"  allow Bash(gh pr merge:*)\n  allow Bash(git push:*)\n  deny Bash(gh repo delete:*)\n" +
			"Claude Code " + filepath.Join(repo, ".claude/settings.json") + ": mode plan\n" +
			"Claude Code " + filepath.Join(repo, ".claude/settings.local.json") + ": not read\n" +
			"Codex " + filepath.Join(w.home, ".codex/config.toml") + ": approval_policy on-request, sandbox_mode workspace-write, network_access true\n" +
			"Codex " + filepath.Join(repo, ".codex/config.toml") + ": neither approval_policy nor sandbox_mode is set, so Codex's defaults hold\n" +
			"these are files, not this session: a flag, a profile or a managed policy can say otherwise, and a refusal is the last word",
		"repository": "## tree\nworktrees: 2, branches on origin: 2\nopen pull requests: 2\n" +
			"  #12 ana 2026-05-06 " + strings.Repeat("ñ", 70) + "\n  #11 app/bot 2026-05-05 short\n" +
			"newest runs on the base branch:\n  CI: success\n  Nightly: in_progress",
		"other sessions": "2 live, this one included if it runs under Claude Code",
	})
}

// Nothing but git works here, and each part still says what it could not read.
func TestPreflightSaysWhatItCannotRead(t *testing.T) {
	w := newAuditWorld(t)
	repo := w.clone()
	w.git(repo, "remote", "set-url", "origin", filepath.Join(repo, "nowhere"))
	w.env["XDG_CONFIG_HOME"] = filepath.Join(w.home, "xdg")
	w.env["AWS_ACCESS_KEY_ID"] = "x"
	w.answers["aws"] = func([]string) (string, error) { return "", failed(t, "\nThe token has expired\n") }
	w.answers["podman"] = func([]string) (string, error) { return "", failed(t, "cannot connect") }
	w.answers["gh"] = func(args []string) (string, error) {
		if args[0] == "auth" {
			return "", failed(t, "github.com\n  X The token in keyring is expired.\n")
		}
		return "", failed(t, "HTTP 401")
	}
	want := map[string]string{
		"standing orders":                     "none: " + filepath.Join(w.home, "xdg/capataz/orders.md") + " does not exist",
		"logins":                              "X The token in keyring is expired.\ngh: not logged in, or missing\nThe token has expired",
		"machine":                             "disk free: not read\npodman containers running: not read",
		"what the host allows without asking": "no settings found: ask the user what this host lets you merge and push",
		"repository": "fetch failed: what follows may be old\n## main...origin/main\nworktrees: 1, branches on origin: 1\n" +
			"pull requests: not read\nruns on the base branch: not read",
		"other sessions": "none found",
	}
	checkParts(t, preflightParts(w, repo), want)

	delete(w.answers, "gh")
	want = map[string]string{"logins": "gh: not logged in, or missing\nThe token has expired", "repository": want["repository"]}
	checkParts(t, preflightParts(w, repo), want)

	w.answer("gh", "") // an old gh says who it is only on its standard error
	want = map[string]string{"logins": "gh: logged in\nThe token has expired"}
	checkParts(t, preflightParts(w, repo), want)
}

func TestPreflightNeedsARepository(t *testing.T) {
	w := newAuditWorld(t)
	plain := auditTemp(t)
	stdout, stderr, code := w.run("preflight", plain)
	if stdout != "" || code != 1 || stderr != "not a git repository: "+plain+"\n" {
		t.Errorf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}

func TestCodexSettingsAreTheOnesOfEverySession(t *testing.T) {
	const none = "neither approval_policy nor sandbox_mode is set, so Codex's defaults hold"
	for name, c := range map[string]struct{ text, want string }{
		"a table":                     {"[sandbox_workspace_write]\nnetwork_access = true\n", "network_access true"},
		"a profile before the table":  {"[profiles.a.sandbox_workspace_write]\nnetwork_access = false\n[sandbox_workspace_write]\nnetwork_access = true\n", "network_access true"},
		"a profile after the table":   {"[sandbox_workspace_write]\nnetwork_access = true\n[profiles.a.sandbox_workspace_write]\nnetwork_access = false\n", "network_access true"},
		"only a profile":              {"[profiles.a.sandbox_workspace_write]\nnetwork_access = false\n", none},
		"a table that does not say":   {"[sandbox_workspace_write]\nwritable_roots = []\n[profiles.a.sandbox_workspace_write]\nnetwork_access = true\n", none},
		"a dotted key":                {"sandbox_mode = \"workspace-write\"\nsandbox_workspace_write.network_access = false\n", "sandbox_mode workspace-write, network_access false"},
		"an inline table":             {"sandbox_workspace_write = { writable_roots = [], network_access = true }\n", "network_access true"},
		"another table's key":         {"[mcp_servers.x]\nnetwork_access = true\n", none},
		"a profile's approval policy": {"model = \"m\"\n[profiles.a]\napproval_policy = \"never\"\n", none},
		"a single-quoted value":       {"approval_policy = 'never'\n", "approval_policy never"},
		"a table with a comment":      {"[sandbox_workspace_write] # for pushes\nnetwork_access = true\n", "network_access true"},
	} {
		if got := strings.Join(codexSettings(c.text), ", "); got != c.want {
			t.Errorf("%s: got %q, want %q", name, got, c.want)
		}
	}
}
