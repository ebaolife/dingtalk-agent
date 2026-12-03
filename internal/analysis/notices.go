package analysis

import (
	"fmt"
	"strings"

	"github.com/qqshow/dingtalk-agent/internal/store"
	"github.com/qqshow/dingtalk-agent/internal/textutil"
)

// FormatNotices renders announcements as Markdown, newest first. Bodies are
// cut to maxBody runes (0 = no limit).
func FormatNotices(label string, ns []store.Notice, maxBody int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# 公告 %s（%d 条）\n", label, len(ns))
	if len(ns) == 0 {
		b.WriteString("\n这段时间没有收到公告。\n")
		return b.String()
	}
	b.WriteString("正文是钉钉本地保存的摘要，完整内容和附件需在钉钉中查看。\n")
	writeNotices(&b, ns, maxBody, "##")
	return b.String()
}

// noticesSection is the digest section listing the period's announcements.
func noticesSection(ns []store.Notice, maxBody int) string {
	if len(ns) == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "\n## 公司公告（%d 条）\n", len(ns))
	writeNotices(&b, ns, maxBody, "###")
	return b.String()
}

func writeNotices(b *strings.Builder, ns []store.Notice, maxBody int, heading string) {
	for _, n := range ns {
		meta := []string{n.TimeStr}
		if n.Author != "" {
			meta = append([]string{n.Author}, meta...)
		}
		if n.Files > 0 {
			meta = append(meta, fmt.Sprintf("附件 %d 个", n.Files))
		}
		fmt.Fprintf(b, "\n%s %s（%s）\n", heading, n.Title, strings.Join(meta, " · "))
		if body := n.Body; body != "" {
			if maxBody > 0 {
				body = textutil.Snippet(body, maxBody)
			}
			b.WriteString(body + "\n")
		}
	}
}
