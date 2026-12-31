// Package turn reads the records that spec-driven frameworks leave in a
// repository and says whose turn it is. It only reads.
package turn

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

type Turn string

const (
	You   Turn = "you"
	Agent Turn = "agent"
	Done  Turn = "done"
)

// Item is one piece of work: an AI-DLC intent, an OpenSpec change, or a Spec Kit feature or bug.
type Item struct {
	Project   string `json:"project"`
	Path      string `json:"path"`
	Framework string `json:"framework"`
	Name      string `json:"name"`
	Turn      Turn   `json:"turn"`
	Why       string `json:"why"`
	Done      int    `json:"done"`
	Total     int    `json:"total"`
	// Doubts are places where the record and the repository disagree.
	Doubts []string  `json:"doubts"`
	Last   time.Time `json:"last_activity,omitzero"`
}

type Result struct {
	Items []Item `json:"items"`
	// Unread lists what could not be read, so that silence never looks like "nothing to do".
	Unread []string `json:"unread"`
}

func (r Result) NeedsYou() bool {
	for _, it := range r.Items {
		if it.Turn == You || len(it.Doubts) > 0 {
			return true
		}
	}
	return len(r.Unread) > 0
}

var skipDirs = map[string]bool{
	"node_modules": true, "vendor": true, "Library": true, "testdata": true, "dist": true, "target": true,
}

// Scan looks for projects under dirs, at most depth folders down.
func Scan(dirs []string, depth int) (Result, error) {
	res := Result{Items: []Item{}, Unread: []string{}}
	seen := map[string]int{}
	for _, dir := range dirs {
		root, err := filepath.Abs(dir)
		if err != nil {
			return res, err
		}
		// Git reports resolved paths, so compare against resolved paths.
		if root, err = filepath.EvalSymlinks(root); err != nil {
			return res, err
		}
		if st, err := os.Stat(root); err != nil {
			return res, err
		} else if !st.IsDir() {
			return res, fmt.Errorf("%s is not a folder", dir)
		}
		res.walk(root, depth, seen)
	}
	sort.SliceStable(res.Items, func(i, j int) bool {
		a, b := res.Items[i], res.Items[j]
		if ra, rb := rank(a), rank(b); ra != rb {
			return ra < rb
		}
		if a.Path != b.Path {
			return a.Path < b.Path
		}
		return a.Name < b.Name
	})
	return res, nil
}

func rank(it Item) int {
	switch {
	case it.Turn == You:
		return 0
	case len(it.Doubts) > 0:
		return 1
	case it.Turn == Agent:
		return 2
	}
	return 3
}

func (r *Result) unread(path string, err error) {
	r.Unread = append(r.Unread, fmt.Sprintf("%s: %v", path, cause(err)))
}

func cause(err error) error {
	var pe *fs.PathError
	if errors.As(err, &pe) {
		return pe.Err
	}
	return err
}

func (r *Result) walk(dir string, depth int, seen map[string]int) {
	// Another argument may have reached dir with fewer folders left to go down.
	before, visited := seen[dir]
	if visited && before >= depth {
		return
	}
	seen[dir] = depth
	if !visited {
		r.project(dir)
	}
	if depth <= 0 {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		if !visited || before <= 0 {
			r.unread(dir, err)
		}
		return
	}
	for _, e := range entries {
		// Symlinks are not folders here, so a link loop cannot trap the walk.
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") && !skipDirs[e.Name()] {
			r.walk(filepath.Join(dir, e.Name()), depth-1, seen)
		}
	}
}

func (r *Result) project(root string) {
	p := &project{root: root, res: r}
	p.aidlc()
	p.openspec()
	p.speckit()
	p.bugs()
}

type project struct {
	root string
	res  *Result
	git  *repo
}

func (p *project) repo() *repo {
	if p.git == nil {
		p.git = openRepo(p.root)
	}
	return p.git
}

func (p *project) add(it Item) {
	it.Project, it.Path = filepath.Base(p.root), p.root
	if it.Doubts == nil {
		it.Doubts = []string{}
	}
	p.res.Items = append(p.res.Items, it)
}

// read returns the file, or "" and false. A missing file is normal; any other failure is reported.
func (p *project) read(path string) (string, bool) {
	b, err := os.ReadFile(path)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			p.res.unread(path, err)
		}
		return "", false
	}
	return string(b), true
}

func (p *project) subdirs(path string) []string {
	entries, err := os.ReadDir(path)
	if err != nil {
		if !errors.Is(err, fs.ErrNotExist) {
			p.res.unread(path, err)
		}
		return nil
	}
	var out []string
	for _, e := range entries {
		if e.IsDir() && !strings.HasPrefix(e.Name(), ".") {
			out = append(out, e.Name())
		}
	}
	return out
}

// find returns the files called name anywhere under dir.
func (p *project) find(dir, name string) []string {
	var out []string
	_ = filepath.WalkDir(dir, func(path string, d fs.DirEntry, err error) error {
		if err != nil {
			p.res.unread(path, err)
			return nil
		}
		if d.Type().IsRegular() && d.Name() == name {
			out = append(out, path)
		}
		return nil
	})
	return out
}

func count(n int, one string) string {
	if n == 1 {
		return "1 " + one
	}
	return fmt.Sprintf("%d %ss", n, one)
}
