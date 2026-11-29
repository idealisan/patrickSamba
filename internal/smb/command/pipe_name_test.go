package command

import "testing"

// TestNormalizePipeName 覆盖 Windows 常见的 \srvsvc 与完整 \PIPE\srvsvc
// 两种写法，二者必须归一到同一个管道名。
func TestNormalizePipeName(t *testing.T) {
	cases := map[string]string{
		`srvsvc`:          `srvsvc`,
		`\srvsvc`:         `srvsvc`,
		`/srvsvc`:         `srvsvc`,
		`PIPE\srvsvc`:     `srvsvc`,
		`\PIPE\srvsvc`:    `srvsvc`,
		`pipe/srvsvc`:     `srvsvc`,
		`\Pipe\SRVSVC`:    `srvsvc`,
		`\PIPE\净月\srvsvc`: `净月\srvsvc`, // 多余路径分隔符仍留给后续拒绝
	}
	for raw, want := range cases {
		if got := normalizePipeName(raw); got != want {
			t.Errorf("normalizePipeName(%q) = %q, want %q", raw, got, want)
		}
	}
}
