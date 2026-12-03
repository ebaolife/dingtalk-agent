package analysis

import (
	"fmt"
	"strings"
	"time"

	"github.com/qqshow/dingtalk-agent/internal/store"
	"github.com/qqshow/dingtalk-agent/internal/textutil"
)

// RecentPeriod is the n days ending today, used when no date is given.
func RecentPeriod(days int, now time.Time) Period {
	to := dayStart(now)
	from := to.AddDate(0, 0, 1-days)
	return Period{From: from, To: to.AddDate(0, 0, 1),
		Label: from.Format("2006-01-02") + " ~ " + to.Format("2006-01-02")}
}

// FormatWorkReports renders received 日志 reports as Markdown, newest first.
// Each answer is cut to maxValue runes (0 = no limit).
func FormatWorkReports(label string, rs []store.WorkReport, maxValue int) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# 收到的工作日志 %s（%d 份）\n", label, len(rs))
	if len(rs) == 0 {
		b.WriteString("\n这段时间没有收到日志。\n")
		return b.String()
	}
	writeReportEntries(&b, rs, maxValue, "##")
	return b.String()
}

// workReportsSection is the digest section listing the period's reports.
func workReportsSection(rs []store.WorkReport, maxValue int) string {
	if len(rs) == 0 {
		return ""
	}
	var b strings.Builder
	fmt.Fprintf(&b, "\n## 收到的工作日志（%d 份，下属/同事提交给我的日报周报）\n", len(rs))
	writeReportEntries(&b, rs, maxValue, "###")
	return b.String()
}

func writeReportEntries(b *strings.Builder, rs []store.WorkReport, maxValue int, heading string) {
	for _, r := range rs {
		who := r.Author
		if who == "" {
			who = r.Title
		}
		fmt.Fprintf(b, "\n%s %s · %s · %s\n", heading, who, r.Kind, r.TimeStr)
		for _, f := range r.Fields {
			v := f.Value
			if maxValue > 0 {
				v = textutil.Snippet(v, maxValue)
			}
			fmt.Fprintf(b, "- **%s** %s\n", strings.TrimRight(f.Name, "：:"), v)
		}
	}
}
