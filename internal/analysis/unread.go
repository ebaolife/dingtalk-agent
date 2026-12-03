package analysis

import (
	"fmt"
	"strings"
	"time"

	"github.com/qqshow/dingtalk-agent/internal/store"
	"github.com/qqshow/dingtalk-agent/internal/textutil"
)

// FormatUnread renders unread conversations as Markdown for an LLM: most
// important first, each with its newest unread messages.
func FormatUnread(convs []store.UnreadConv, maxMsgChars int) string {
	var total int64
	for _, c := range convs {
		total += c.Unread
	}
	var b strings.Builder
	fmt.Fprintf(&b, "# 未读消息（%d 个会话，共 %d 条）\n", len(convs), total)
	b.WriteString("未读数取自上次同步时的钉钉客户端；在钉钉里读过后，下次同步即会清零。\n")
	if len(convs) == 0 {
		b.WriteString("\n没有未读消息。\n")
		return b.String()
	}
	for _, c := range convs {
		var tags []string
		if c.MentionsMe {
			tags = append(tags, "【@我】")
		} else if c.MentionsAll {
			tags = append(tags, "【@所有人】")
		}
		kind := "群聊"
		switch {
		case c.IsBot:
			kind = "机器人/应用"
		case c.Type == "single":
			kind = "单聊"
		case c.IsProject:
			kind = "项目群"
		}
		fmt.Fprintf(&b, "\n## %s%s（%s · %d 条未读 · 最新 %s · cid=%s）\n", strings.Join(tags, ""), c.Title, kind,
			c.Unread, time.UnixMilli(c.LastTime).Format("01-02 15:04"), c.CID)
		if int64(len(c.Messages)) < c.Unread {
			fmt.Fprintf(&b, "（只列出最近 %d 条）\n", len(c.Messages))
		}
		for _, m := range c.Messages {
			mark := ""
			if m.MentionsMe {
				mark = "【@我】"
			}
			text := textutil.Snippet(m.AgentText(), maxMsgChars)
			if text == "" {
				text = "[" + m.ContentTypeName + "]"
			}
			fmt.Fprintf(&b, "- %s %s%s: %s\n", time.UnixMilli(m.CreatedAt).Format("01-02 15:04"), mark, m.SenderName, text)
		}
	}
	return b.String()
}
