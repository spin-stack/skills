package cli

// Reading the Claude Code transcripts, which can be thousands of files and gigabytes: a line at a
// time, from a few files at once.

import (
	"bufio"
	"bytes"
	"context"
	"io/fs"
	"maps"
	"math"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"sync/atomic"
	"time"
	"unicode/utf16"
)

// projectsFolder is where Claude Code keeps the transcripts, a folder for each project.
func projectsFolder(env *Env) string {
	return filepath.Join(env.Getenv("HOME"), ".claude", "projects")
}

// projectName is the name Claude Code gives the folder of a project: its path with a dash for every
// character that is not an ASCII letter or digit. It counts characters as JavaScript does.
func projectName(path string) string {
	var name strings.Builder
	for _, unit := range utf16.Encode([]rune(path)) {
		switch {
		case unit >= 'a' && unit <= 'z', unit >= 'A' && unit <= 'Z', unit >= '0' && unit <= '9':
			name.WriteByte(byte(unit))
		default:
			name.WriteByte('-')
		}
	}
	return name.String()
}

type foundFile struct {
	path string
	info fs.FileInfo
}

// filesUnder lists the files with a suffix at any depth of a folder. What cannot be listed is left out.
func filesUnder(folder, suffix string) []foundFile {
	var found []foundFile
	// A DirFS follows the folder itself when it is a link, which filepath.WalkDir does not.
	_ = fs.WalkDir(os.DirFS(folder), ".", func(name string, _ fs.DirEntry, err error) error {
		if err != nil || !strings.HasSuffix(name, suffix) {
			return nil
		}
		path := filepath.Join(folder, name)
		if info, err := os.Stat(path); err == nil && info.Mode().IsRegular() {
			found = append(found, foundFile{path, info})
		}
		return nil
	})
	return found
}

// inParallel calls do for each index below n, lowest first, from a few workers.
func inParallel(ctx context.Context, workers, n int, do func(i int)) {
	var next atomic.Int64
	var wait sync.WaitGroup
	for range workers {
		wait.Go(func() {
			for ctx.Err() == nil {
				i := int(next.Add(1)) - 1
				if i >= n {
					return
				}
				do(i)
			}
		})
	}
	wait.Wait()
}

// spellings are the forms in which one thing may appear in a transcript.
type spellings [][]byte

func (s spellings) in(line []byte) bool {
	return slices.ContainsFunc(s, func(form []byte) bool { return bytes.Contains(line, form) })
}

// mentioned names the wanted things that appear in a file, in the lines that contain only.
func mentioned(ctx context.Context, path string, only []byte, wanted map[string]spellings) ([]string, error) {
	file, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	missing := maps.Clone(wanted)
	var seen []string
	lines := bufio.NewScanner(file)
	lines.Buffer(make([]byte, 256<<10), math.MaxInt)
	for len(missing) > 0 && ctx.Err() == nil && lines.Scan() {
		if !bytes.Contains(lines.Bytes(), only) {
			continue
		}
		for name, forms := range missing {
			if forms.in(lines.Bytes()) {
				seen = append(seen, name)
				delete(missing, name)
			}
		}
	}
	return seen, lines.Err()
}

// lastUsed is the day of the newest transcript under a folder that names each path, or a file in it.
// A path that no transcript names is not in the answer.
func lastUsed(ctx context.Context, folder string, paths []string) map[string]string {
	files := filesUnder(folder, ".jsonl")
	slices.SortStableFunc(files, func(a, b foundFile) int { return b.info.ModTime().Compare(a.info.ModTime()) })

	var mu sync.Mutex
	newest := map[string]int{} // the index in files
	inParallel(ctx, 6, len(files), func(i int) {
		wanted := map[string]spellings{}
		mu.Lock()
		for _, path := range paths {
			if n, ok := newest[path]; !ok || n > i {
				wanted[path] = spellings{[]byte(path + "/"), []byte(path + `"`)}
			}
		}
		mu.Unlock()
		if len(wanted) == 0 {
			return
		}
		seen, _ := mentioned(ctx, files[i].path, nil, wanted)
		mu.Lock()
		defer mu.Unlock()
		for _, path := range seen {
			if n, ok := newest[path]; !ok || n > i {
				newest[path] = i
			}
		}
	})

	days := map[string]string{}
	for path, i := range newest {
		days[path] = files[i].info.ModTime().Format(time.DateOnly)
	}
	return days
}
