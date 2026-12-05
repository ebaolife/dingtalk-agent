// Package notify turns new DingTalk messages and due todos into desktop
// notifications.
//
// DingTalk's local database has no reliable "muted" flag, so instead of
// echoing every message (DingTalk itself does that) it notifies only what
// the user asked for: @我, single chats with people, chosen people and
// keywords. A message whose conversation the user has already read in
// DingTalk by the time it is seen is skipped.
package notify

import (
	"fmt"
	"net/url"
	"strings"

	"github.com/qqshow/dingtalk-agent/internal/config"
	"github.com/qqshow/dingtalk-agent/internal/store"
	"github.com/qqshow/dingtalk-agent/internal/textutil"
)

// Reasons a message notifies, most specific first.
const (
	ReasonAtMe    = "at_me"
	ReasonPerson  = "person"
	ReasonKeyword = "keyword"
	ReasonDirect  = "direct"
	ReasonAtAll   = "at_all"
)

// Alert is a new message that matched a rule.
type Alert struct {
	Msg     *store.Message
	Conv    *store.Conversation
	Reason  string
	Keyword string // the matched keyword, for ReasonKeyword
}

// isPersonChat reports whether c is a single chat with a person rather than
// a robot, an app or an unknown account (titled by its bare uid).
func isPersonChat(c *store.Conversation) bool {
	return c.Type == "single" && !c.IsBot && c.Title != c.OtherUID
}

// Match returns the messages in msgs that should notify under rules. Messages
// of mine, system tips, and conversations without unread messages are
// skipped.
func Match(msgs []*store.Message, convs map[string]*store.Conversation, rules config.NotifyConfig) []Alert {
	var out []Alert
	for _, m := range msgs {
		c := convs[m.CID]
		if c == nil || m.IsMine || m.IsSystem || c.UnreadCount <= 0 {
			continue
		}
		if reason, kw := matchReason(m, c, rules); reason != "" {
			out = append(out, Alert{Msg: m, Conv: c, Reason: reason, Keyword: kw})
		}
	}
	return out
}

func matchReason(m *store.Message, c *store.Conversation, r config.NotifyConfig) (string, string) {
	if r.AtMe && m.MentionsMe {
		return ReasonAtMe, ""
	}
	for _, p := range r.People {
		if strings.EqualFold(m.SenderName, p) {
			return ReasonPerson, ""
		}
	}
	if len(r.Keywords) > 0 {
		text := strings.ToLower(m.AgentText())
		for _, k := range r.Keywords {
			if strings.Contains(text, strings.ToLower(k)) {
				return ReasonKeyword, k
			}
		}
	}
	if r.Direct && isPersonChat(c) {
		return ReasonDirect, ""
	}
	if r.AtAll && m.MentionsAll {
		return ReasonAtAll, ""
	}
	return "", ""
}

// MaxPerBatch is how many conversations get a notification of their own
// from one check; more are folded into one summary.
const MaxPerBatch = 3

// Build groups alerts by conversation (in order of their first alert) into
// notifications.
func Build(alerts []Alert) []Notification {
	var order []string
	byConv := map[string][]Alert{}
	for _, a := range alerts {
		if _, ok := byConv[a.Conv.CID]; !ok {
			order = append(order, a.Conv.CID)
		}
		byConv[a.Conv.CID] = append(byConv[a.Conv.CID], a)
	}
	if len(order) > MaxPerBatch {
		return []Notification{summary(order, byConv)}
	}
	out := make([]Notification, 0, len(order))
	for _, cid := range order {
		out = append(out, convNotification(byConv[cid]))
	}
	return out
}

func convNotification(as []Alert) Notification {
	first, last := as[0], as[len(as)-1]
	c := first.Conv
	title := c.Title
	body := snippet(last.Msg)
	if c.Type == "group" {
		body = last.Msg.SenderName + "：" + body
	}
	if tag := reasonTag(as); tag != "" {
		title += " · " + tag
	}
	if len(as) > 1 {
		body = fmt.Sprintf("[%d条] %s", len(as), body)
	}
	return Notification{Kind: KindMessage, Title: title, Body: body, Route: chatRoute(c.CID)}
}

// reasonTag labels the most specific reason among as; single chats with
// people need no label.
func reasonTag(as []Alert) string {
	best := as[0]
	for _, a := range as[1:] {
		if rank(a.Reason) < rank(best.Reason) {
			best = a
		}
	}
	switch best.Reason {
	case ReasonAtMe:
		return "@我"
	case ReasonAtAll:
		return "@所有人"
	case ReasonPerson:
		if best.Conv.Type == "single" {
			return ""
		}
		return "特别关注"
	case ReasonKeyword:
		return "关键词「" + best.Keyword + "」"
	}
	return ""
}

func rank(reason string) int {
	switch reason {
	case ReasonAtMe:
		return 0
	case ReasonPerson:
		return 1
	case ReasonKeyword:
		return 2
	case ReasonDirect:
		return 3
	}
	return 4
}

func summary(order []string, byConv map[string][]Alert) Notification {
	n, atMe := 0, 0
	var parts []string
	for _, cid := range order {
		as := byConv[cid]
		n += len(as)
		for _, a := range as {
			if a.Reason == ReasonAtMe {
				atMe++
			}
		}
		if len(parts) < 4 {
			parts = append(parts, as[0].Conv.Title)
		}
	}
	title := fmt.Sprintf("%d 个会话有 %d 条新消息", len(order), n)
	if atMe > 0 {
		title += fmt.Sprintf("（@我 %d 条）", atMe)
	}
	body := strings.Join(parts, "、")
	if len(order) > len(parts) {
		body += " 等"
	}
	return Notification{Kind: KindMessage, Title: title, Body: body, Route: "#/chat?filter=unread"}
}

func snippet(m *store.Message) string {
	t := strings.Join(strings.Fields(m.AgentText()), " ")
	if t == "" {
		t = "[" + m.ContentTypeName + "]"
	}
	return textutil.Snippet(t, 120)
}

func chatRoute(cid string) string { return "#/chat/" + url.PathEscape(cid) }
