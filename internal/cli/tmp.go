package cli

import (
	"cmp"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/spf13/cobra"
)

// diskTemp is the folder for temporary files, and whether it is another than the one in use
// because that one is memory. Files in memory count against every program's memory, and a full
// /tmp has ended every session on the machine.
func diskTemp(env *Env) (dir string, moved bool, err error) {
	inUse := cmp.Or(env.Getenv("TMPDIR"), "/tmp")
	if !env.OnMemory(inUse) {
		return inUse, false, nil
	}
	cache := cmp.Or(env.Getenv("XDG_CACHE_HOME"), filepath.Join(env.Getenv("HOME"), ".cache"))
	for _, base := range []string{"/var/tmp", cache} {
		if !isFolder(base) || env.OnMemory(base) {
			continue
		}
		dir = filepath.Join(base, fmt.Sprintf("capataz-%d", os.Getuid()))
		if err := os.MkdirAll(dir, 0o700); err == nil {
			return dir, true, nil
		}
	}
	return "", false, &Exit{Code: 1, Text: "tmp: " + inUse + " is memory, and neither /var/tmp nor " + cache + " is a folder on disk"}
}

func newTmp(env *Env) *cobra.Command {
	return &cobra.Command{
		Use:   "tmp",
		Short: "Print a folder on disk for temporary files",
		Long: `Print a folder on disk for temporary files, and make it if it is not there.

It is the folder in use (TMPDIR, or /tmp) unless that one is memory. Then it is a folder of this
user under /var/tmp, or under the cache folder where /var/tmp is memory too.

  export TMPDIR=$(capataz tmp)`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			dir, _, err := diskTemp(env)
			if err != nil {
				return err
			}
			fmt.Fprintln(env.Stdout, dir)
			return nil
		},
	}
}

// A path that starts at /tmp, and not /var/tmp or a name that only ends in tmp.
var tmpPath = regexp.MustCompile(`(^|[^A-Za-z0-9_.~/-])/tmp(/|$|[^A-Za-z0-9_.-])`)

var (
	shellParts = regexp.MustCompile(`[;&|\n]+`)
	assignment = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*=`)
	makesTemp  = regexp.MustCompile(`(^|[^A-Za-z0-9_-])mktemp($|[^A-Za-z0-9_-])`)
	// Programs that look at a file or remove it. Anything else that names /tmp may fill it.
	onlyLooks = map[string]bool{
		"ls": true, "cat": true, "head": true, "tail": true, "stat": true, "df": true, "du": true,
		"wc": true, "file": true, "test": true, "[": true, "grep": true, "rg": true, "diff": true,
		"readlink": true, "realpath": true, "findmnt": true, "mountpoint": true,
		"rm": true, "rmdir": true,
	}
)

// fillsTmp says whether a shell command may write under /tmp. tempUnset: mktemp would go there.
func fillsTmp(command string, tempUnset bool) bool {
	for _, part := range shellParts.Split(command, -1) {
		words := strings.Fields(part)
		for len(words) > 0 && (assignment.MatchString(words[0]) || words[0] == "sudo") {
			words = words[1:]
		}
		if len(words) == 0 {
			continue
		}
		if tempUnset && makesTemp.MatchString(part) {
			return true
		}
		if tmpPath.MatchString(part) && (strings.Contains(part, ">") || !onlyLooks[filepath.Base(words[0])]) {
			return true
		}
	}
	return false
}

func newGuard(env *Env) *cobra.Command {
	return &cobra.Command{
		Use:   "guard",
		Short: "Refuse a tool call that would write under a /tmp that is memory",
		Long: `Refuse a tool call that would write under a /tmp that is memory.

The plugin's hook runs it before a shell command or a file is written, with the call as JSON on
the standard input. It ends with 2 and says where to write instead, which the host shows to the
agent in place of running the call. Where /tmp is on disk it allows everything.`,
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, args []string) error {
			if !env.OnMemory("/tmp") {
				return nil
			}
			var call struct {
				Input struct {
					Command  string `json:"command"`
					File     string `json:"file_path"`
					Notebook string `json:"notebook_path"`
				} `json:"tool_input"`
			}
			// A call this cannot read is not one it knows to be harmful.
			if json.NewDecoder(env.Stdin).Decode(&call) != nil {
				return nil
			}
			tempUnset := env.OnMemory(cmp.Or(env.Getenv("TMPDIR"), "/tmp"))
			file := filepath.Clean(cmp.Or(call.Input.File, call.Input.Notebook, "."))
			if file != "/tmp" && !strings.HasPrefix(file, "/tmp/") && !fillsTmp(call.Input.Command, tempUnset) {
				return nil
			}
			dir, _, err := diskTemp(env)
			if err != nil {
				return &Exit{Code: 2, Text: "capataz: /tmp is memory on this machine, and filling it ends every session. Write to a folder on disk."}
			}
			return &Exit{Code: 2, Text: "capataz: /tmp is memory on this machine, and filling it ends every session. Write under " +
				dir + " instead (export TMPDIR=" + dir + " for programs that choose their own place)."}
		},
	}
}
