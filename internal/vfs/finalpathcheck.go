package vfs

// finalpathcheck.go —— 「打开之后再校验」第二层的可移植骨架。
//
// 第一层（path.go / winreparse.go）在打开前按路径问内核，挡住静态 junction
// 逃逸；但校验与真正打开之间有时间窗，攻击者可在窗口里把目录项换成指向
// 共享外的 junction。第二层必须在**本次要用的那个已打开句柄**上取 final path，
// 不合规就关句柄、返回 ErrPermission。
//
// 平台实现放在 finalpathcheck_{windows,other}.go；这里的包变量是注入点，
// 让不带 Windows 的开发机也能用假实现证明「判定规则 + 接线 + 失败关句柄」
// 真的成立（见 finalpathcheck_test.go）。

import (
	"fmt"
	"os"
)

var (
	openedPathCheck  = checkOpenedHostPath
	openOpHandle     = openOperationHandle
	openOpDirHandle  = openOperationDirHandle
	renameByHandleFn = renameByHandle
	removeByHandleFn = removeByHandle
)

// verifyOpenedPath 校验已打开句柄的最终落点仍在共享根内。
func verifyOpenedPath(root string, f *os.File) error {
	return openedPathCheck(root, f)
}

// winCheckFinalPath 用仓库既有的 Windows 路径规则做包含性判定，失败方向是拒绝。
//
// 两边都要 strip \\?\ 前缀：Resolver.root 是 EvalSymlinks 得到的普通 DOS 路径，
// GetFinalPathNameByHandleW 返回的是 \\?\C:\... 形式，不剥前缀会「拒绝一切」。
func winCheckFinalPath(root, final string) error {
	if !winPathContains(winStripLongPathPrefix(root), winStripLongPathPrefix(final)) {
		return fmt.Errorf("%w: 已打开句柄的最终落点落在共享外: %q", ErrPermission, final)
	}
	return nil
}
