package notify

import (
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/qqshow/dingtalk-agent/internal/agentdb"
	"github.com/qqshow/dingtalk-agent/internal/config"
	"github.com/qqshow/dingtalk-agent/internal/store"
)

var convs = map[string]*store.Conversation{
	"g1":  {CID: "g1", Type: "group", Title: "项目群", UnreadCount: 3},
	"g2":  {CID: "g2", Type: "group", Title: "闲聊群", UnreadCount: 9},
	"s1":  {CID: "s1", Type: "single", Title: "张三", OtherUID: "11", UnreadCount: 1},
	"bot": {CID: "bot", Type: "single", Title: "审批", OtherUID: "99", IsBot: true, UnreadCount: 2},
	"uid": {CID: "uid", Type: "single", Title: "123", OtherUID: "123", UnreadCount: 1},
	"rd":  {CID: "rd", Type: "single", Title: "李四", OtherUID: "12", UnreadCount: 0},
}

func msg(cid, sender, text string, opts ...func(*store.Message)) *store.Message {
	m := &store.Message{CID: cid, SenderName: sender, Text: text}
	for _, o := range opts {
		o(m)
	}
	return m
}

var (
	atMe  = func(m *store.Message) { m.MentionsMe = true }
	atAll = func(m *store.Message) { m.MentionsAll = true }
	mine  = func(m *store.Message) { m.IsMine = true }
)

func TestMatch(t *testing.T) {
	rules := config.NotifyConfig{AtMe: true, Direct: true, People: []string{"王五"}, Keywords: []string{"上线"}}
	cases := []struct {
		name   string
		m      *store.Message
		reason string
	}{
		{"@me in a group", msg("g1", "赵六", "看一下", atMe), ReasonAtMe},
		{"plain group message", msg("g2", "赵六", "午饭吃什么"), ""},
		{"@all is off by default", msg("g2", "赵六", "开会", atAll), ""},
		{"single chat with a person", msg("s1", "张三", "在吗"), ReasonDirect},
		{"bot chat", msg("bot", "审批", "待审批"), ""},
		{"unknown account", msg("uid", "123", "hi"), ""},
		{"already read in DingTalk", msg("rd", "李四", "在吗"), ""},
		{"my own message", msg("s1", "我", "好的", mine), ""},
		{"chosen person in a group", msg("g2", "王五", "随便说说"), ReasonPerson},
		{"keyword, any case", msg("g2", "赵六", "今晚上线"), ReasonKeyword},
		{"@me wins over keyword", msg("g1", "赵六", "上线了吗", atMe), ReasonAtMe},
	}
	for _, c := range cases {
		got := Match([]*store.Message{c.m}, convs, rules)
		reason := ""
		if len(got) == 1 {
			reason = got[0].Reason
		}
		if reason != c.reason {
			t.Errorf("%s: reason = %q, want %q", c.name, reason, c.reason)
		}
	}
	rules.AtAll = true
	if got := Match([]*store.Message{msg("g2", "赵六", "开会", atAll)}, convs, rules); len(got) != 1 || got[0].Reason != ReasonAtAll {
		t.Errorf("@all when enabled: %+v", got)
	}
}

func TestBuildGroupsByConversation(t *testing.T) {
	rules := config.NotifyConfig{AtMe: true, Direct: true, Keywords: []string{"上线"}}
	alerts := Match([]*store.Message{
		msg("s1", "张三", "在吗"),
		msg("g1", "赵六", "上线时间定了吗"),
		msg("s1", "张三", "方案发你了"),
		msg("g1", "钱七", "@你 看一下", atMe),
	}, convs, rules)
	ns := Build(alerts)
	if len(ns) != 2 {
		t.Fatalf("notifications = %+v", ns)
	}
	if ns[0].Title != "张三" || ns[0].Body != "[2条] 方案发你了" || ns[0].Route != "#/chat/s1" {
		t.Errorf("single chat: %+v", ns[0])
	}
	if ns[1].Title != "项目群 · @我" || ns[1].Body != "[2条] 钱七：@你 看一下" {
		t.Errorf("group: %+v", ns[1])
	}
}

func TestBuildFoldsManyConversations(t *testing.T) {
	var ms []*store.Message
	for _, cid := range []string{"g1", "g2", "s1", "g1"} {
		ms = append(ms, msg(cid, "赵六", "hi", atMe))
	}
	ms = append(ms, msg("rd", "李四", "x", atMe)) // read: skipped
	more := map[string]*store.Conversation{"g3": {CID: "g3", Type: "group", Title: "第三个群", UnreadCount: 1}}
	for k, v := range convs {
		more[k] = v
	}
	ms = append(ms, msg("g3", "赵六", "hi"), msg("g3", "赵六", "hi", atMe))
	ns := Build(Match(ms, more, config.NotifyConfig{AtMe: true}))
	if len(ns) != 1 {
		t.Fatalf("want one summary, got %+v", ns)
	}
	if ns[0].Title != "4 个会话有 5 条新消息（@我 5 条）" || ns[0].Route != "#/chat?filter=unread" ||
		!strings.HasPrefix(ns[0].Body, "项目群、闲聊群、张三、第三个群") {
		t.Errorf("summary = %+v", ns[0])
	}
}

func TestTodoReminderOncePerDay(t *testing.T) {
	dir := t.TempDir()
	cfg, err := config.Load(config.Overrides{DataDir: dir})
	if err != nil {
		t.Fatal(err)
	}
	db, err := agentdb.Open(filepath.Join(dir, "agent.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer db.Close()
	today := time.Now()
	db.UpsertTodos([]agentdb.Todo{
		{Title: "交周报", Due: today.AddDate(0, 0, -2).Format(time.DateOnly)},
		{Title: "回复客户", Due: today.Format(time.DateOnly)},
		{Title: "以后再说", Due: today.AddDate(0, 0, 10).Format(time.DateOnly)},
	})
	n := New(cfg, nil, db)
	var shown []Notification
	n.Show = func(x Notification) { shown = append(shown, x) }
	rules := config.DefaultNotifyConfig()

	day := time.Date(today.Year(), today.Month(), today.Day(), 0, 0, 0, 0, time.Local)
	n.now = func() time.Time { return day.Add(9 * time.Hour) } // before 09:30
	n.checkTodos(rules)
	if len(shown) != 0 {
		t.Fatalf("reminded before the set time: %+v", shown)
	}
	n.now = func() time.Time { return day.Add(10 * time.Hour) }
	n.checkTodos(rules)
	n.checkTodos(rules)
	if len(shown) != 1 {
		t.Fatalf("want exactly one reminder, got %+v", shown)
	}
	if shown[0].Title != "待办提醒：1 项已逾期，1 项今天到期" || shown[0].Body != "交周报；回复客户" {
		t.Errorf("reminder = %+v", shown[0])
	}
	// The day is remembered across restarts.
	again := New(cfg, nil, db)
	again.now = n.now
	again.Show = n.Show
	again.checkTodos(rules)
	if len(shown) != 1 {
		t.Fatalf("reminded again after a restart")
	}
	if recent, native, last := n.Recent(0); len(recent) != 1 || !native || recent[0].ID != 1 || last != 1 {
		t.Errorf("recent = %+v, native = %v", recent, native)
	}
}
