package turn

import (
	"encoding/json"
	"fmt"
	"io"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"
)

func WriteJSON(w io.Writer, r Result) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(r)
}

type TextOptions struct {
	All   bool
	Color bool
	Now   time.Time
}

const maxDoubts = 5

// Up to this many specs without a plan in one project are listed one by one.
const maxSpecs = 3

// Work nobody has touched for this long is left out of the list, and counted below it.
const quietAfter = 30 * 24 * time.Hour

func WriteText(w io.Writer, r Result, o TextOptions) error {
	var rows [][]string
	var shown []Item
	finished, quiet := 0, 0
	specs := map[string]int{}
	for _, it := range r.Items {
		if it.Why == specOnly && (it.Last.IsZero() || o.Now.Sub(it.Last) <= quietAfter) {
			specs[it.Path]++
		}
	}
	backlog := map[string]int{}
	var backlogs []string
	for _, it := range r.Items {
		if it.Turn == Done && len(it.Doubts) == 0 && !o.All {
			finished++
			continue
		}
		if !it.Last.IsZero() && o.Now.Sub(it.Last) > quietAfter && !o.All {
			quiet++
			continue
		}
		// Many specs without a plan are a backlog. Listed one by one they would bury the rest.
		if it.Why == specOnly && specs[it.Path] > maxSpecs && !o.All {
			if backlog[it.Path]++; backlog[it.Path] == 1 {
				backlogs = append(backlogs, it.Path)
			}
			continue
		}
		name := it.Project
		if it.Name != it.Project {
			name += "/" + it.Name
		}
		amount := "-"
		if it.Total > 0 {
			amount = fmt.Sprintf("%d/%d", it.Done, it.Total)
		}
		shown = append(shown, it)
		rows = append(rows, []string{strings.ToUpper(string(it.Turn)), clean(name), it.Framework, amount, clean(it.Why), age(o.Now, it.Last)})
	}
	width := make([]int, 6)
	for _, row := range rows {
		for i, c := range row {
			width[i] = max(width[i], utf8.RuneCountInString(c))
		}
	}
	var b strings.Builder
	for n, row := range rows {
		var line strings.Builder
		for i, c := range row {
			pad := strings.Repeat(" ", width[i]-utf8.RuneCountInString(c))
			if i == 0 && o.Color {
				c = paint(shown[n].Turn, c)
			}
			line.WriteString(c + pad + "  ")
		}
		b.WriteString(strings.TrimRight(line.String(), " ") + "\n")
		for i, d := range shown[n].Doubts {
			if i == maxDoubts {
				fmt.Fprintf(&b, "       ? and %d more (--json lists them all)\n", len(shown[n].Doubts)-maxDoubts)
				break
			}
			mark := "?"
			if o.Color {
				mark = "\x1b[31m?\x1b[0m"
			}
			fmt.Fprintf(&b, "       %s %s\n", mark, clean(d))
		}
	}
	if len(r.Items) == 0 {
		b.WriteString("No AI-DLC, OpenSpec or Spec Kit work found.\n")
	}
	for _, path := range backlogs {
		fmt.Fprintf(&b, "%s: %d specs without a plan (--all to list)\n", clean(filepath.Base(path)), backlog[path])
	}
	if finished > 0 {
		fmt.Fprintf(&b, "%d finished (--all to list)\n", finished)
	}
	if quiet > 0 {
		fmt.Fprintf(&b, "%d untouched for 30 days (--all to list)\n", quiet)
	}
	for _, u := range r.Unread {
		fmt.Fprintf(&b, "could not read %s\n", clean(u))
	}
	_, err := io.WriteString(w, b.String())
	return err
}

func paint(t Turn, s string) string {
	switch t {
	case You:
		return "\x1b[1;33m" + s + "\x1b[0m"
	case Done:
		return "\x1b[32m" + s + "\x1b[0m"
	}
	return "\x1b[2m" + s + "\x1b[0m"
}

func age(now, t time.Time) string {
	if t.IsZero() {
		return ""
	}
	switch d := now.Sub(t); {
	case d < time.Minute:
		return "now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	}
}
