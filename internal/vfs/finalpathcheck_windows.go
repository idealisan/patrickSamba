//go:build windows

package vfs

// Windows 侧的第二层实现：对**已经打开的句柄**取 final path 并判包含性；
// Rename/Remove 也改成在已校验句柄上执行，消除「校验后换名」的时间窗。
//
// 用到的 GetFinalPathNameByHandleW 是 x/sys/windows 的现成包装（见
// winreparse_windows.go 的 finalPathOf），不引入任何新的 DLL 加载点，
// 符合 AGENTS.md §1.2 的 C9 白名单。

import (
	"fmt"
	"os"
	"unsafe"

	"golang.org/x/sys/windows"
)

func checkOpenedHostPath(root string, f *os.File) error {
	final, err := finalPathOfFile(f)
	if err != nil {
		return fmt.Errorf("%w: GetFinalPathNameByHandleW 失败: %v", ErrPermission, err)
	}
	return winCheckFinalPath(root, final)
}

// openOperationHandle 为 Rename/Remove 打开带 DELETE 权限的操作句柄。
// FILE_FLAG_OPEN_REPARSE_POINT 保证拿到的是目录项本身而不是 junction 目标，
// 随后 checkOpenedHostPath 会在该句柄上做第二层校验：
// 不合规立刻关句柄，绝不把可用于操作的句柄交出去。
func openOperationHandle(root, path string) (*os.File, error) {
	return openOpHandleWithAccess(root, path,
		windows.DELETE|windows.FILE_READ_ATTRIBUTES)
}

// openOperationDirHandle 是 Rename 目标父目录的已校验句柄，
// 作为 FILE_RENAME_INFO.RootDirectory 传入，使目标父目录也不可被换链。
// RootDirectory 句柄必须带 SYNCHRONIZE，且不能带 OPEN_REPARSE_POINT
// （否则 FILE_RENAME_INFO 会拒绝这个句柄）。它同样要做第二层校验。
func openOperationDirHandle(root, dir string) (*os.File, error) {
	p, err := windows.UTF16PtrFromString(dir)
	if err != nil {
		return nil, ErrInvalidPath
	}
	h, err := windows.CreateFile(p,
		windows.SYNCHRONIZE|windows.FILE_TRAVERSE|windows.FILE_READ_ATTRIBUTES,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING, windows.FILE_FLAG_BACKUP_SEMANTICS, 0)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: dir, Err: err}
	}
	f := os.NewFile(uintptr(h), dir)
	if err := checkOpenedHostPath(root, f); err != nil {
		_ = f.Close()
		return nil, err
	}
	return f, nil
}

func openOpHandleWithAccess(root, path string, access uint32) (*os.File, error) {
	p, err := windows.UTF16PtrFromString(path)
	if err != nil {
		return nil, ErrInvalidPath
	}
	h, err := windows.CreateFile(p, access,
		windows.FILE_SHARE_READ|windows.FILE_SHARE_WRITE|windows.FILE_SHARE_DELETE,
		nil, windows.OPEN_EXISTING,
		windows.FILE_FLAG_BACKUP_SEMANTICS|winFileFlagOpenReparsePoint, 0)
	if err != nil {
		return nil, &os.PathError{Op: "open", Path: path, Err: err}
	}
	f := os.NewFile(uintptr(h), path)
	if err := checkOpenedHostPath(root, f); err != nil {
		_ = f.Close()
		return nil, err
	}
	return f, nil
}

// fileRenameInfo 是 SetFileInformationByHandle(FileRenameInfo) 的缓冲区布局。
// 末尾 FileName 是变长数组，这里按 1 个元素声明、运行时按名字长度扩容。
type fileRenameInfo struct {
	ReplaceIfExists byte
	_               [3]byte
	RootDirectory   windows.Handle
	FileNameLength  uint32
	FileName        [1]uint16
}

// renameByHandle 在已校验的源句柄上原子改名。
//
// 实测：Win32 的 SetFileInformationByHandle(FileRenameInfo) 对**非 NULL 的
// RootDirectory 一律回 ERROR_INVALID_PARAMETER(87)**，所以这里固定用 NULL +
// 完整目标路径（FileNameLength 为字节数、不带结尾 NUL）。
// dstDir 参数仍由调用方打开并做第二层校验，确保目标父目录在改名前是安全的；
// 它不作为 RootDirectory 传入。残留风险：父目录在校验后被换链，需
// NtSetInformationFile(RootDirectory) 才能彻底消除，见 docs 勘误 §11.6。
func renameByHandle(src, dstDir *os.File, fullPath string, replace bool) error {
	_ = dstDir
	nameU16, err := windows.UTF16FromString(fullPath)
	if err != nil {
		return ErrInvalidPath
	}
	if n := len(nameU16); n > 0 && nameU16[n-1] == 0 {
		nameU16 = nameU16[:n-1] // FileNameLength 不需要结尾 NUL
	}
	if len(nameU16) == 0 {
		return ErrInvalidPath
	}
	size := int(unsafe.Sizeof(fileRenameInfo{})) + (len(nameU16)-1)*2
	buf := make([]byte, size)
	ri := (*fileRenameInfo)(unsafe.Pointer(&buf[0]))
	if replace {
		ri.ReplaceIfExists = 1
	}
	ri.RootDirectory = 0
	ri.FileNameLength = uint32(len(nameU16) * 2)
	copy(unsafe.Slice(&ri.FileName[0], len(nameU16)), nameU16)
	return windows.SetFileInformationByHandle(windows.Handle(src.Fd()),
		windows.FileRenameInfo, (*byte)(unsafe.Pointer(&buf[0])), uint32(size))
}

type fileDispositionInfo struct{ Delete byte }

// removeByHandle 在已校验句柄上标记删除；调用方 Close() 即提交。
func removeByHandle(f *os.File) error {
	di := fileDispositionInfo{Delete: 1}
	return windows.SetFileInformationByHandle(windows.Handle(f.Fd()),
		windows.FileDispositionInfo, (*byte)(unsafe.Pointer(&di)), uint32(unsafe.Sizeof(di)))
}
