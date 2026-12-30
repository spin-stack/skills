package cli

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	guideMark  = `The longest line of the guide says "año" & <b> once, and no other file has it.`
	sharedLine = "This line is the longest of two files, so it says nothing about which of them an agent opened."
	skillMark  = "The skill itself has this line, long enough to be its mark."
	planMark   = "The plan has this shorter line of its own, which is its mark."
)

// usageWorld has a skill of four files and transcripts of one main session and two agents.
func usageWorld(t *testing.T) (w *auditWorld, skill string) {
	w = newAuditWorld(t)
	skill = auditTemp(t)
	w.write(filepath.Join(skill, "SKILL.md"), "---\nname: x\ndescription: "+strings.Repeat("front matter is not a mark ", 9)+"\n---\n"+
		sharedLine+"\n"+skillMark+"\n")
	w.write(filepath.Join(skill, "docs", "guide.md"), "# Guide\r\n\r\n  "+guideMark+"  \r\nshort\r\n")
	w.write(filepath.Join(skill, "docs", "plan.md"), sharedLine+"\n"+planMark+"\n")
	w.write(filepath.Join(skill, "docs", "short.md"), "No line here reaches forty.\n")
	w.write(filepath.Join(skill, "notes.txt"), strings.Repeat("not Markdown ", 9))

	// Claude Code writes a character as it is, and other writers escape it.
	raw := `The longest line of the guide says \"año\" & <b> once, and no other file has it.`
	escaped := `The longest line of the guide says \"a\u00f1o\" & <b> once, and no other file has it.`
	user := func(text string) string { return `{"type":"user","message":"` + text + `"}` + "\n" }
	other := `{"type":"assistant","message":"` + planMark + `"}` + "\n"

	day := func(d int) time.Time { return time.Date(2026, 5, d, 0, 0, 0, 0, time.Local) }
	project := filepath.Join(w.home, ".claude", "projects", "-repo")
	w.writeAt(day(1), filepath.Join(project, "s1.jsonl"), other+user(strings.Repeat("x", 1<<20)+raw)+user(raw))
	w.writeAt(day(2), filepath.Join(project, "s1", "subagents", "a1.jsonl"), user(escaped)+user(planMark))
	w.writeAt(day(3), filepath.Join(project, "s1", "subagents", "a2.jsonl"), user(sharedLine)+user(skillMark)+strings.TrimSpace(user(planMark)))
	w.writeAt(day(3), filepath.Join(project, "s2.jsonl"), other+user("nothing of the skill"))
	return w, skill
}

func TestUsageReport(t *testing.T) {
	w, skill := usageWorld(t)
	for _, c := range []struct {
		name string
		args []string
		want string
	}{
		{"every transcript", nil, "4 transcripts, 3 received some of the skill\n" +
			" main  agents  file\n" +
			"    1       1  docs/guide.md\n" +
			"    0       2  docs/plan.md\n" +
			"    0       1  SKILL.md\n"},
		{"since a day, that day included", []string{"--since", "2026-05-02"}, "3 transcripts, 2 received some of the skill\n" +
			" main  agents  file\n" +
			"    0       2  docs/plan.md\n" +
			"    0       1  SKILL.md\n" +
			"    0       1  docs/guide.md\n"},
		{"a folder that is not there", []string{"--transcripts", filepath.Join(w.home, "nope")}, "0 transcripts, 0 received some of the skill\n" +
			" main  agents  file\n" +
			"    0       0  SKILL.md\n" +
			"    0       0  docs/guide.md\n" +
			"    0       0  docs/plan.md\n"},
	} {
		stdout, stderr, code := w.run(append([]string{"usage-report", skill}, c.args...)...)
		if stdout != c.want || stderr != "" || code != 0 {
			t.Errorf("%s: exit %d, stderr %q\ngot:\n%s\nwant:\n%s", c.name, code, stderr, stdout, c.want)
		}
	}
}

func TestUsageReportRefuses(t *testing.T) {
	w, skill := usageWorld(t)
	empty := auditTemp(t)
	for _, c := range []struct {
		args   []string
		code   int
		stderr string
	}{
		{nil, Usage, "arg"},
		{[]string{skill, "--since", "May"}, Usage, "YYYY-MM-DD"},
		{[]string{empty}, 1, "no Markdown files in " + empty},
	} {
		stdout, stderr, code := w.run(append([]string{"usage-report"}, c.args...)...)
		if stdout != "" || code != c.code || !strings.Contains(stderr, c.stderr) {
			t.Errorf("%q: exit %d (want %d), stdout %q, stderr %q", c.args, code, c.code, stdout, stderr)
		}
	}
}

// A count that leaves out a transcript is not printed as if it were whole.
func TestUsageReportNeedsEveryTranscript(t *testing.T) {
	w, skill := usageWorld(t)
	closed := filepath.Join(w.home, ".claude", "projects", "-repo", "closed.jsonl")
	w.write(closed, "")
	if err := os.Chmod(closed, 0); err != nil {
		t.Fatal(err)
	}
	if file, err := os.Open(closed); err == nil {
		file.Close()
		t.Skip("this user can read every file")
	}
	stdout, stderr, code := w.run("usage-report", skill)
	if stdout != "" || code != 1 || !strings.Contains(stderr, closed) {
		t.Errorf("exit %d, stdout %q, stderr %q", code, stdout, stderr)
	}
}
