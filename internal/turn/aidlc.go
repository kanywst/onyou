package turn

import (
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"time"
)

var (
	stageRe  = regexp.MustCompile(`(?m)^- \[([ xX?RS-])\] ([a-z0-9][a-z0-9-]*)(?: — (EXECUTE|SKIP))?`)
	statusRe = regexp.MustCompile(`(?m)^- \*\*Status\*\*: *(\S+)`)
	parkedRe = regexp.MustCompile(`(?m)^- \*\*Parked\*\*:[ \t]*\S`)
	answerRe = regexp.MustCompile(`(?m)^\[Answer\]:[ \t]*\r?$`)
	fieldRe  = regexp.MustCompile(`(?m)^\*\*(Timestamp|Event|Stage|Direction|Target)\*\*: *(\S+)`)
	datedRe  = regexp.MustCompile(`^\d{6}-`)
)

func (p *project) aidlc() {
	spaces := filepath.Join(p.root, "aidlc", "spaces")
	for _, space := range p.subdirs(spaces) {
		intents := filepath.Join(spaces, space, "intents")
		for _, name := range p.subdirs(intents) {
			dir := filepath.Join(intents, name)
			if state, ok := p.read(filepath.Join(dir, "aidlc-state.md")); ok {
				p.intent(dir, name, state)
			}
		}
	}
}

func (p *project) intent(dir, name, state string) {
	it := Item{Framework: "AI-DLC", Name: datedRe.ReplaceAllString(name, ""), Turn: Agent}
	status := ""
	if m := statusRe.FindStringSubmatch(state); m != nil {
		status = m[1]
	}
	if status == "Archived" {
		return
	}

	current, mark := "", ""
	marks := map[string]string{}
	var order []string
	for _, m := range stageRe.FindAllStringSubmatch(state, -1) {
		box, stage, plan := m[1], m[2], m[3]
		order = append(order, stage)
		if plan == "SKIP" || box == "S" {
			continue
		}
		marks[stage] = box
		it.Total++
		switch box {
		case "x", "X":
			it.Done++
		case "?", "R", "-":
			// An open gate wins: it is the one thing that cannot move without a person.
			if current == "" || box == "?" {
				current, mark = stage, box
			}
		}
	}
	if it.Total == 0 {
		p.res.Unread = append(p.res.Unread, filepath.Join(dir, "aidlc-state.md")+": no stage list found")
		return
	}

	switch {
	case status == "Completed":
		it.Turn, it.Why = Done, "workflow completed"
	case mark == "?":
		it.Turn, it.Why = You, current+": waiting for your approval"
	case current != "":
		it.Why = current
		if mark == "R" {
			it.Why += ": revising after your feedback"
		}
		if n := p.unanswered(dir, current); n > 0 {
			it.Turn, it.Why = You, fmt.Sprintf("%s: %s to answer", current, count(n, "question"))
		}
	default:
		it.Why = "between stages"
	}
	// Parked work stays where it is until a person resumes it.
	if it.Turn == Agent && parkedRe.MatchString(state) {
		it.Turn, it.Why = You, it.Why+": parked until you resume it"
	}

	completed, last := p.audit(dir, order)
	it.Last = last
	if completed != nil {
		for _, m := range stageRe.FindAllStringSubmatch(state, -1) {
			box, known := marks[m[2]]
			if !known {
				continue
			}
			ticked := box == "x" || box == "X"
			if ticked && !completed[m[2]] {
				it.Doubts = append(it.Doubts, m[2]+" is ticked, but the audit log has no completion for it")
			}
			if !ticked && completed[m[2]] {
				it.Doubts = append(it.Doubts, m[2]+" is not ticked, but the audit log says it was completed")
			}
		}
	}
	p.add(it)
}

func (p *project) unanswered(dir, stage string) int {
	n := 0
	for _, f := range p.find(dir, stage+"-questions.md") {
		if s, ok := p.read(f); ok {
			n += len(answerRe.FindAllString(s, -1))
		}
	}
	return n
}

// audit returns the stages whose latest event is a completion, and the time of
// the last event. The map is nil when there is no log to compare with. A jump
// back reopens its target and every later stage in order.
func (p *project) audit(dir string, order []string) (map[string]bool, time.Time) {
	var last time.Time
	files, err := os.ReadDir(filepath.Join(dir, "audit"))
	if err != nil {
		return nil, last
	}
	type event struct {
		at   time.Time
		done bool
	}
	latest := map[string]event{}
	set := func(stage string, e event) {
		// On a tie the later row in the log wins.
		if old, ok := latest[stage]; !ok || !e.at.Before(old.at) {
			latest[stage] = e
		}
	}
	any := false
	for _, f := range files {
		if filepath.Ext(f.Name()) != ".md" {
			continue
		}
		s, ok := p.read(filepath.Join(dir, "audit", f.Name()))
		if !ok {
			return nil, last
		}
		for _, block := range strings.Split(s, "\n---") {
			var kind, stage, direction, target string
			var at time.Time
			for _, m := range fieldRe.FindAllStringSubmatch(block, -1) {
				switch m[1] {
				case "Timestamp":
					at, _ = time.Parse(time.RFC3339, m[2])
				case "Event":
					kind = m[2]
				case "Stage":
					stage = m[2]
				case "Direction":
					direction = m[2]
				case "Target":
					target = m[2]
				}
			}
			if at.After(last) {
				last = at
			}
			if kind == "STAGE_JUMPED" && strings.EqualFold(direction, "backward") {
				if i := slices.Index(order, target); i >= 0 {
					for _, s := range order[i:] {
						set(s, event{at, false})
					}
				}
				continue
			}
			if stage == "" || (kind != "STAGE_COMPLETED" && kind != "STAGE_STARTED") {
				continue
			}
			any = true
			set(stage, event{at, kind == "STAGE_COMPLETED"})
		}
	}
	if !any {
		return nil, last
	}
	completed := map[string]bool{}
	for stage, e := range latest {
		completed[stage] = e.done
	}
	return completed, last
}
