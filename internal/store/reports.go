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
	msgs, err := s.Range(RangeQuery{From: from, To: to, ContentType: CTWorkCard, Desc: true})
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
