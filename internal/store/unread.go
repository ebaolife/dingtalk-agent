package store

import (
	"sort"
)

// UnreadConv is a conversation with unread messages, as counted by the
// DingTalk client at the last sync.
type UnreadConv struct {
	CID         string     `json:"cid"`
	Title       string     `json:"title"`
	Type        string     `json:"type"` // single | group
	IsProject   bool       `json:"is_project"`
	IsBot       bool       `json:"is_bot"`
	Unread      int64      `json:"unread"`
	MentionsMe  bool       `json:"mentions_me"`
	MentionsAll bool       `json:"mentions_all"`
	LastTime    int64      `json:"last_time"`
	Messages    []*Message `json:"messages"` // the newest unread ones, oldest first
}

// UnreadConversations lists conversations with unread messages, most
// important first, each with at most maxMsgs of its unread messages.
func (s *Snapshot) UnreadConversations(maxMsgs int) ([]UnreadConv, error) {
	if maxMsgs <= 0 {
		maxMsgs = 20
	}
	out := []UnreadConv{}
	for _, c := range s.Convs {
		if c.UnreadCount <= 0 {
			continue
		}
		n := int(min(c.UnreadCount, int64(maxMsgs)))
		// Fetch a few extra: my own messages and system tips are never unread.
		recent, err := s.Range(RangeQuery{CIDs: []string{c.CID}, Desc: true, Limit: n + 10})
		if err != nil {
			return nil, err
		}
		for i, j := 0, len(recent)-1; i < j; i, j = i+1, j-1 {
			recent[i], recent[j] = recent[j], recent[i]
		}
		// A single chat titled by a bare uid is an app or an unknown account.
		bot := c.IsBot || (c.Type == "single" && c.Title == c.OtherUID)
		u := UnreadConv{CID: c.CID, Title: c.Title, Type: c.Type, IsProject: c.IsProject, IsBot: bot,
			Unread: c.UnreadCount, LastTime: c.LastModify, Messages: unreadTail(recent, n)}
		for _, m := range u.Messages {
			u.MentionsMe = u.MentionsMe || m.MentionsMe
			u.MentionsAll = u.MentionsAll || m.MentionsAll
			u.LastTime = max(u.LastTime, m.CreatedAt)
		}
		out = append(out, u)
	}
	sortUnread(out)
	return out, nil
}

// unreadTail returns the last n messages sent by others, oldest first.
func unreadTail(msgs []*Message, n int) []*Message {
	var out []*Message
	for i := len(msgs) - 1; i >= 0 && len(out) < n; i-- {
		if m := msgs[i]; !m.IsMine && !m.IsSystem {
			out = append(out, m)
		}
	}
	for i, j := 0, len(out)-1; i < j; i, j = i+1, j-1 {
		out[i], out[j] = out[j], out[i]
	}
	return out
}

// sortUnread puts conversations that @ me first, then single chats with
// people, then groups, then bots and apps; newest first within each.
func sortUnread(list []UnreadConv) {
	rank := func(c UnreadConv) int {
		switch {
		case c.MentionsMe:
			return 0
		case c.IsBot:
			return 3
		case c.Type == "single":
			return 1
		default:
			return 2
		}
	}
	sort.SliceStable(list, func(i, j int) bool {
		if ri, rj := rank(list[i]), rank(list[j]); ri != rj {
			return ri < rj
		}
		return list[i].LastTime > list[j].LastTime
	})
}
