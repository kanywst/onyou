package turn

import (
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

func (p *project) openspec() {
	changes := filepath.Join(p.root, "openspec", "changes")
	for _, name := range p.subdirs(changes) {
		if name == "archive" {
			continue
		}
		dir := filepath.Join(changes, name)
		it := Item{Framework: "OpenSpec", Name: name, Turn: Agent, Last: p.repo().lastChange(dir)}
		for _, f := range p.find(dir, "tasks.md") {
			s, ok := p.read(f)
			if !ok {
				continue
			}
			tasks := parseTasks(s)
			done, total := progress(tasks)
			it.Done, it.Total = it.Done+done, it.Total+total
			it.Doubts = append(it.Doubts, p.doubts(f, tasks, time.Now())...)
		}
		switch it.Total {
		case 0:
			it.Turn, it.Why = You, "no tasks yet"
		case it.Done:
			it.Turn, it.Why = You, "every task ticked: review and archive"
		default:
			it.Why = count(it.Total-it.Done, "task") + " left"
		}
		p.add(it)
	}
}

// specOnly is work that has been described and not started.
const specOnly = "spec written, next step: plan"

var (
	featureRe = regexp.MustCompile(`^\d{3,}-`)
	clarifyRe = regexp.MustCompile(`\[NEEDS CLARIFICATION`)
	commentRe = regexp.MustCompile(`(?s)<!--.*?-->`)
)

func (p *project) speckit() {
	specs := filepath.Join(p.root, "specs")
	for _, name := range p.subdirs(specs) {
		if !featureRe.MatchString(name) {
			continue
		}
		dir := filepath.Join(specs, name)
		spec, ok := p.read(filepath.Join(dir, "spec.md"))
		if !ok {
			continue
		}
		it := Item{Framework: "Spec Kit", Name: name, Turn: Agent, Last: p.repo().lastChange(dir)}
		tasksFile := filepath.Join(dir, "tasks.md")
		body, hasTasks := p.read(tasksFile)
		tasks := parseTasks(body)
		it.Done, it.Total = progress(tasks)
		_, hasPlan := p.read(filepath.Join(dir, "plan.md"))
		open := len(clarifyRe.FindAllString(commentRe.ReplaceAllString(spec, ""), -1))
		switch {
		case open > 0 && it.Done == 0:
			it.Turn, it.Why = You, "spec: "+count(open, "point")+" to clarify"
		case !hasTasks && !hasPlan:
			it.Turn, it.Why = You, specOnly
		case !hasTasks:
			it.Turn, it.Why = You, "plan written, next step: tasks"
		case it.Total == 0:
			it.Turn, it.Why = You, "tasks.md has no tasks"
		case it.Done == it.Total:
			it.Turn, it.Why = Done, "every task ticked"
		default:
			it.Why = count(it.Total-it.Done, "task") + " left"
		}
		it.Doubts = p.doubts(tasksFile, tasks, time.Now())
		p.add(it)
	}
}

// clean drops control characters, so a name in someone's repository cannot drive the terminal.
func clean(s string) string {
	return strings.Map(func(r rune) rune {
		if r < 0x20 || (r >= 0x7f && r < 0xa0) || (r >= 0x202a && r <= 0x202e) || (r >= 0x2066 && r <= 0x2069) {
			return -1
		}
		return r
	}, s)
}
