package cli

import (
	"bytes"
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"
	"sync"
	"time"
	"unicode/utf16"
	"unicode/utf8"

	"github.com/spf13/cobra"
)

func newUsageReport(env *Env) *cobra.Command {
	var since, transcripts string
	cmd := &cobra.Command{
		Use:                   "usage-report <skill folder> [--since YYYY-MM-DD] [--transcripts DIR]",
		DisableFlagsInUseLine: true,
		Short:                 "Which files of a skill reach the agents",
		Long: `Which files of a skill reach the agents.

Reads this user's Claude Code transcripts and counts, for each Markdown file of the skill, the main
sessions and the agents in which its text appeared, however it was opened. Prints counts and file
names, never what a transcript says. An opened file was not necessarily followed.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if _, err := time.Parse(time.DateOnly, since); since != "" && err != nil {
				return &Exit{Code: Usage, Text: "--since takes a day as YYYY-MM-DD, not " + since}
			}
			return usageReport(cmd.Context(), env, args[0], since, cmp.Or(transcripts, projectsFolder(env)))
		},
	}
	cmd.Flags().StringVar(&since, "since", "", "leave out the transcripts last changed before this `day`")
	cmd.Flags().StringVar(&transcripts, "transcripts", "", "the `folder` to read (default ~/.claude/projects)")
	return cmd
}

func usageReport(ctx context.Context, env *Env, skill, since, transcripts string) error {
	marks, err := skillMarks(skill)
	if err != nil {
		return &Exit{Code: 1, Text: err.Error()}
	}
	if len(marks) == 0 {
		return &Exit{Code: 1, Text: "no Markdown files in " + skill}
	}
	files := slices.DeleteFunc(filesUnder(transcripts, ".jsonl"), func(f foundFile) bool {
		return f.info.ModTime().Format(time.DateOnly) < since
	})
	// The largest first, so that no worker is left alone with one at the end.
	slices.SortFunc(files, func(a, b foundFile) int { return cmp.Compare(b.info.Size(), a.info.Size()) })

	type count struct{ main, agents int }
	counts := map[string]*count{}
	for name := range marks {
		counts[name] = &count{}
	}
	received := 0
	var failure error
	var mu sync.Mutex
	inParallel(ctx, min(6, runtime.GOMAXPROCS(0)), len(files), func(i int) {
		// Only what an agent received. What it wrote, such as an edit of the skill, is no use.
		seen, err := mentioned(ctx, files[i].path, []byte(`"type":"user"`), marks)
		agent := slices.Contains(strings.Split(files[i].path, string(filepath.Separator)), "subagents")
		mu.Lock()
		defer mu.Unlock()
		failure = cmp.Or(failure, err)
		if len(seen) > 0 {
			received++
		}
		for _, name := range seen {
			if agent {
				counts[name].agents++
			} else {
				counts[name].main++
			}
		}
	})
	if err := stoppedBySignal(ctx); err != nil {
		return err
	}
	if failure != nil {
		return &Exit{Code: 1, Text: failure.Error()}
	}

	names := make([]string, 0, len(counts))
	for name := range counts {
		names = append(names, name)
	}
	slices.SortFunc(names, func(a, b string) int {
		return cmp.Or(cmp.Compare(counts[b].main+counts[b].agents, counts[a].main+counts[a].agents), cmp.Compare(a, b))
	})
	fmt.Fprintf(env.Stdout, "%d transcripts, %d received some of the skill\n", len(files), received)
	fmt.Fprintf(env.Stdout, "%5s %7s  file\n", "main", "agents")
	for _, name := range names {
		fmt.Fprintf(env.Stdout, "%5d %7d  %s\n", counts[name].main, counts[name].agents, name)
	}
	return nil
}

// skillMarks finds, for each Markdown file of a skill, its longest line that no other file of the
// skill has, as JSON writes it. A file without such a line of 40 characters or more has no mark.
func skillMarks(skill string) (map[string]spellings, error) {
	texts := map[string]string{}
	for _, file := range filesUnder(skill, ".md") {
		text, err := os.ReadFile(file.path)
		if err != nil {
			return nil, err
		}
		name, err := filepath.Rel(skill, file.path)
		if err != nil {
			return nil, err
		}
		texts[name] = strings.ReplaceAll(string(text), "\r", "\n")
	}
	marks := map[string]spellings{}
	for name, text := range texts {
		if strings.HasPrefix(text, "---\n") {
			if _, body, ok := strings.Cut(text, "\n---\n"); ok {
				text = body
			}
		}
		lines := strings.FieldsFunc(text, func(r rune) bool { return strings.ContainsRune("\n\v\f\x1c\x1d\x1e\u0085\u2028\u2029", r) })
		for i, line := range lines {
			lines[i] = strings.TrimSpace(line)
		}
		slices.SortStableFunc(lines, func(a, b string) int {
			return cmp.Compare(utf8.RuneCountInString(b), utf8.RuneCountInString(a))
		})
		for _, line := range lines {
			if utf8.RuneCountInString(line) < 40 {
				break
			}
			if !inAnother(texts, name, line) {
				marks[name] = jsonSpellings(line)
				break
			}
		}
	}
	return marks, nil
}

func inAnother(texts map[string]string, name, line string) bool {
	for other, text := range texts {
		if other != name && strings.Contains(text, line) {
			return true
		}
	}
	return false
}

// jsonSpellings is a text inside a JSON string: with its characters as they are, and with those
// outside ASCII escaped, when there are any.
func jsonSpellings(text string) spellings {
	var quoted bytes.Buffer
	encoder := json.NewEncoder(&quoted)
	encoder.SetEscapeHTML(false)
	_ = encoder.Encode(text) // a string always has an encoding
	raw := bytes.TrimSuffix(bytes.TrimPrefix(quoted.Bytes(), []byte(`"`)), []byte("\"\n"))

	var ascii []byte
	for _, r := range string(raw) {
		if r < 0x7f {
			ascii = append(ascii, byte(r))
			continue
		}
		for _, unit := range utf16.AppendRune(nil, r) {
			ascii = fmt.Appendf(ascii, `\u%04x`, unit)
		}
	}
	if bytes.Equal(raw, ascii) {
		return spellings{raw}
	}
	return spellings{raw, ascii}
}
