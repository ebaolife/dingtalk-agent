package update

import (
	"archive/zip"
	"bytes"
	"context"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type zipEntry struct {
	name string
	data string
	mode os.FileMode
}

func makeModeZip(t *testing.T, entries []zipEntry) []byte {
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		h := &zip.FileHeader{Name: e.name, Method: zip.Deflate}
		h.SetMode(e.mode)
		w, err := zw.CreateHeader(h)
		if err != nil {
			t.Fatal(err)
		}
		w.Write([]byte(e.data))
	}
	zw.Close()
	return buf.Bytes()
}

// fakeBundle creates <dir>/Applications/dingtalk-agent.app with an old
// program and returns the bundle and executable paths.
func fakeBundle(t *testing.T) (string, string) {
	bundle := filepath.Join(t.TempDir(), "Applications", appBundleName)
	exe := filepath.Join(bundle, "Contents", "MacOS", "dingtalk-agent")
	os.MkdirAll(filepath.Dir(exe), 0o755)
	os.WriteFile(exe, []byte("old program"), 0o755)
	os.WriteFile(filepath.Join(bundle, "Contents", "Info.plist"), []byte("old plist"), 0o644)
	return bundle, exe
}

func TestAppBundle(t *testing.T) {
	cases := map[string]string{
		"/Applications/dingtalk-agent.app/Contents/MacOS/dingtalk-agent": "/Applications/dingtalk-agent.app",
		"/Users/me/bin/dingtalk-agent":                                   "",
	}
	for exe, want := range cases {
		if got := appBundle(exe); got != want {
			t.Errorf("appBundle(%q) = %q, want %q", exe, got, want)
		}
	}
}

func skipUnlessMac(t *testing.T) {
	if runtime.GOOS != "darwin" {
		t.Skip("app bundles are macOS only")
	}
}

func TestApplyAppBundle(t *testing.T) {
	skipUnlessMac(t)
	archive := makeModeZip(t, []zipEntry{
		{name: "dingtalk-agent.app/", mode: os.ModeDir | 0o755},
		{name: "dingtalk-agent.app/Contents/Info.plist", data: "new plist", mode: 0o644},
		{name: "dingtalk-agent.app/Contents/MacOS/dingtalk-agent", data: "new program", mode: 0o755},
		{name: "dingtalk-agent.app/Contents/Resources/AppIcon.icns", data: "icon", mode: 0o644},
	})
	srv := fakeGitHub(t, "v1.2.0", AppAssetName("amd64"), archive, false)
	defer srv.Close()
	bundle, exe := fakeBundle(t)
	u, _ := newTestUpdater(t, srv.URL, "darwin")
	u.Exe = exe

	if _, err := u.Check(context.Background()); err != nil {
		t.Fatal(err)
	}
	if err := u.Apply(context.Background()); err != nil {
		t.Fatal(err)
	}
	if b, _ := os.ReadFile(exe); string(b) != "new program" {
		t.Fatalf("exe = %q", b)
	}
	if st, err := os.Stat(exe); err != nil || st.Mode().Perm()&0o100 == 0 {
		t.Fatalf("new program must stay executable: %v %v", st.Mode(), err)
	}
	if b, _ := os.ReadFile(filepath.Join(bundle, "Contents", "Info.plist")); string(b) != "new plist" {
		t.Fatalf("Info.plist = %q: the whole bundle must be replaced", b)
	}
	if b, _ := os.ReadFile(filepath.Join(bundle+".old", "Contents", "MacOS", "dingtalk-agent")); string(b) != "old program" {
		t.Fatalf("old bundle = %q", b)
	}
	left, _ := filepath.Glob(filepath.Join(filepath.Dir(bundle), ".dingtalk-agent-*"))
	if len(left) != 0 {
		t.Fatalf("temporary files left behind: %v", left)
	}
	if st := u.Status(); !st.Restarting {
		t.Fatalf("status = %+v", st)
	}
}

func TestApplyAppBundleRejectsIncompleteArchive(t *testing.T) {
	skipUnlessMac(t)
	archive := makeModeZip(t, []zipEntry{
		{name: "dingtalk-agent.app/Contents/MacOS/dingtalk-agent", data: "new program", mode: 0o755},
	})
	srv := fakeGitHub(t, "v1.2.0", AppAssetName("amd64"), archive, false)
	defer srv.Close()
	_, exe := fakeBundle(t)
	u, _ := newTestUpdater(t, srv.URL, "darwin")
	u.Exe = exe
	u.Check(context.Background())
	if err := u.Apply(context.Background()); err == nil {
		t.Fatal("a bundle without Info.plist was installed")
	}
	if b, _ := os.ReadFile(exe); string(b) != "old program" {
		t.Fatal("the app must be untouched after a failed update")
	}
}

func TestExtractTreeRejectsTraversal(t *testing.T) {
	archive := makeModeZip(t, []zipEntry{{name: "../evil", data: "x", mode: 0o644}})
	p := filepath.Join(t.TempDir(), "a.zip")
	os.WriteFile(p, archive, 0o644)
	err := extractTree(p, filepath.Join(t.TempDir(), "out"))
	if err == nil || !strings.Contains(err.Error(), "非法路径") {
		t.Fatalf("err = %v", err)
	}
}

func TestTranslocatedAppCannotUpdate(t *testing.T) {
	u := New("1.1.1")
	u.GOOS = "darwin"
	u.Exe = "/private/var/folders/x/AppTranslocation/ABC/d/dingtalk-agent.app/Contents/MacOS/dingtalk-agent"
	if ok, reason := u.supported(); ok || !strings.Contains(reason, "应用程序") {
		t.Fatalf("supported = %v, %q", ok, reason)
	}
}
