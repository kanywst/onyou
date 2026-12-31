package turn

import (
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

var (
	reproRe = regexp.MustCompile(`(?m)^## Reproduction[ \t]*\r?$`)
	stepRe  = regexp.MustCompile(`(?m)^[ \t]*\d+[.)][ \t]+\S`)
	askRe   = regexp.MustCompile(`\[NEEDS CLARIFICATION[^\]]*\]`)
	checkRe = regexp.MustCompile(`^(pass|fail|skipped|not[- ]run)(?:ed)?(?:$|[ (:,;])`)
)

// bugs reads the reports of Spec Kit's bug extension: assessment.md, then fix.md, then test.md.
func (p *project) bugs() {
	root := filepath.Join(p.root, ".specify", "bugs")
	for _, name := range p.subdirs(root) {
		dir := filepath.Join(root, name)
		unread := len(p.res.Unread)
		assessment, assessed := p.read(filepath.Join(dir, "assessment.md"))
		fix, fixed := p.read(filepath.Join(dir, "fix.md"))
		test, tested := p.read(filepath.Join(dir, "test.md"))
		broken := len(p.res.Unread) > unread
		if !assessed && !fixed && !tested && !broken {
			continue
		}

		// A bug that is taken up again keeps its older reports.
		created, changed := field(assessment, "Created"), field(fix, "Fixed")
		fixed = fixed && !before(changed, created)
		at := field(test, "Tested")
		tested = tested && !before(at, created) && !before(at, changed)

		it := Item{Framework: "Spec Kit", Name: name, Turn: You, Last: p.repo().lastChange(dir)}
		switch {
		case broken:
			it.Why = "a report could not be read"
		// Nothing gets fixed after this verdict, so a fix beside it is from an earlier round.
		case field(assessment, "Verdict") == "invalid":
			it.Turn, it.Why = Done, "not a bug"
		case tested:
			switch field(test, "Result") {
			case "verified":
				it.Turn, it.Why = Done, "fix verified"
				if how := unreproduced(assessment, test); how != "" {
					it.Doubts = []string{"test.md says verified, but the reproduction " + how}
				}
			case "partial":
				it.Why = "fix only partly verified"
			case "failed":
				it.Why = "fix failed its test, next step: assess again"
			default:
				it.Why = "test.md has no result"
			}
		case fixed:
			switch field(fix, "Status") {
			case "applied":
				it.Why = "fix applied, next step: test"
			case "partial":
				it.Why = "fix partly applied"
			case "not-applied":
				it.Why = "fix not applied"
			default:
				it.Why = "fix.md has no status"
			}
		default:
			open := len(clarifyRe.FindAllString(commentRe.ReplaceAllString(assessment, ""), -1))
			switch verdict := field(assessment, "Verdict"); {
			case open > 0:
				it.Why = count(open, "point") + " to clarify"
			case verdict != "valid" && verdict != "likely valid, needs reproduction":
				it.Why = "assessment.md has no verdict"
			default:
				it.Why = "assessed, next step: fix"
			}
		}
		it.Why = "bug: " + it.Why
		p.add(it)
	}
}

// field returns the value of a "- **Name**: value" line in lower case.
func field(report, name string) string {
	for line := range strings.Lines(report) {
		if v, ok := strings.CutPrefix(strings.TrimSpace(line), "- **"+name+"**:"); ok {
			return plain(v)
		}
	}
	return ""
}

func plain(s string) string {
	return strings.ToLower(strings.Trim(s, " \t\r\n*`"))
}

// before compares two dates, or their days when one has no time. It is false
// when a date is missing, so a report is only set aside on evidence.
func before(a, b string) bool {
	ta, errA := time.Parse(time.RFC3339, strings.ToUpper(a))
	tb, errB := time.Parse(time.RFC3339, strings.ToUpper(b))
	if errA == nil && errB == nil {
		return ta.Before(tb)
	}
	da, errA := time.Parse(time.DateOnly, a[:min(len(a), 10)])
	db, errB := time.Parse(time.DateOnly, b[:min(len(b), 10)])
	return errA == nil && errB == nil && da.Before(db)
}

// unreproduced says what became of the reproduction when the assessment lists
// steps and no reproduction in the test passed.
func unreproduced(assessment, test string) string {
	loc := reproRe.FindStringIndex(assessment)
	if loc == nil {
		return ""
	}
	if steps, _, _ := strings.Cut(assessment[loc[1]:], "\n## "); !stepRe.MatchString(askRe.ReplaceAllString(steps, "")) {
		return ""
	}
	how := ""
	for line := range strings.Lines(test) {
		cells := strings.Split(line, "|")
		if len(cells) < 3 || !strings.HasPrefix(plain(cells[1]), "reproduction") {
			continue
		}
		// The command may contain a |, so the result is not always in the same column.
		for _, c := range cells[2:] {
			m := checkRe.FindStringSubmatch(plain(c))
			if m == nil {
				continue
			}
			switch m[1] {
			case "pass":
				return ""
			case "skipped":
				how = "was skipped"
			case "fail":
				how = "failed"
			default:
				how = "was not run"
			}
			break
		}
	}
	return how
}
