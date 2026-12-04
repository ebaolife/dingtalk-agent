package update

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
)

// The macOS desktop app is updated as a whole bundle: the new .app replaces
// the old one, so its code signature (and with it the Full Disk Access grant,
// which macOS ties to the bundle ID and signing certificate) stays valid.

// AppAssetName is the release archive holding the macOS desktop app.
func AppAssetName(goarch string) string {
	return fmt.Sprintf("dingtalk-agent-darwin-%s-app.zip", goarch)
}

// appBundleName is the bundle inside AppAssetName.
const appBundleName = "dingtalk-agent.app"

// appBundle returns the .app bundle exe runs from, or "".
func appBundle(exe string) string {
	i := strings.Index(exe, ".app/Contents/MacOS/")
	if i < 0 {
		return ""
	}
	return exe[:i+len(".app")]
}

func (u *Updater) installBundle(ctx context.Context, rel *Release, bundle string) error {
	parent := filepath.Dir(bundle)
	archive, err := u.fetch(ctx, rel, AppAssetName(u.GOARCH), parent)
	if err != nil {
		return err
	}
	defer os.Remove(archive)

	u.stage("解压")
	tmp, err := os.MkdirTemp(parent, ".dingtalk-agent-update-*")
	if err != nil {
		return fmt.Errorf("应用所在的文件夹不可写，无法自动升级（%v）。请手动下载新版本", err)
	}
	defer os.RemoveAll(tmp)
	if err := extractTree(archive, tmp); err != nil {
		return err
	}
	newBundle := filepath.Join(tmp, appBundleName)

	u.stage("检查新版本")
	verify := u.Verify
	if verify == nil {
		verify = verifyBinary
	}
	if err := verify(ctx, filepath.Join(newBundle, "Contents", "MacOS", binName("darwin")), rel.Version()); err != nil {
		return err
	}

	u.stage("替换程序")
	if err := swapBundle(bundle, newBundle); err != nil {
		return err
	}
	u.set(func(s *Status) { s.Restarting = true; s.Stage = "正在重启" })
	return nil
}

// swapBundle moves bundle aside to bundle.old (allowed while it runs) and
// moves newBundle into its place, restoring the old one on failure.
func swapBundle(bundle, newBundle string) error {
	if _, err := os.Stat(filepath.Join(newBundle, "Contents", "Info.plist")); err != nil {
		return errors.New("安装包中没有完整的应用，已取消升级")
	}
	old := bundle + ".old"
	if err := os.RemoveAll(old); err != nil {
		return fmt.Errorf("无法清理上次升级留下的旧版本: %w", err)
	}
	if err := os.Rename(bundle, old); err != nil {
		return fmt.Errorf("无法替换应用: %w", err)
	}
	if err := os.Rename(newBundle, bundle); err != nil {
		if rerr := os.Rename(old, bundle); rerr != nil {
			return fmt.Errorf("无法放入新版本（%v），恢复旧版本也失败（%v）：请把 %s 改名为 %s", err, rerr,
				filepath.Base(old), filepath.Base(bundle))
		}
		return fmt.Errorf("无法放入新版本: %w", err)
	}
	return nil
}

// extractTree unpacks a zip into dst, keeping file modes and symlinks and
// refusing entries that would land outside dst.
func extractTree(archive, dst string) error {
	zr, err := zip.OpenReader(archive)
	if err != nil {
		return fmt.Errorf("安装包损坏: %w", err)
	}
	defer zr.Close()
	root := filepath.Clean(dst) + string(filepath.Separator)
	for _, f := range zr.File {
		target := filepath.Join(dst, filepath.FromSlash(f.Name))
		if !strings.HasPrefix(target+string(filepath.Separator), root) {
			return fmt.Errorf("安装包中有非法路径 %q", f.Name)
		}
		if err := extractEntry(f, target); err != nil {
			return fmt.Errorf("解压 %s 失败: %w", f.Name, err)
		}
	}
	return nil
}

func extractEntry(f *zip.File, target string) error {
	mode := f.Mode()
	if mode.IsDir() {
		return os.MkdirAll(target, 0o755)
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return err
	}
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	if mode&os.ModeSymlink != 0 {
		link, err := io.ReadAll(io.LimitReader(rc, 4096))
		if err != nil {
			return err
		}
		if filepath.IsAbs(string(link)) || strings.Contains(string(link), "..") {
			return fmt.Errorf("不安全的符号链接 %q", link)
		}
		return os.Symlink(string(link), target)
	}
	perm := mode.Perm() | 0o600
	out, err := os.OpenFile(target, os.O_CREATE|os.O_EXCL|os.O_WRONLY, perm)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, io.LimitReader(rc, 512<<20)); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}
