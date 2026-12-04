package syncer

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSkippable(t *testing.T) {
	snap := filepath.Join(t.TempDir(), "dingtalk_1.db")
	os.WriteFile(snap, []byte("x"), 0o644)
	missing := filepath.Join(t.TempDir(), "dingtalk_2.db")

	tests := []struct {
		name          string
		fp, prev, cur string
		want          bool
	}{
		{"unchanged files with a snapshot", "a", "a", snap, true},
		{"files changed", "b", "a", snap, false},
		{"first sync", "a", "", snap, false},
		{"no message database", "", "", snap, false},
		{"no current snapshot", "a", "a", "", false},
		{"snapshot file deleted", "a", "a", missing, false},
	}
	for _, tt := range tests {
		if got := skippable(tt.fp, tt.prev, tt.cur); got != tt.want {
			t.Errorf("%s: skippable = %v, want %v", tt.name, got, tt.want)
		}
	}
}
