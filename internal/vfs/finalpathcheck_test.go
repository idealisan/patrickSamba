package vfs

// 平台无关的接线测试：用注入钩子证明「第二层真的被接上了」，而不是只证明
// 原语本身正确。Windows 上真 Win32 行为的回归在 finalpathcheck_windows_test.go。

import (
	"errors"
	"os"
	"testing"
)

func TestWinCheckFinalPathFailClosed(t *testing.T) {
	const root = `C:\srv\share`
	tests := []struct {
		name   string
		root   string
		final  string
		reject bool
	}{
		{"共享内", root, `\\?\C:\srv\share\a.txt`, false},
		{"共享外", root, `\\?\C:\Windows\System32\drivers\etc\hosts`, true},
		{"卷 GUID 形式判不出", root, `\\?\Volume{deadbeef}\a.txt`, true},
		{"根带长路径前缀", `\\?\C:\srv\share`, `\\?\C:\srv\share\a.txt`, false},
		{"空根", "", `\\?\C:\srv\share\a.txt`, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			err := winCheckFinalPath(tc.root, tc.final)
			if (err != nil) != tc.reject {
				t.Fatalf("winCheckFinalPath(%q, %q) = %v；reject=%v", tc.root, tc.final, err, tc.reject)
			}
			if tc.reject && !errors.Is(err, ErrPermission) {
				t.Errorf("拒绝时必须包装 ErrPermission，实际 %v", err)
			}
		})
	}
}

func TestVerifyOpenedPathRejectsAndClosesHandle(t *testing.T) {
	fs := newTestFS(t, false)
	writeFile(t, fs, "a.txt", "x")

	old := openedPathCheck
	t.Cleanup(func() { openedPathCheck = old })
	var captured *os.File
	calls := 0
	openedPathCheck = func(root string, f *os.File) error {
		calls++
		captured = f
		if root != fs.Root() {
			t.Errorf("hook 收到的 root = %q，期望 %q", root, fs.Root())
		}
		return ErrPermission
	}

	_, _, err := fs.Open(&OpenRequest{
		Path: "a.txt", Flags: OpenRead, Disposition: OpenExisting,
	})
	if !errors.Is(err, ErrPermission) {
		t.Fatalf("不合规句柄应返回 ErrPermission，实际 %v", err)
	}
	if calls != 1 {
		t.Fatalf("第二层校验应恰好调用 1 次，实际 %d", calls)
	}
	if captured == nil {
		t.Fatal("hook 没有拿到已打开的句柄")
	}
	// Windows 上关闭后的错误码是 ERROR_INVALID_HANDLE，不一定 errors.Is(os.ErrClosed)；
	// 这里只要求"不再是可用句柄"，跨平台语义一致。
	if _, err := captured.Stat(); err == nil {
		t.Error("不合规句柄必须被关闭，但 Stat 仍然成功")
	}
}

func TestVerifyOpenedPathCalledForDirectoryAndNotForAttrOnly(t *testing.T) {
	fs := newTestFS(t, false)
	if err := fs.Mkdir("d", 0); err != nil {
		t.Fatal(err)
	}

	old := openedPathCheck
	t.Cleanup(func() { openedPathCheck = old })
	calls := 0
	openedPathCheck = func(root string, f *os.File) error { calls++; return nil }

	if _, _, err := fs.Open(&OpenRequest{
		Path: "d", Flags: OpenRead | OpenDirectory, Disposition: OpenExisting,
	}); err != nil {
		t.Fatalf("目录打开失败: %v", err)
	}
	if calls != 1 {
		t.Errorf("目录打开应走第二层校验，调用 %d 次", calls)
	}

	// 仅查属性不产生真实句柄，自然也没有第二层校验可言。
	if _, _, err := fs.Open(&OpenRequest{
		Path: "d", Flags: OpenAttrOnly | OpenDirectory, Disposition: OpenExisting,
	}); err != nil {
		t.Fatalf("属性探测失败: %v", err)
	}
	if calls != 1 {
		t.Errorf("属性探测不应调用第二层校验，实际累计 %d 次", calls)
	}
}

func TestRenameRemovePreferHandleOperations(t *testing.T) {
	fs := newTestFS(t, false)
	writeFile(t, fs, "a.txt", "old")

	oldOpen, oldDir := openOpHandle, openOpDirHandle
	oldRename, oldRemove := renameByHandleFn, removeByHandleFn
	t.Cleanup(func() {
		openOpHandle, openOpDirHandle = oldOpen, oldDir
		renameByHandleFn, removeByHandleFn = oldRename, oldRemove
	})

	sentinel := errors.New("句柄式操作被调用")
	tmp, err := os.CreateTemp(t.TempDir(), "op-")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = tmp.Close() })

	openOpHandle = func(root, path string) (*os.File, error) { return tmp, nil }
	openOpDirHandle = func(root, dir string) (*os.File, error) { return tmp, nil }
	renameByHandleFn = func(src, dstDir *os.File, name string, replace bool) error {
		return sentinel
	}
	removeByHandleFn = func(f *os.File) error { return sentinel }

	if err := fs.Rename("a.txt", "b.txt", false); !errors.Is(err, sentinel) {
		t.Errorf("Rename 应优先走句柄式操作，实际 %v", err)
	}
	if err := fs.Remove("a.txt"); !errors.Is(err, sentinel) {
		t.Errorf("Remove 应优先走句柄式操作，实际 %v", err)
	}

	// 钩子报 ErrNotSupported 时必须回到原来的路径式行为，POSIX 零变化。
	openOpHandle = func(root, path string) (*os.File, error) { return nil, ErrNotSupported }
	renameByHandleFn = func(src, dstDir *os.File, name string, replace bool) error { return nil }
	removeByHandleFn = func(f *os.File) error { return nil }
	if err := fs.Rename("a.txt", "b.txt", false); err != nil {
		t.Errorf("回落到路径式 Rename 失败: %v", err)
	}
	if err := fs.Remove("b.txt"); err != nil {
		t.Errorf("回落到路径式 Remove 失败: %v", err)
	}
}
