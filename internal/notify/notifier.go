package notify

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/qqshow/dingtalk-agent/internal/agentdb"
	"github.com/qqshow/dingtalk-agent/internal/config"
	"github.com/qqshow/dingtalk-agent/internal/store"
)

// Notification kinds.
const (
	KindMessage = "message"
	KindTodo    = "todo"
	KindTest    = "test"
)

// Notification is one desktop notification. Route is the page to open when
// it is clicked (a hash route of the web UI, e.g. #/chat/<cid>).
type Notification struct {
	ID    int64  `json:"id"`
	Kind  string `json:"kind"`
	Title string `json:"title"`
	Body  string `json:"body"`
	Route string `json:"route"`
	Time  string `json:"time"`
}

const (
	// CheckEvery is how often DingTalk's files are checked for changes.
	CheckEvery = time.Minute
	// MaxAge: older messages never notify, e.g. ones that arrived while the
	// program was not running.
	MaxAge = 30 * time.Minute
	// keepRecent notifications are kept for the web page (browser mode).
	keepRecent = 50
)

// Source is what the notifier reads: the syncer and the store.
type Source interface {
	SyncIfChanged() (bool, error)
	Snapshot() (*store.Snapshot, error)
}

// Notifier checks for new messages and due todos every CheckEvery and hands
// the notifications to Show.
type Notifier struct {
	cfg   *config.Config
	src   Source
	todos *agentdb.DB
	// Show displays a notification natively; nil leaves them to the web page
	// (Recent).
	Show func(Notification)
	now  func() time.Time

	mu     sync.Mutex
	st     state
	recent []Notification
	nextID int64
}

// state is persisted to data/notify_state.json.
type state struct {
	LastMS   int64  `json:"last_ms"`  // newest message time already checked
	TodoDay  string `json:"todo_day"` // day the todo reminder last ran
	Snapshot string `json:"snapshot"` // snapshot last checked
}

func New(cfg *config.Config, src Source, todos *agentdb.DB) *Notifier {
	n := &Notifier{cfg: cfg, src: src, todos: todos, now: time.Now}
	if b, err := os.ReadFile(n.statePath()); err == nil {
		json.Unmarshal(b, &n.st)
	}
	return n
}

func (n *Notifier) statePath() string { return filepath.Join(n.cfg.DataDir, "notify_state.json") }

func (n *Notifier) save() {
	b, _ := json.MarshalIndent(n.st, "", "  ")
	tmp := n.statePath() + ".tmp"
	if os.WriteFile(tmp, b, 0o644) == nil {
		os.Rename(tmp, n.statePath())
	}
}

// Run checks every CheckEvery until ctx is done.
func (n *Notifier) Run(ctx context.Context) {
	go func() {
		// Let the startup sync finish first.
		select {
		case <-ctx.Done():
			return
		case <-time.After(20 * time.Second):
		}
		t := time.NewTicker(CheckEvery)
		defer t.Stop()
		for {
			n.Tick()
			select {
			case <-ctx.Done():
				return
			case <-t.C:
			}
		}
	}()
}

// Tick syncs if DingTalk's data changed, then notifies new messages and,
// once a day, due todos.
func (n *Notifier) Tick() {
	rules := n.cfg.Notify()
	if rules.Enabled {
		if _, err := n.src.SyncIfChanged(); err != nil {
			slog.Warn("notify: sync", "err", err)
		}
		if s, err := n.src.Snapshot(); err == nil {
			n.checkMessages(s, rules)
		}
	}
	if rules.Todo {
		n.checkTodos(rules)
	}
}

// checkMessages notifies messages newer than the last check in a snapshot
// not checked yet.
func (n *Notifier) checkMessages(s *store.Snapshot, rules config.NotifyConfig) {
	n.mu.Lock()
	last, seen := n.st.LastMS, n.st.Snapshot
	n.mu.Unlock()
	if s.Path == seen {
		return
	}
	latest := s.LatestMessageTime()
	from := max(last+1, n.now().Add(-MaxAge).UnixMilli())
	var alerts []Alert
	if last > 0 && latest >= from { // the first run only records where it starts
		msgs, err := s.Range(store.RangeQuery{From: from, To: latest + 1, Limit: 500})
		if err != nil {
			slog.Warn("notify: read new messages", "err", err)
			return
		}
		alerts = Match(msgs, s.ConvByID, rules)
	}
	n.mu.Lock()
	n.st.LastMS, n.st.Snapshot = max(last, latest), s.Path
	n.save()
	n.mu.Unlock()
	for _, x := range Build(alerts) {
		n.emit(x)
	}
}

// checkTodos reminds once a day, from rules.TodoTime on, of open todos that
// are overdue or due today.
func (n *Notifier) checkTodos(rules config.NotifyConfig) {
	now := n.now()
	day := now.Format(time.DateOnly)
	at, err := time.ParseInLocation(time.DateOnly+" 15:04", day+" "+rules.TodoTime, time.Local)
	if err != nil || now.Before(at) {
		return
	}
	n.mu.Lock()
	done := n.st.TodoDay == day
	if !done {
		n.st.TodoDay = day
		n.save()
	}
	n.mu.Unlock()
	if done {
		return
	}
	due, err := n.todos.ListTodos(agentdb.TodoFilter{Due: "due"})
	if err != nil {
		slog.Warn("notify: list todos", "err", err)
		return
	}
	if x, ok := TodoNotification(due); ok {
		n.emit(x)
	}
}

// TodoNotification summarizes overdue and due-today todos; ok is false when
// there are none.
func TodoNotification(due []agentdb.Todo) (Notification, bool) {
	if len(due) == 0 {
		return Notification{}, false
	}
	c := agentdb.CountDue(due)
	var counts []string
	if c.Overdue > 0 {
		counts = append(counts, fmt.Sprintf("%d 项已逾期", c.Overdue))
	}
	if c.Today > 0 {
		counts = append(counts, fmt.Sprintf("%d 项今天到期", c.Today))
	}
	var titles []string
	for _, t := range due {
		if len(titles) == 3 {
			titles = append(titles, "…")
			break
		}
		titles = append(titles, t.Title)
	}
	return Notification{Kind: KindTodo, Title: "待办提醒：" + strings.Join(counts, "，"),
		Body: strings.Join(titles, "；"), Route: "#/todos?due=due"}, true
}

// Test shows a sample notification.
func (n *Notifier) Test() Notification {
	return n.emit(Notification{Kind: KindTest, Title: "钉钉助手", Body: "通知已开启：有新消息时会这样提醒你", Route: "#/settings"})
}

func (n *Notifier) emit(x Notification) Notification {
	n.mu.Lock()
	n.nextID++
	x.ID = n.nextID
	x.Time = n.now().Format(time.DateTime)
	n.recent = append(n.recent, x)
	if len(n.recent) > keepRecent {
		n.recent = n.recent[len(n.recent)-keepRecent:]
	}
	n.mu.Unlock()
	slog.Info("notify", "kind", x.Kind, "title", x.Title)
	if n.Show != nil {
		n.Show(x)
	}
	return x
}

// Recent returns the notifications after id, oldest first, whether they
// were already shown natively, and the newest id (ids restart from 1 when
// the program restarts).
func (n *Notifier) Recent(after int64) (items []Notification, native bool, last int64) {
	n.mu.Lock()
	defer n.mu.Unlock()
	items = []Notification{}
	for _, x := range n.recent {
		if x.ID > after {
			items = append(items, x)
		}
	}
	return items, n.Show != nil, n.nextID
}
