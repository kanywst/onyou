package turn

import (
	"fmt"
	"path"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

type task struct {
	done bool
	text string
	line int
}

// Same shape as OpenSpec's own counter: any list marker, any single mark, and
// only x means done. A line that looks like a link is not a task.
var taskRe = regexp.MustCompile(`^\s*(?:[-*+]|\d{1,9}[.)])\s*\[(\s*[^\]\s]?\s*)\](.*)`)

func parseTasks(s string) []task {
	var out []task
	for i, line := range strings.Split(s, "\n") {
		m := taskRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		mark := strings.TrimSpace(m[1])
		if mark != "" && (strings.HasPrefix(m[2], "(") || strings.HasPrefix(m[2], "[")) {
			continue
		}
		out = append(out, task{done: strings.EqualFold(mark, "x"), text: strings.TrimSpace(m[2]), line: i + 1})
	}
	return out
}

func progress(tasks []task) (done, total int) {
	for _, t := range tasks {
		if t.done {
			done++
		}
	}
	return done, len(tasks)
}

var (
	pathRe = regexp.MustCompile(`[\w@.\-\[\]()/+]+/[\w@.\-\[\]()/+]*\.[A-Za-z][A-Za-z0-9]{0,9}\b`)
	// A finished task with one of these may well leave no file behind.
	goneRe = regexp.MustCompile(`(?i)\b(remov|delet|renam|mov(e|ed|ing)\b|drop|replac|migrat|clean|retir|extract)`)
	// The name goes on after the match, as in app.code-workspace or libx.so.1.
	moreRe = regexp.MustCompile(`^[.\-]+\w`)
	idRe   = regexp.MustCompile(`^(?:\*\*)?(T\d+|\d+(?:\.\d+)+)\b`)
)

// taskPaths returns the files a task names, as paths inside the project.
func taskPaths(text string) []string {
	var out []string
	seen := map[string]bool{}
	text = strings.ReplaceAll(text, "](", "   ") // the target of a Markdown link
	for _, loc := range pathRe.FindAllStringIndex(text, -1) {
		raw := text[loc[0]:loc[1]]
		// Part of a glob, a placeholder, a URL, or an absolute or home path.
		if loc[0] > 0 && strings.ContainsRune("*{}<>$~:%", rune(text[loc[0]-1])) {
			continue
		}
		if loc[1] < len(text) && strings.ContainsRune("*{}<>/", rune(text[loc[1]])) {
			continue
		}
		if moreRe.MatchString(text[loc[1]:]) {
			continue
		}
		if !strings.Contains(raw, "]") {
			raw = strings.TrimLeft(raw, "[") // the text of a Markdown link
		}
		raw = strings.TrimPrefix(strings.TrimLeft(raw, "("), "./")
		first, _, _ := strings.Cut(raw, "/")
		if first == "" || first == ".." || strings.Contains(raw, "/..") || strings.Contains(raw, "node_modules/") {
			continue
		}
		// example.com/a.html is an address; .github/x.yml is not.
		if strings.Contains(first[1:], ".") {
			continue
		}
		if c := path.Clean(raw); !seen[c] {
			seen[c] = true
			out = append(out, c)
		}
	}
	return out
}

func label(t task) string {
	if m := idRe.FindStringSubmatch(t.text); m != nil {
		return m[1]
	}
	return fmt.Sprintf("line %d", t.line)
}

// grace keeps an agent that has written a file and not yet ticked its task out of the doubts.
const grace = time.Hour

// doubts compares the ticks in a task file with the files in the repository.
func (p *project) doubts(tasksFile string, tasks []task, now time.Time) []string {
	r := p.repo()
	if r == nil {
		return nil
	}
	var out []string
	dir := filepath.Dir(tasksFile)
	claimed := map[string]bool{}
	for _, t := range tasks {
		if !t.done {
			continue
		}
		for _, f := range taskPaths(t.text) {
			claimed[f] = true
			if !goneRe.MatchString(t.text) && !r.known(f, dir, p.root) {
				out = append(out, fmt.Sprintf("%s is ticked, but %s does not exist", label(t), f))
			}
		}
	}
	planned := r.added(tasksFile)
	if planned.IsZero() {
		return out
	}
	for _, t := range tasks {
		if t.done || goneRe.MatchString(t.text) {
			continue
		}
		files := taskPaths(t.text)
		late := len(files) > 0
		for _, f := range files {
			// A file that an earlier task already made says nothing about this one.
			at := time.Time{}
			if !claimed[f] {
				at = r.added(filepath.Join(p.root, f))
			}
			claimed[f] = true
			if !at.After(planned) || now.Sub(at) < grace {
				late = false
			}
		}
		if late {
			out = append(out, fmt.Sprintf("%s is not ticked, but %s was added after the plan", label(t), strings.Join(files, ", ")))
		}
	}
	return out
}
