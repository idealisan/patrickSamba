//go:build !windows

package vfs

// 非 Windows 平台：没有 GetFinalPathNameByHandleW 这回事。
// 校验恒成功（POSIX 侧由 path.go 的 O_NOFOLLOW + 根目录约束负责），
// 句柄式 Rename/Remove 明确报 ErrNotSupported，让调用方回落到原有路径式实现。

import "os"

func checkOpenedHostPath(root string, f *os.File) error { return nil }

func openOperationHandle(root, path string) (*os.File, error) {
	return nil, ErrNotSupported
}

func openOperationDirHandle(root, dir string) (*os.File, error) {
	return nil, ErrNotSupported
}

func renameByHandle(src, dstDir *os.File, fullPath string, replace bool) error {
	return ErrNotSupported
}

func removeByHandle(f *os.File) error { return ErrNotSupported }
