package turn

import (
	"bytes"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

type fixture struct {
	t    *testing.T
	root string
}

func newRepo(t *testing.T) fixture {
	f := fixture{t, filepath.Join(t.TempDir(), "app")}
	if err := os.MkdirAll(f.root, 0o755); err != nil {
		t.Fatal(err)
	}
	f.git(0, "init", "-q")
	return f
}

func (f fixture) write(name, body string) {
	f.t.Helper()
	p := filepath.Join(f.root, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		f.t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
		f.t.Fatal(err)
	}
}

// git runs with a commit date hoursAgo in the past.
func (f fixture) git(hoursAgo int, args ...string) {
	f.t.Helper()
	cmd := exec.Command("git", append([]string{"-C", f.root, "-c", "user.name=t", "-c", "user.email=t@example.com", "-c", "commit.gpgsign=false", "-c", "core.hooksPath=/dev/null", "-c", "maintenance.auto=false"}, args...)...)
	at := time.Now().Add(-time.Duration(hoursAgo) * time.Hour).Format(time.RFC3339)
	cmd.Env = append(os.Environ(), "GIT_COMMITTER_DATE="+at, "GIT_AUTHOR_DATE="+at)
	if out, err := cmd.CombinedOutput(); err != nil {
		f.t.Fatalf("git %v: %v\n%s", args, err, out)
	}
}

func (f fixture) commit(hoursAgo int) {
	f.t.Helper()
	f.git(hoursAgo, "add", "-A")
	f.git(hoursAgo, "commit", "-qm", "x")
}

func (f fixture) scan() Result {
	f.t.Helper()
	r, err := Scan([]string{f.root}, 4)
	if err != nil {
		f.t.Fatal(err)
	}
	return r
}

func (f fixture) one() Item {
	f.t.Helper()
	r := f.scan()
	if len(r.Items) != 1 {
		f.t.Fatalf("want 1 item, got %+v", r)
	}
	return r.Items[0]
}

const intentDir = "aidlc/spaces/default/intents/260101-shop/"

func state(status string, lines ...string) string {
	return "## Phase Progress\n- **Inception**: Active\n\n## Stage Progress\n" +
		"<!-- [ ] not started, [?] awaiting approval -->\n" + strings.Join(lines, "\n") +
		"\n\n## Current Status\n- **Status**: " + status + "\n"
}

func event(at, kind, stage string) string {
	return "\n## x\n**Timestamp**: " + at + "\n**Event**: " + kind + "\n**Stage**: " + stage + "\n\n---\n"
}

func TestAIDLCTurn(t *testing.T) {
	base := []string{"- [x] intent-capture — EXECUTE", "- [ ] market-research — SKIP", "- [S] mockups — EXECUTE"}
	for _, c := range []struct {
		name, status, stage string
		turn                Turn
		why                 string
	}{
		{"gate open", "Running", "- [?] design — EXECUTE", You, "design: waiting for your approval"},
		{"working", "Running", "- [-] design — EXECUTE", Agent, "design"},
		{"revising", "Running", "- [R] design — EXECUTE", Agent, "design: revising after your feedback"},
		{"between", "Running", "- [ ] design — EXECUTE", Agent, "between stages"},
		{"finished", "Completed", "- [x] design — EXECUTE", Done, "workflow completed"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newRepo(t)
			f.write(intentDir+"aidlc-state.md", state(c.status, append(base, c.stage)...))
			it := f.one()
			if it.Turn != c.turn || it.Why != c.why || it.Name != "shop" || it.Total != 2 {
				t.Errorf("got %+v", it)
			}
		})
	}
}

func TestAIDLCQuestions(t *testing.T) {
	f := newRepo(t)
	f.write(intentDir+"aidlc-state.md", state("Running", "- [-] design — EXECUTE"))
	f.write(intentDir+"inception/design/design-questions.md", "## Q1\n[Answer]: A\n## Q2\n[Answer]:\n## Q3\n[Answer]: \n")
	f.write(intentDir+"inception/other/other-questions.md", "[Answer]:\n")
	if it := f.one(); it.Turn != You || it.Why != "design: 2 questions to answer" {
		t.Errorf("got %+v", it)
	}
}

func TestAIDLCAuditDisagrees(t *testing.T) {
	f := newRepo(t)
	f.write(intentDir+"aidlc-state.md", state("Running",
		"- [x] a — EXECUTE", "- [x] b — EXECUTE", "- [-] c — EXECUTE", "- [-] d — EXECUTE"))
	f.write(intentDir+"audit/one.md",
		event("2026-01-01T00:00:00Z", "STAGE_COMPLETED", "a")+
			event("2026-01-01T01:00:00Z", "STAGE_COMPLETED", "c")+
			event("2026-01-01T02:00:00Z", "STAGE_COMPLETED", "d")+
			event("2026-01-01T03:00:00Z", "STAGE_STARTED", "d")) // d was reopened
	it := f.one()
	want := []string{
		"b is ticked, but the audit log has no completion for it",
		"c is not ticked, but the audit log says it was completed",
	}
	if !reflect.DeepEqual(it.Doubts, want) {
		t.Errorf("got %q", it.Doubts)
	}
	if it.Last.UTC().Hour() != 3 {
		t.Errorf("last = %v", it.Last)
	}
}

func TestAIDLCArchivedAndBroken(t *testing.T) {
	f := newRepo(t)
	f.write(intentDir+"aidlc-state.md", state("Archived", "- [-] a — EXECUTE"))
	f.write("aidlc/spaces/default/intents/260102-odd/aidlc-state.md", "# something else\n")
	r := f.scan()
	if len(r.Items) != 0 || len(r.Unread) != 1 || !r.NeedsYou() {
		t.Errorf("got %+v", r)
	}
}

func TestOpenSpec(t *testing.T) {
	for _, c := range []struct {
		tasks string
		turn  Turn
		why   string
	}{
		{"- [x] 1.1 a\n- [ ] 1.2 b\n", Agent, "1 task left"},
		{"- [x] 1.1 a\n- [X] 1.2 b\n", You, "every task ticked: review and archive"},
		{"# Tasks\n", You, "no tasks yet"},
	} {
		f := newRepo(t)
		f.write("openspec/changes/add-x/tasks.md", c.tasks)
		f.write("openspec/changes/archive/old/tasks.md", "- [ ] never\n")
		if it := f.one(); it.Turn != c.turn || it.Why != c.why {
			t.Errorf("%q: got %+v", c.tasks, it)
		}
	}
}

func TestSpecKit(t *testing.T) {
	const d = "specs/001-login/"
	for _, c := range []struct {
		files map[string]string
		turn  Turn
		why   string
	}{
		{map[string]string{"spec.md": "ok <!-- [NEEDS CLARIFICATION: sample] -->"}, You, "spec written, next step: plan"},
		{map[string]string{"spec.md": "[NEEDS CLARIFICATION: who?]"}, You, "spec: 1 point to clarify"},
		{map[string]string{"spec.md": "", "plan.md": ""}, You, "plan written, next step: tasks"},
		{map[string]string{"spec.md": "", "plan.md": "", "tasks.md": "- [ ] T001 a"}, Agent, "1 task left"},
		{map[string]string{"spec.md": "", "plan.md": "", "tasks.md": "- [x] T001 a"}, Done, "every task ticked"},
	} {
		f := newRepo(t)
		for name, body := range c.files {
			f.write(d+name, body)
		}
		f.write("specs/notes/spec.md", "not a feature")
		if it := f.one(); it.Turn != c.turn || it.Why != c.why {
			t.Errorf("%v: got %+v", c.files, it)
		}
	}
}

func TestSpecKitBugs(t *testing.T) {
	const d = ".specify/bugs/login-crash/"
	assessment := func(verdict, rest string) string {
		return "# Bug Assessment: x\n\n- **Created**: 2027-01-02\n- **Verdict**: " + verdict + "\n\n" + rest
	}
	fix := func(status string) string {
		return "# Bug Fix: x\n\n- **Fixed**: 2027-01-02\n- **Status**: " + status + "\n"
	}
	test := func(result, row string) string {
		return "# Bug Verification: x\n\n- **Tested**: 2027-01-02T10:00:00Z\n- **Result**: " + result + "\n\n" +
			"| Check | Command / Action | Result | Notes |\n| --- | --- | --- | --- |\n" + row + "\n"
	}
	const steps = "## Reproduction\n\n1. Send an empty password\n\n## Root Cause Hypothesis\n"
	valid := assessment("valid", steps)
	for name, c := range map[string]struct {
		files map[string]string
		turn  Turn
		why   string
		doubt string
	}{
		"assessed":         {map[string]string{"assessment.md": valid}, You, "bug: assessed, next step: fix", ""},
		"likely":           {map[string]string{"assessment.md": assessment("likely valid, needs reproduction", "")}, You, "bug: assessed, next step: fix", ""},
		"open points":      {map[string]string{"assessment.md": assessment("valid", "- [NEEDS CLARIFICATION: a]\n- [NEEDS CLARIFICATION: b]")}, You, "bug: 2 points to clarify", ""},
		"only questions":   {map[string]string{"assessment.md": "- [NEEDS CLARIFICATION: a]"}, You, "bug: 1 point to clarify", ""},
		"not a bug":        {map[string]string{"assessment.md": assessment("**Invalid**", "")}, Done, "bug: not a bug", ""},
		"template":         {map[string]string{"assessment.md": assessment("valid | likely valid, needs reproduction | invalid", "")}, You, "bug: assessment.md has no verdict", ""},
		"applied":          {map[string]string{"assessment.md": valid, "fix.md": fix("applied")}, You, "bug: fix applied, next step: test", ""},
		"partial fix":      {map[string]string{"assessment.md": valid, "fix.md": fix("partial")}, You, "bug: fix partly applied", ""},
		"no fix":           {map[string]string{"assessment.md": valid, "fix.md": fix("not-applied")}, You, "bug: fix not applied", ""},
		"no status":        {map[string]string{"assessment.md": valid, "fix.md": "done"}, You, "bug: fix.md has no status", ""},
		"verified":         {map[string]string{"assessment.md": valid, "fix.md": fix("applied"), "test.md": test("verified", "| Reproduction (post-fix) | `x` | pass | |")}, Done, "bug: fix verified", ""},
		"partial test":     {map[string]string{"assessment.md": valid, "fix.md": fix("applied"), "test.md": test("partial", "")}, You, "bug: fix only partly verified", ""},
		"failed":           {map[string]string{"assessment.md": valid, "fix.md": fix("applied"), "test.md": test("failed", "")}, You, "bug: fix failed its test, next step: assess again", ""},
		"no result":        {map[string]string{"assessment.md": valid, "fix.md": fix("applied"), "test.md": test("verified | partial | failed", "")}, You, "bug: test.md has no result", ""},
		"assessed anew":    {map[string]string{"assessment.md": strings.Replace(valid, "01-02", "01-03", 1), "fix.md": fix("applied"), "test.md": test("verified", "")}, You, "bug: assessed, next step: fix", ""},
		"same day":         {map[string]string{"assessment.md": strings.Replace(valid, "01-02", "01-02T21:00:00+09:00", 1), "fix.md": strings.Replace(fix("applied"), "01-02", "01-02T09:00:00Z", 1), "test.md": test("verified", "")}, You, "bug: assessed, next step: fix", ""},
		"fixed anew":       {map[string]string{"assessment.md": valid, "fix.md": strings.Replace(fix("applied"), "01-02", "01-03", 1), "test.md": test("verified", "")}, You, "bug: fix applied, next step: test", ""},
		"skipped":          {map[string]string{"assessment.md": valid, "fix.md": fix("applied"), "test.md": test("verified", "| Reproduction (post-fix) | `a | b` | skipped | no host |")}, Done, "bug: fix verified", "test.md says verified, but the reproduction was skipped"},
		"not run":          {map[string]string{"assessment.md": valid, "fix.md": fix("applied"), "test.md": test("verified", "| Reproduction (post-fix) | x | not-run | |")}, Done, "bug: fix verified", "test.md says verified, but the reproduction was not run"},
		"still there":      {map[string]string{"assessment.md": valid, "fix.md": fix("applied"), "test.md": test("verified", "| Reproduction (post-fix) | x | fail | |")}, Done, "bug: fix verified", "test.md says verified, but the reproduction failed"},
		"crlf":             {map[string]string{"assessment.md": strings.ReplaceAll(valid, "\n", "\r\n"), "fix.md": fix("applied"), "test.md": test("verified", "| Reproduction (post-fix) | x | skipped | |")}, Done, "bug: fix verified", "test.md says verified, but the reproduction was skipped"},
		"steps unknown":    {map[string]string{"assessment.md": assessment("valid", "## Reproduction\n\n1. [NEEDS CLARIFICATION: no steps]\n\nNone.\n"), "fix.md": fix("applied"), "test.md": test("verified", "| Reproduction (post-fix) | x | skipped | |")}, Done, "bug: fix verified", ""},
		"one passed":       {map[string]string{"assessment.md": valid, "fix.md": fix("applied"), "test.md": test("verified", "| Reproduction (pre-fix) | x | fail | |\n| Reproduction (post-fix) | x | pass | fail |")}, Done, "bug: fix verified", ""},
		"remark":           {map[string]string{"assessment.md": valid, "fix.md": fix("applied"), "test.md": test("verified", "| **Reproduction (post-fix)** | x | Skipped (needs production) | |")}, Done, "bug: fix verified", "test.md says verified, but the reproduction was skipped"},
		"no bug after all": {map[string]string{"assessment.md": assessment("invalid", ""), "fix.md": fix("not-applied")}, Done, "bug: not a bug", ""},
		"no steps":         {map[string]string{"assessment.md": assessment("valid", "## Reproduction\n\nUnknown.\n\n## Suspected Code Paths\n\n1. x"), "fix.md": fix("applied"), "test.md": test("verified", "| Reproduction (post-fix) | x | skipped | |")}, Done, "bug: fix verified", ""},
	} {
		t.Run(name, func(t *testing.T) {
			f := newRepo(t)
			for name, body := range c.files {
				f.write(d+name, body)
			}
			f.write(".specify/bugs/empty/notes.md", "not a report")
			it := f.one()
			if it.Turn != c.turn || it.Why != c.why || it.Name != "login-crash" || it.Framework != "Spec Kit" {
				t.Errorf("got %+v", it)
			}
			if got := strings.Join(it.Doubts, "\n"); got != c.doubt {
				t.Errorf("doubts: got %q, want %q", got, c.doubt)
			}
		})
	}

	f := newRepo(t)
	f.write(d+"assessment.md/x", "a folder, so it cannot be read")
	f.write(d+"fix.md", fix("applied"))
	f.write(d+"test.md", test("verified", ""))
	r := f.scan()
	if len(r.Unread) != 1 || len(r.Items) != 1 || r.Items[0].Turn != You || r.Items[0].Why != "bug: a report could not be read" {
		t.Errorf("unreadable report: got %+v", r)
	}
}

func TestDoubts(t *testing.T) {
	f := newRepo(t)
	f.write("src/gone.go", "x")
	f.write("pkg/api/src/deep.go", "x")
	f.write("src/before.go", "x")
	f.commit(50)
	f.write("specs/001-a/spec.md", "")
	f.write("specs/001-a/plan.md", "")
	f.write("specs/001-a/tasks.md", strings.Join([]string{
		"- [x] T001 Create src/made.go",
		"- [x] T002 Create `src/missing.go`",            // the false tick
		"- [x] T003 Write src/gone.go",                  // existed once
		"- [x] T004 Remove src/legacy.go",               // a file that should be absent
		"- [x] T005 Fix src/deep.go",                    // relative to a package
		"- [x] T006 Read https://example.com/a/b.html",  // not a file
		"- [x] T007 Copy ../other/x.go and /etc/a.conf", // outside
		"- [x] T014 Read .tool/local.yml",               // local settings
		"- [ ] T008 Create src/late.go",                 // done, not ticked
		"- [ ] T009 Extend src/made.go",                 // made by T001
		"- [ ] T010 Extend src/before.go",               // older than the plan
		"- [ ] T011 Create src/fresh.go",                // just written
		"- [ ] T012 Create src/todo.go",                 // honest
		"- [ ] T013 Create src/late2.go and src/todo2.go",
	}, "\n"))
	f.commit(40)
	f.write("src/made.go", "x")
	f.write("src/late.go", "x")
	f.write("src/late2.go", "x")
	f.git(30, "rm", "-q", "src/gone.go")
	f.commit(30)
	f.write("src/fresh.go", "x")

	want := []string{
		"T002 is ticked, but src/missing.go does not exist",
		"T008 is not ticked, but src/late.go was added after the plan",
	}
	if got := f.one().Doubts; !reflect.DeepEqual(got, want) {
		t.Errorf("got  %q\nwant %q", got, want)
	}
}

func TestNoGitNoDoubts(t *testing.T) {
	f := fixture{t, t.TempDir()}
	f.write("openspec/changes/a/tasks.md", "- [x] 1.1 Create src/missing.go\n- [ ] 1.2 b\n")
	if it := f.one(); len(it.Doubts) != 0 || it.Last.IsZero() {
		t.Errorf("got %+v", it)
	}
}

// A fresh clone writes every file now. The age must still come from the commits.
func TestAgeOfAClone(t *testing.T) {
	f := newRepo(t)
	f.write("openspec/changes/a/tasks.md", "- [ ] 1.1 b\n")
	f.commit(100)
	link := filepath.Join(t.TempDir(), "link")
	if err := os.Symlink(f.root, link); err != nil {
		t.Fatal(err)
	}
	age := func() time.Duration {
		r, err := Scan([]string{link}, 4)
		if err != nil || len(r.Items) != 1 {
			t.Fatalf("%+v %v", r, err)
		}
		return time.Since(r.Items[0].Last)
	}
	if got := age(); got < 99*time.Hour {
		t.Errorf("committed 100h ago, reported %v", got)
	}
	f.write("openspec/changes/a/tasks.md", "- [x] 1.1 b\n")
	if got := age(); got > time.Hour {
		t.Errorf("edited now, reported %v", got)
	}
}

func TestParseTasks(t *testing.T) {
	in := "- [ ] a\n  * [x] b\n1. [X] c\r\n+ [~] d\n- [] e\n- [A](https://x.y)\n- [doc](./d.md)\ntext [x] no\n"
	done, total := progress(parseTasks(in))
	if done != 2 || total != 5 {
		t.Errorf("got %d/%d", done, total)
	}
}

func TestTaskPaths(t *testing.T) {
	for in, want := range map[string][]string{
		"in src/a/b.go, and `lib/c.ts`.":        {"src/a/b.go", "lib/c.ts"},
		"edit app/users/[id]/page.tsx":          {"app/users/[id]/page.tsx"},
		"CI in .github/workflows/ci.yml":        {".github/workflows/ci.yml"},
		"all of src/*.go and src/{a,b}.go":      nil,
		"~/x/y.go $HOME/a.go github.com/a/b.go": nil,
		"src/../../x.go":                        nil,
		"and/or, 1/2.5x":                        nil,
	} {
		if got := taskPaths(in); !reflect.DeepEqual(got, want) {
			t.Errorf("%q: got %q, want %q", in, got, want)
		}
	}
}

// A repository's own git settings must not start a program.
func TestHostileGitConfig(t *testing.T) {
	f := newRepo(t)
	mark := filepath.Join(t.TempDir(), "ran")
	script := filepath.Join(t.TempDir(), "x.sh")
	if err := os.WriteFile(script, []byte("#!/bin/sh\ntouch "+mark+"\n"), 0o755); err != nil {
		t.Fatal(err)
	}
	f.write("openspec/changes/a/tasks.md", "- [x] 1.1 Create src/a.go\n- [ ] 1.2 b\n")
	f.commit(5)
	f.git(0, "config", "core.fsmonitor", script)
	f.git(0, "config", "core.pager", script)
	f.git(0, "config", "diff.external", script)
	f.write("openspec/changes/a/tasks.md", "- [x] 1.1 Create src/a.go\n- [ ] 1.2 c\n")
	f.one()
	if _, err := os.Stat(mark); err == nil {
		t.Error("a program from the repository's git config ran")
	}
}

func TestText(t *testing.T) {
	now := time.Now()
	r := Result{Items: []Item{
		{Project: "a", Name: "x\x1b[31m", Framework: "OpenSpec", Turn: You, Why: "w", Done: 1, Total: 2, Last: now.Add(-3 * time.Hour), Doubts: []string{"d"}},
		{Project: "b", Name: "b", Framework: "Spec Kit", Turn: Done, Why: "w"},
		{Project: "c", Name: "c", Framework: "Spec Kit", Turn: You, Why: "w", Last: now.Add(-31 * 24 * time.Hour)},
	}}
	var b bytes.Buffer
	if err := WriteText(&b, r, TextOptions{Now: now}); err != nil {
		t.Fatal(err)
	}
	want := "YOU  a/x[31m  OpenSpec  1/2  w  3h ago\n       ? d\n1 finished (--all to list)\n1 untouched for 30 days (--all to list)\n"
	if b.String() != want {
		t.Errorf("got  %q\nwant %q", b.String(), want)
	}
}

func TestSpecBacklog(t *testing.T) {
	now := time.Now()
	item := func(path string, n int) (out []Item) {
		for range n {
			out = append(out, Item{Project: filepath.Base(path), Path: path, Name: "s", Framework: "Spec Kit", Turn: You, Why: specOnly, Last: now})
		}
		return out
	}
	r := Result{Items: append(item("/x/few", 3), item("/x/many", 4)...)}
	for all, want := range map[bool][2]int{false: {3, 1}, true: {7, 0}} {
		var b bytes.Buffer
		if err := WriteText(&b, r, TextOptions{All: all, Now: now}); err != nil {
			t.Fatal(err)
		}
		got := [2]int{strings.Count(b.String(), "YOU "), strings.Count(b.String(), "many: 4 specs without a plan")}
		if got != want {
			t.Errorf("all=%v: got %v, want %v\n%s", all, got, want, b.String())
		}
	}
}

func TestReadOnly(t *testing.T) {
	f := newRepo(t)
	f.write("openspec/changes/a/tasks.md", "- [ ] 1.1 b\n")
	f.commit(5)
	before := snapshot(t, f.root)
	f.scan()
	if after := snapshot(t, f.root); !reflect.DeepEqual(before, after) {
		t.Error("the scan changed the repository")
	}
}

func snapshot(t *testing.T, root string) map[string]time.Time {
	out := map[string]time.Time{}
	err := filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		st, err := d.Info()
		out[p] = st.ModTime()
		return err
	})
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestAIDLCParked(t *testing.T) {
	for _, c := range []struct {
		name, parked, stage string
		turn                Turn
		why                 string
	}{
		{"parked", " 2026-01-01T00:00:00Z", "- [-] design — EXECUTE", You, "design: parked until you resume it"},
		{"gate wins", " 2026-01-01T00:00:00Z", "- [?] design — EXECUTE", You, "design: waiting for your approval"},
		{"empty field", "", "- [-] design — EXECUTE", Agent, "design"},
	} {
		t.Run(c.name, func(t *testing.T) {
			f := newRepo(t)
			f.write(intentDir+"aidlc-state.md", "## Runtime State\n- **Parked**:"+c.parked+"\n\n"+state("Running", c.stage))
			if it := f.one(); it.Turn != c.turn || it.Why != c.why {
				t.Errorf("got %+v", it)
			}
		})
	}
}

func TestAIDLCJumpBack(t *testing.T) {
	jump := "\n## Stage Jump\n**Timestamp**: 2026-01-01T03:00:00Z\n**Event**: STAGE_JUMPED\n**Direction**: BACKWARD\n**Source**: d\n**Target**: b\n\n---\n"
	f := newRepo(t)
	f.write(intentDir+"aidlc-state.md", state("Running",
		"- [ ] a — EXECUTE", "- [-] b — EXECUTE", "- [ ] c — EXECUTE", "- [ ] d — EXECUTE"))
	f.write(intentDir+"audit/one.md",
		event("2026-01-01T00:00:00Z", "STAGE_COMPLETED", "a")+
			event("2026-01-01T01:00:00Z", "STAGE_COMPLETED", "b")+
			event("2026-01-01T02:00:00Z", "STAGE_COMPLETED", "c")+
			jump+event("2026-01-01T03:00:00Z", "STAGE_STARTED", "b"))
	want := []string{"a is not ticked, but the audit log says it was completed"} // a is before the target
	if got := f.one().Doubts; !reflect.DeepEqual(got, want) {
		t.Errorf("got %q", got)
	}
}

func TestScanOverlappingFolders(t *testing.T) {
	f := newRepo(t)
	f.write("a/b/c/d/e/openspec/changes/x/tasks.md", "- [ ] 1.1 b\n")
	a := filepath.Join(f.root, "a")
	for _, dirs := range [][]string{{a}, {a, f.root}, {f.root, a}} {
		if r, err := Scan(dirs, 4); err != nil || len(r.Items) != 1 {
			t.Errorf("%q: want 1 item, got %+v, %v", dirs, r.Items, err)
		}
	}
}

func TestTickedPathsThatRaiseNoDoubt(t *testing.T) {
	f := newRepo(t)
	for _, name := range []string{"src/gone.go", "ide/app.code-workspace", "lib/libx.so.1", "App/App.dev.entitlements"} {
		f.write(name, "x")
	}
	f.write(".gitignore", "gen/\n")
	f.commit(50)
	f.git(45, "rm", "-q", "src/gone.go")
	f.write("openspec/changes/x/tasks.md", "- [x] 1.1 Create [src/gone.go](../../../src/gone.go)\n"+
		"- [x] 1.2 Add ide/app.code-workspace\n- [x] 1.3 Add lib/libx.so.1\n- [x] 1.4 Add App/App.dev.entitlements\n"+
		"- [x] 1.5 Generate gen/a.go\n- [x] 1.6 Create src/never.go\n")
	f.commit(40)
	want := []string{"1.6 is ticked, but src/never.go does not exist"}
	if got := f.one().Doubts; !reflect.DeepEqual(got, want) {
		t.Errorf("got %q", got)
	}
}
