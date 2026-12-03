package analysis

import (
	"strings"
	"testing"

	"github.com/qqshow/dingtalk-agent/internal/store"
)

func TestFormatNotices(t *testing.T) {
	ns := []store.Notice{{Title: "封账通知", Author: "财务部", Body: "12月15日\n封账", Files: 2, TimeStr: "2026-12-01 09:00"}}
	out := FormatNotices("近 30 天", ns, 5)
	for _, want := range []string{"# 公告 近 30 天（1 条）", "## 封账通知（财务部 · 2026-12-01 09:00 · 附件 2 个）", "12月15…"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if !strings.Contains(FormatNotices("x", nil, 0), "没有收到公告") {
		t.Error("empty case")
	}
	if sec := noticesSection(ns, 0); !strings.Contains(sec, "## 公司公告（1 条）") || !strings.Contains(sec, "### 封账通知") {
		t.Errorf("section:\n%s", sec)
	}
}
