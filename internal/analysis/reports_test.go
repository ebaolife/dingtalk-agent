package analysis

import (
	"strings"
	"testing"
	"time"

	"github.com/qqshow/dingtalk-agent/internal/store"
)

func TestRecentPeriod(t *testing.T) {
	now := time.Date(2026, 12, 3, 15, 4, 0, 0, time.Local)
	p := RecentPeriod(7, now)
	if got := p.Label; got != "2026-11-27 ~ 2026-12-03" {
		t.Errorf("label = %q", got)
	}
	if !p.To.Equal(time.Date(2026, 12, 4, 0, 0, 0, 0, time.Local)) {
		t.Errorf("to = %v", p.To)
	}
}

func TestFormatWorkReports(t *testing.T) {
	out := FormatWorkReports("2026-12-03", []store.WorkReport{{
		Author: "王斌", Kind: "日报", TimeStr: "2026-12-03 21:00",
		Fields: []store.CardField{{Name: "今日完成工作：", Value: "定位\n备份失败问题"}},
	}}, 4)
	for _, want := range []string{"（1 份）", "## 王斌 · 日报 · 2026-12-03 21:00", "- **今日完成工作** 定位 备…"} {
		if !strings.Contains(out, want) {
			t.Errorf("missing %q in:\n%s", want, out)
		}
	}
	if empty := FormatWorkReports("x", nil, 0); !strings.Contains(empty, "没有收到日志") {
		t.Errorf("empty: %s", empty)
	}
}
