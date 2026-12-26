package turn

import (
	"crypto/sha1" //nolint:gosec // git's own object id, not a security check
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

type repo struct {
	top   string
	files map[string]bool   // every path and every tail of it that starts at a folder
	head  map[string]string // path to blob id in HEAD
}

func git(dir string, args ...string) (string, bool) {
	// Settings in the scanned repository must not start programs or take locks.
	base := []string{"-C", dir, "--no-optional-locks", "-c", "core.fsmonitor=false", "-c", "log.showSignature=false"}
	// check-ignore takes path names, not pathspecs, and refuses this option.
	if args[0] != "check-ignore" {
		base = append(base, "--literal-pathspecs")
	}
	cmd := exec.Command("git", append(base, args...)...)
	// A hook or an alias may have pointed git at another repository.
	for _, kv := range os.Environ() {
		if !strings.HasPrefix(kv, "GIT_") {
			cmd.Env = append(cmd.Env, kv)
		}
	}
	// Never fetch missing objects of a partial clone.
	cmd.Env = append(cmd.Env, "GIT_NO_LAZY_FETCH=1", "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.Output()
	return string(out), err == nil
}

// RepoRoot returns the top of the repository dir is in, or dir itself.
func RepoRoot(dir string) string {
	if out, ok := git(dir, "rev-parse", "--show-toplevel"); ok {
		return strings.TrimRight(out, "\r\n")
	}
	return dir
}

// openRepo returns nil when root is not in a git repository.
func openRepo(root string) *repo {
	top, ok := git(root, "rev-parse", "--show-toplevel")
	if !ok {
		return nil
	}
	r := &repo{top: strings.TrimRight(top, "\r\n"), files: map[string]bool{}, head: map[string]string{}}
	tree, _ := git(r.top, "ls-tree", "-r", "-z", "HEAD")
	for _, row := range strings.Split(tree, "\x00") {
		if meta, name, ok := strings.Cut(row, "\t"); ok {
			r.head[name] = meta[strings.LastIndex(meta, " ")+1:]
		}
	}
	list, _ := git(r.top, "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	for _, f := range strings.Split(list, "\x00") {
		if _, err := os.Lstat(filepath.Join(r.top, f)); f == "" || err != nil {
			continue // still in the index, gone from disk
		}
		for {
			r.files[f] = true
			_, rest, more := strings.Cut(f, "/")
			if !more {
				break
			}
			f = rest
		}
	}
	return r
}

// known is generous, because a wrong doubt costs more than a missed one. A task
// may name a path from its own folder, the project, the top of the repository or
// a package inside it. A file that moved, that git ignores, or that was removed
// later does not make the tick false either.
func (r *repo) known(f string, bases ...string) bool {
	if r.files[f] || r.files[path.Base(f)] {
		return true
	}
	// Local settings such as .tool/config.yml are often never committed.
	if strings.HasPrefix(f, ".") && !strings.HasPrefix(f, ".github/") {
		return true
	}
	var full []string
	for _, base := range append(bases, r.top) {
		p := filepath.Join(base, f)
		if _, err := os.Lstat(p); err == nil {
			return true
		}
		full = append(full, p)
	}
	if _, ignored := git(r.top, append([]string{"check-ignore", "--"}, full...)...); ignored {
		return true
	}
	out, ok := git(r.top, append([]string{"log", "--all", "-1", "--format=%h", "--"}, full...)...)
	return !ok || out != ""
}

// added is when the file was first committed, or its modification time when it
// is not committed. Zero when it does not exist.
func (r *repo) added(file string) time.Time {
	st, err := os.Stat(file)
	if err != nil {
		return time.Time{}
	}
	out, ok := git(r.top, "log", "--diff-filter=A", "--format=%ct", "--", file)
	if !ok {
		return time.Time{}
	}
	if lines := strings.Fields(out); len(lines) > 0 {
		return unix(lines[len(lines)-1])
	}
	return st.ModTime()
}

// lastChange is the newest of the last commit in dir and the edits on top of it.
// Plain modification times would not do: a fresh clone sets them all to now.
func (r *repo) lastChange(dir string) time.Time {
	var last time.Time
	if r != nil {
		if out, ok := git(r.top, "log", "-1", "--format=%ct", "--", dir); ok {
			last = unix(strings.TrimSpace(out))
		}
	}
	_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err == nil && d.Type().IsRegular() {
			if st, err := d.Info(); err == nil && st.ModTime().After(last) && !r.committed(path) {
				last = st.ModTime()
			}
		}
		return nil // an unreadable file only makes the age less exact
	})
	return last
}

// committed says whether the file on disk is the one in HEAD.
func (r *repo) committed(file string) bool {
	if r == nil {
		return false
	}
	rel, err := filepath.Rel(r.top, file)
	if err != nil {
		return false
	}
	want, ok := r.head[filepath.ToSlash(rel)]
	if !ok {
		return false
	}
	b, err := os.ReadFile(file)
	if err != nil {
		return false
	}
	h := sha1.New()
	if len(want) == 2*sha256.Size {
		h = sha256.New()
	}
	fmt.Fprintf(h, "blob %d\x00", len(b))
	h.Write(b)
	return hex.EncodeToString(h.Sum(nil)) == want
}

func unix(s string) time.Time {
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return time.Time{}
	}
	return time.Unix(n, 0)
}
