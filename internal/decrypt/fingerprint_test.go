package decrypt

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestSourceFingerprint(t *testing.T) {
	acct := filepath.Join(t.TempDir(), "42_v2")
	dbDir := filepath.Join(acct, "DBFiles")
	os.MkdirAll(dbDir, 0o755)
	msg := filepath.Join(dbDir, "dingtalk.db")
	os.WriteFile(msg, []byte("page"), 0o644)

	base := SourceFingerprint(acct, "42")
	if base != SourceFingerprint(acct, "42") {
		t.Fatal("fingerprint is not stable for unchanged files")
	}
	if base == SourceFingerprint(acct, "43") {
		t.Error("a different uid must change the fingerprint")
	}

	// A new WAL (DingTalk wrote messages without checkpointing).
	os.WriteFile(msg+"-wal", []byte("frame"), 0o644)
	withWAL := SourceFingerprint(acct, "42")
	if withWAL == base {
		t.Error("a new WAL file must change the fingerprint")
	}

	// Same size, newer mtime (a page rewritten in place).
	later := time.Now().Add(time.Minute)
	os.Chtimes(msg, later, later)
	if SourceFingerprint(acct, "42") == withWAL {
		t.Error("a newer mtime must change the fingerprint")
	}

	// The calendar database counts too.
	before := SourceFingerprint(acct, "42")
	os.WriteFile(filepath.Join(dbDir, "calendar_v2.db"), []byte("cal"), 0o644)
	if SourceFingerprint(acct, "42") == before {
		t.Error("the calendar database must change the fingerprint")
	}
}

func TestSourceFingerprintMissingDB(t *testing.T) {
	if got := SourceFingerprint(t.TempDir(), "42"); got != "" {
		t.Errorf("no message database should give an empty fingerprint, got %q", got)
	}
}
