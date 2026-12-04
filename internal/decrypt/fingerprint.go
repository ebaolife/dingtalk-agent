package decrypt

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// fingerprintVersion is bumped whenever BuildSnapshot's output changes, so an
// upgrade rebuilds the snapshot even when DingTalk's files did not change.
const fingerprintVersion = "1"

// sourceFiles are the encrypted files BuildSnapshot reads.
var sourceFiles = []string{"dingtalk.db", "dingtalk.db-wal", "calendar_v2.db", "calendar_v2.db-wal"}

// SourceFingerprint summarizes the size and modification time of the
// account's encrypted databases. An unchanged fingerprint means a new
// snapshot would be identical to the current one, so the sync can be skipped.
// It returns "" when the message database is missing (never skip then).
func SourceFingerprint(accountDir, uid string) string {
	dbDir := filepath.Join(accountDir, "DBFiles")
	var b strings.Builder
	fmt.Fprintf(&b, "v%s|%s|%s", fingerprintVersion, filepath.Clean(accountDir), uid)
	for i, name := range sourceFiles {
		st, err := os.Stat(filepath.Join(dbDir, name))
		if err != nil {
			if i == 0 {
				return ""
			}
			fmt.Fprintf(&b, "|%s:-", name)
			continue
		}
		fmt.Fprintf(&b, "|%s:%d:%d", name, st.Size(), st.ModTime().UnixNano())
	}
	return b.String()
}
