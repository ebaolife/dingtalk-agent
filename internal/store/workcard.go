package store

import (
	"encoding/json"
	"strconv"
	"strings"

	"github.com/qqshow/dingtalk-agent/internal/sqlitex"
)

// WorkCard is a work-notification card sent by an OA app: a 日志 report, a
// 公告, an attendance notice and so on.
type WorkCard struct {
	App    string      `json:"app"`   // card header, e.g. 日志 / 公告 / 考勤打卡
	Title  string      `json:"title"` // e.g. 王斌的日报
	Body   string      `json:"body,omitempty"`
	Fields []CardField `json:"fields,omitempty"` // form fields of a report
	Author string      `json:"author,omitempty"` // publisher of a 公告
	Files  int         `json:"files,omitempty"`  // attachment count of a 公告
}

// CardField is one question/answer pair of a report form.
type CardField struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// Card headers of the apps we read.
const (
	AppReport = "日志" // daily/weekly reports
	AppNotice = "公告" // company announcements
)

// parseWorkCard decodes the card in a message's first attachment, or returns
// nil when the attachment has no card fields (a voice note).
func parseWorkCard(content map[string]any) *WorkCard {
	ext := firstAttachmentExt(content)
	c := &WorkCard{
		App:    strings.TrimSpace(sqlitex.Str(ext["h_tl"])),
		Title:  strings.TrimSpace(sqlitex.Str(ext["b_tl"])),
		Body:   normalizeNewlines(sqlitex.Str(ext["b_content"])),
		Author: strings.TrimSpace(sqlitex.Str(ext["author"])),
	}
	c.Files, _ = strconv.Atoi(sqlitex.Str(ext["b_file_count"]))
	if c.App == "" && c.Title == "" {
		return nil
	}
	raw, _ := ext["b_form"].(string)
	var form []struct {
		K string `json:"k"`
		V string `json:"v"`
	}
	if raw != "" && json.Unmarshal([]byte(raw), &form) == nil {
		for _, f := range form {
			if v := normalizeNewlines(f.V); v != "" {
				c.Fields = append(c.Fields, CardField{Name: strings.TrimSpace(f.K), Value: v})
			}
		}
	}
	return c
}

// Text renders the card as "【app】title", then the body and the fields.
func (c *WorkCard) Text() string {
	var b strings.Builder
	if c.App != "" {
		b.WriteString("【" + c.App + "】")
	}
	b.WriteString(c.Title)
	if c.Body != "" {
		b.WriteString("\n" + c.Body)
	}
	for _, f := range c.Fields {
		b.WriteString("\n" + f.Name + " " + f.Value)
	}
	return b.String()
}

func normalizeNewlines(s string) string {
	return strings.TrimSpace(strings.ReplaceAll(s, "\r\n", "\n"))
}
