package agentdb

import (
	"path/filepath"
	"testing"
	"time"
)

func TestDueState(t *testing.T) {
	now := time.Date(2026, 12, 5, 15, 30, 0, 0, time.Local)
	cases := []struct {
		due   string
		state string
		days  int
	}{
		{"2026-12-03", DueOverdue, -2},
		{"2026-12-04", DueOverdue, -1},
		{"2026-12-05", DueToday, 0},
		{"2026/12/05 18:00", DueToday, 0},
		{"2026-12-06", DueSoon, 1},
		{"2026-12-07", DueSoon, 2},
		{"2026-12-08", "", 3},
		{"2027-1-2", "", 28},
		{"下周", "", 0},
		{"", "", 0},
	}
	for _, c := range cases {
		state, days := DueState(c.due, now)
		if state != c.state || days != c.days {
			t.Errorf("DueState(%q) = %q, %d; want %q, %d", c.due, state, days, c.state, c.days)
		}
	}
}

func TestNormalizeDue(t *testing.T) {
	for in, want := range map[string]string{
		"2026/12/5":        "2026-12-05",
		" 2026-12-05 ":     "2026-12-05",
		"2026-12-05T09:00": "2026-12-05",
		"本周五":              "本周五",
	} {
		if got := NormalizeDue(in); got != want {
			t.Errorf("NormalizeDue(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestListTodosDueFilter(t *testing.T) {
	db, err := Open(filepath.Join(t.TempDir(), "a.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	day := func(n int) string { return time.Now().AddDate(0, 0, n).Format("2006/01/02") }
	db.UpsertTodos([]Todo{
		{Title: "昨天到期", Due: day(-1)},
		{Title: "三天前到期", Due: day(-3)},
		{Title: "今天到期", Due: day(0)},
		{Title: "下周到期", Due: day(7)},
		{Title: "没有日期"},
	})
	due, err := db.ListTodos(TodoFilter{Due: "due"})
	if err != nil {
		t.Fatal(err)
	}
	var titles []string
	for _, td := range due {
		titles = append(titles, td.Title)
	}
	if len(due) != 3 || titles[0] != "三天前到期" || titles[2] != "今天到期" {
		t.Fatalf("due todos = %v", titles)
	}
	if due[0].DueState != DueOverdue || due[0].DueDays != -3 || len(due[0].Due) != len("2006-01-02") {
		t.Fatalf("first = %+v", due[0])
	}
	all, _ := db.ListTodos(TodoFilter{})
	if c := CountDue(all); c.Overdue != 2 || c.Today != 1 || c.Soon != 0 {
		t.Fatalf("counts = %+v", c)
	}
	if over, _ := db.ListTodos(TodoFilter{Due: DueOverdue, Limit: 1}); len(over) != 1 || over[0].Title != "三天前到期" {
		t.Fatalf("overdue with limit = %+v", over)
	}
}
