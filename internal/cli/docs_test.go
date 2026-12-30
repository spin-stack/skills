package cli

import (
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

// The skill's documents are how an agent learns a command exists. A command they do not name is
// never run, and a name they give that is not a command fails in the agent's hands.
func TestTheSkillNamesEveryCommandAndOnlyCommands(t *testing.T) {
	var have []string
	for _, c := range newRoot(System()).Commands() {
		have = append(have, c.Name())
	}
	slices.Sort(have)

	named := map[string]bool{}
	call := regexp.MustCompile(`scripts/capataz ([a-z][a-z-]*)`)
	err := filepath.WalkDir("../../plugins/capataz/skills/partieron", func(path string, d fs.DirEntry, err error) error {
		if err != nil || !strings.HasSuffix(path, ".md") {
			return err
		}
		text, err := os.ReadFile(path)
		for _, m := range call.FindAllStringSubmatch(string(text), -1) {
			named[m[1]] = true
		}
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	var want []string
	for name := range named {
		want = append(want, name)
	}
	slices.Sort(want)
	if !slices.Equal(have, want) {
		t.Fatalf("the program has %v, the skill names %v", have, want)
	}
}
