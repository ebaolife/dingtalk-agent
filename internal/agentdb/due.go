package agentdb

import (
	"strings"
	"time"
)

// Due states of an open todo, relative to today.
const (
	DueOverdue = "overdue" // the due date has passed
	DueToday   = "today"
	DueSoon    = "soon" // due within the next DueSoonDays days
)

// DueSoonDays is how far ahead a due date counts as "soon".
const DueSoonDays = 2

// dueLayouts are the date forms accepted for due dates; the AI is asked for
// YYYY-MM-DD but people and models also write the others.
var dueLayouts = []string{"2006-01-02", "2006/01/02", "2006.01.02", "2006-1-2", "2006/1/2"}

// ParseDue reads a due date, ignoring any time of day after it. ok is false
// for free text such as "下周" or an empty string.
func ParseDue(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	if i := strings.IndexAny(s, " T"); i > 0 {
		s = s[:i]
	}
	for _, l := range dueLayouts {
		if t, err := time.ParseInLocation(l, s, time.Local); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

// NormalizeDue rewrites a recognizable date as YYYY-MM-DD, so due dates sort
// and compare as text; anything else is kept as written.
func NormalizeDue(s string) string {
	if t, ok := ParseDue(s); ok {
		return t.Format(time.DateOnly)
	}
	return strings.TrimSpace(s)
}

// DueState classifies due against the day of now: DueOverdue, DueToday,
// DueSoon or "" (no date, or further away). days is how many days remain
// (negative when overdue).
func DueState(due string, now time.Time) (state string, days int) {
	d, ok := ParseDue(due)
	if !ok {
		return "", 0
	}
	today := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	days = int(d.Sub(today).Round(time.Hour).Hours() / 24)
	switch {
	case days < 0:
		return DueOverdue, days
	case days == 0:
		return DueToday, 0
	case days <= DueSoonDays:
		return DueSoon, days
	}
	return "", days
}

// withDueState fills DueState/DueDays of open todos.
func withDueState(ts []Todo, now time.Time) {
	for i := range ts {
		if ts[i].Status == "open" {
			ts[i].DueState, ts[i].DueDays = DueState(ts[i].Due, now)
		}
	}
}

// DueCounts summarizes the due dates of open todos.
type DueCounts struct {
	Overdue int `json:"overdue"`
	Today   int `json:"today"`
	Soon    int `json:"soon"`
}

// CountDue counts open todos by due state.
func CountDue(ts []Todo) DueCounts {
	var c DueCounts
	for _, t := range ts {
		switch t.DueState {
		case DueOverdue:
			c.Overdue++
		case DueToday:
			c.Today++
		case DueSoon:
			c.Soon++
		}
	}
	return c
}
