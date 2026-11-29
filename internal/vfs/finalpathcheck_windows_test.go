//go:build windows

package vfs

// Windows 真机回归：证明 GetFinalPathNameByHandleW 这一层不仅原语正确，
// 而且能挡住「校验后被换名/换成 junction」的窗口。
// 这些用例在 windows-latest 上由 ci.yml 的 go test ./... 真实执行。

import (
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"golang.org/x/sys/windows"
)

// canonRoot 把 t.TempDir 的短名（C:\Users\RUNNER~1\...）解析成规范长名，
// 否则 GetFinalPathNameByHandleW 返回的 \\?\C:\Users\runneradmin\... 会被
// winPathContains 的大小写敏感前缀比较误判成"共享外"。
func canonRoot(t *testing.T, p string) string {
	t.Helper()
	r, err := filepath.EvalSymlinks(p)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func makeJunction(t *testing.T, link, target string) {
	t.Helper()
	out, err := exec.Command("cmd", "/c", "mklink", "/J", link, target).CombinedOutput()
	if err != nil {
		// 不用 t.Skip：跳过等于这关没上，必须红灯。
		t.Fatalf("mklink /J %s -> %s 失败: %v\n%s", link, target, err, out)
	}
}

func openWinProbe(t *testing.T, path string, flags uint32) *os.File {
	t.Helper()
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		t.Fatal(err)
	}
	h, err := windows.CreateFile(p, windows.FILE_READ_ATTRIBUTES,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS|flags, 0)
	if err != nil {
		t.Fatalf("CreateFile(%s): %v", path, err)
	}
	f := os.NewFile(uintptr(h), path)
	t.Cleanup(func() { _ = f.Close() })
	return f
}

func TestCheckOpenedHostPathInsideOutside(t *testing.T) {
	root := canonRoot(t, t.TempDir())
	inside := filepath.Join(root, "a.txt")
	if err := os.WriteFile(inside, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := checkOpenedHostPath(root, openWinProbe(t, inside, 0)); err != nil {
		t.Errorf("共享内普通文件应通过，实际 %v", err)
	}

	outside := t.TempDir()
	gate := filepath.Join(root, "gate")
	makeJunction(t, gate, outside)

	// 不带 OPEN_REPARSE_POINT 打开 junction → 句柄落在共享外，必须拒绝。
	if err := checkOpenedHostPath(root, openWinProbe(t, gate, 0)); !errors.Is(err, ErrPermission) {
		t.Errorf("跟随 junction 到共享外应返回 ErrPermission，实际 %v", err)
	}
	// 带 OPEN_REPARSE_POINT 打开的是 junction 本身（仍在共享内），应通过。
	if err := checkOpenedHostPath(root, openWinProbe(t, gate, winFileFlagOpenReparsePoint)); err != nil {
		t.Errorf("junction 本身仍在共享内，应通过，实际 %v", err)
	}
}

func TestRenameByHandleIgnoresPathSwap(t *testing.T) {
	root := canonRoot(t, t.TempDir())
	victim := filepath.Join(root, "victim.txt")
	if err := os.WriteFile(victim, []byte("A"), 0o644); err != nil {
		t.Fatal(err)
	}
	src, err := openOpHandle(root, victim)
	if err != nil {
		t.Fatalf("openOpHandle: %v", err)
	}
	dir, err := openOpDirHandle(root, root)
	if err != nil {
		_ = src.Close()
		t.Fatalf("openOpDirHandle: %v", err)
	}
	// 句柄打开之后把路径换掉，并在原路径放一个指向共享外的 junction。
	if err := os.Rename(victim, filepath.Join(root, "victim.bak")); err != nil {
		t.Fatal(err)
	}
	makeJunction(t, victim, t.TempDir())

	dst := filepath.Join(root, "dst.txt")
	if err := renameByHandleFn(src, dir, dst, false); err != nil {
		_ = src.Close()
		_ = dir.Close()
		t.Fatalf("renameByHandle: %v", err)
	}
	_ = src.Close()
	_ = dir.Close()
	got, err := os.ReadFile(dst)
	if err != nil || string(got) != "A" {
		t.Fatalf("改名应作用于句柄身份，读到 %q, %v；期望 \"A\"", got, err)
	}
	if fi, err := os.Lstat(victim); err != nil || fi.Mode()&os.ModeSymlink == 0 && fi.Mode()&os.ModeIrregular == 0 {
		t.Errorf("换入的 junction 不应被动到: %v, %v", fi, err)
	}
}

func TestRemoveByHandleIgnoresPathSwap(t *testing.T) {
	root := canonRoot(t, t.TempDir())
	victim := filepath.Join(root, "victim.txt")
	if err := os.WriteFile(victim, []byte("A"), 0o644); err != nil {
		t.Fatal(err)
	}
	f, err := openOpHandle(root, victim)
	if err != nil {
		t.Fatalf("openOpHandle: %v", err)
	}

	if err := os.Rename(victim, filepath.Join(root, "victim.bak")); err != nil {
		_ = f.Close()
		t.Fatal(err)
	}
	makeJunction(t, victim, t.TempDir())

	if err := removeByHandleFn(f); err != nil {
		_ = f.Close()
		t.Fatalf("removeByHandle: %v", err)
	}
	_ = f.Close() // 关闭即提交删除

	if _, err := os.Stat(filepath.Join(root, "victim.bak")); !os.IsNotExist(err) {
		t.Errorf("原对象（现名 victim.bak）应被删掉，实际 %v", err)
	}
	if _, err := os.Lstat(victim); err != nil {
		t.Errorf("换入的 junction 不应被删掉: %v", err)
	}
}

func TestGetFinalPathBufferRetry(t *testing.T) {
	root := canonRoot(t, t.TempDir())
	path := filepath.Join(root, "a.txt")
	if err := os.WriteFile(path, []byte("x"), 0o644); err != nil {
		t.Fatal(err)
	}
	f := openWinProbe(t, path, 0)
	final, err := finalPathOfFile(f)
	if err != nil {
		t.Fatalf("finalPathOfFile: %v", err)
	}
	if got := winStripLongPathPrefix(final); got != path {
		t.Errorf("final path = %q，剥前缀后 %q；期望 %q", final, got, path)
	}
}
