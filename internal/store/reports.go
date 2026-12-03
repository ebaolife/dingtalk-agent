package store

import (
	"strings"
)

// WorkReport is a 日志 entry (日报、周报…) the user received as a work
// notification card.
type WorkReport struct {
	Author  string      `json:"author"` // parsed from the card title; may be empty
	Kind    string      `json:"kind"`   // e.g. 日报 / 周报
	Title   string      `json:"title"`
	Time    int64       `json:"time"`
	TimeStr string      `json:"time_str"`
	Fields  []CardField `json:"fields"`
	CID     string      `json:"cid"`
	MsgID   int64       `json:"msg_id"`
}

// WorkReports returns the 日志 cards received in [from, to), newest first.
// author, when set, keeps reports whose author contains it.
func (s *Snapshot) WorkReports(from, to int64, author string, limit int) ([]WorkReport, error) {
	msgs, err := s.cardMessages(from, to)
	if err != nil {
		return nil, err
	}
	author = strings.TrimSpace(author)
	out := []WorkReport{}
	for _, m := range msgs {
		r, ok := ReportFromMessage(m)
		if !ok || (author != "" && !strings.Contains(r.Author, author)) {
			continue
		}
		out = append(out, r)
		if limit > 0 && len(out) == limit {
			break
		}
	}
	return out, nil
}

// ReportFromMessage returns the 日志 report carried by m, if any.
func ReportFromMessage(m *Message) (WorkReport, bool) {
	c := m.Card
	if c == nil || c.App != AppReport {
		return WorkReport{}, false
	}
	who, kind := reportAuthorKind(c.Title)
	return WorkReport{Author: who, Kind: kind, Title: c.Title, Time: m.CreatedAt,
		TimeStr: m.CreatedAtStr, Fields: c.Fields, CID: m.CID, MsgID: m.ID}, true
}

// reportAuthorKind splits a card title like "王斌的日报" into author and kind.
func reportAuthorKind(title string) (author, kind string) {
	if i := strings.Index(title, "的"); i > 0 {
		return title[:i], title[i+len("的"):]
	}
	return "", title
}

// cardMessages returns the work-notification card messages in [from, to),
// newest first.
func (s *Snapshot) cardMessages(from, to int64) ([]*Message, error) {
	return s.Range(RangeQuery{From: from, To: to, ContentType: CTWorkCard, Desc: true})
}

// Notice is a company announcement (公告) received as a work notification.
// Body is the preview DingTalk stores locally, not always the full text.
type Notice struct {
	Title   string `json:"title"`
	Author  string `json:"author"`
	Body    string `json:"body"`
	Files   int    `json:"files"`
	Time    int64  `json:"time"`
	TimeStr string `json:"time_str"`
	CID     string `json:"cid"`
	MsgID   int64  `json:"msg_id"`
}

// Notices returns the announcements received in [from, to), newest first;
// keyword, when set, must appear in the title or body.
func (s *Snapshot) Notices(from, to int64, keyword string, limit int) ([]Notice, error) {
	msgs, err := s.cardMessages(from, to)
	if err != nil {
		return nil, err
	}
	keyword = strings.TrimSpace(keyword)
	out := []Notice{}
	for _, m := range msgs {
		n, ok := NoticeFromMessage(m)
		if !ok || (keyword != "" && !strings.Contains(n.Title+"\n"+n.Body, keyword)) {
			continue
		}
		out = append(out, n)
		if limit > 0 && len(out) == limit {
			break
		}
	}
	return out, nil
}

// NoticeFromMessage returns the announcement carried by m, if any.
func NoticeFromMessage(m *Message) (Notice, bool) {
	c := m.Card
	if c == nil || c.App != AppNotice {
		return Notice{}, false
	}
	return Notice{Title: c.Title, Author: c.Author, Body: c.Body, Files: c.Files, Time: m.CreatedAt,
		TimeStr: m.CreatedAtStr, CID: m.CID, MsgID: m.ID}, true
}
