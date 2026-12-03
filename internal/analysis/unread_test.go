package analysis

import (
	"strings"
	"testing"

	"github.com/qqshow/dingtalk-agent/internal/store"
)

func TestFormatUnread(t *testing.T) {
	out := FormatUnread([]store.UnreadConv{
		{CID: "g1", Title: "项目群", Type: "group", IsProject: true, Unread: 30, MentionsMe: true,
			Messages: []*store.Message{{SenderName: "张三", Text: "请看一下", MentionsMe: true}}},
		{CID: "u1", Title: "李四", Type: "single", Unread: 1,
			Messages: []*store.Message{{SenderName: "李四", Text: "在吗"}, {SenderName: "李四", ContentTypeName: "互动卡片"}}},
	}, 100)
	for _, want := range []string{
		"（2 个会话，共 31 条）", "## 【@我】项目群（项目群 · 30 条未读", "（只列出最近 1 条）",
		"【@我】张三: 请看一下", "## 李四（单聊 · 1 条未读", "李四: 在吗", "李四: [互动卡片]",
	} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if !strings.Contains(FormatUnread(nil, 100), "没有未读消息") {
		t.Error("empty case")
	}
}
