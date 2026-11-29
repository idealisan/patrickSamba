package server

import (
	"errors"
	"fmt"
	"log/slog"
	"strings"

	"github.com/idealisan/patrickSamba/internal/auth"
	"github.com/idealisan/patrickSamba/internal/dcerpc"
	"github.com/idealisan/patrickSamba/internal/dcerpc/srvsvc"
	"github.com/idealisan/patrickSamba/internal/smb/command"
)

// IPC$ 上的命名管道装配。
//
// 分层说明（AGENTS.md §5）：`internal/smb/command` 只定义 PipeOpener/Pipe
// 两个消费侧接口，**不 import internal/dcerpc** —— DCERPC 是 IPC$ 之上的载荷，
// 不是 SMB 协议的一部分。真正的装配放在这里（server 层在 command 之上，
// 依赖方向仍然是自上而下）。

// srvsvcPipeName 是共享枚举用的命名管道（MS-SRVS）。
//
// 客户端可能写成 `srvsvc` 或 `pipe\srvsvc`，command 层已经把名字统一成
// 小写且去掉前导反斜杠，这里再兜一次 `pipe\` 前缀。
const srvsvcPipeName = "srvsvc"

// STYPE_* 是 SHARE_INFO_1 的共享类型（MS-SRVS §2.2.2.4）。
const (
	stypeDiskTree uint32 = 0x00000000
	stypeIPC      uint32 = 0x00000003
	// stypeSpecial 标记隐藏共享（名字以 $ 结尾的那些）。
	stypeSpecial uint32 = 0x80000000
)

// pipeOpener 把 command.PipeOpener 适配到 internal/dcerpc。
type pipeOpener struct {
	settings *command.Settings
}

// NewPipeOpener 构造 IPC$ 的命名管道后端。
//
// 返回的对象只读且并发安全，整个 Server 共用一个即可。
func NewPipeOpener(settings *command.Settings) command.PipeOpener {
	return &pipeOpener{settings: settings}
}

// OpenPipe 实现 command.PipeOpener。
func (o *pipeOpener) OpenPipe(name string, id *auth.Identity) (command.Pipe, error) {
	name = strings.TrimPrefix(name, `pipe\`)
	name = strings.TrimPrefix(name, "pipe/")

	if name != srvsvcPipeName {
		return nil, command.ErrNoSuchPipe
	}

	h := srvsvc.NewHandler(&shareLister{settings: o.settings, id: id})
	h.ServerName = o.settings.ServerName
	h.ServerComment = o.settings.Domain

	p, err := dcerpc.OpenPipe(name, h)
	if err != nil {
		return nil, err
	}
	return &pipeAdapter{p: p}, nil
}

// pipeAdapter 把 dcerpc 的流式 Write/Read 适配成 command.Pipe 的
// 单次 Transact 语义。
//
// DCERPC over SMB 是严格的请求/响应消息模式，两种形态是等价的；
// 用 Transact 表达可以让 SMB 层不必关心「写了多少、还能读多少」。
type pipeAdapter struct {
	p dcerpc.Pipe
}

// Transact 实现 command.Pipe。
func (a *pipeAdapter) Transact(in []byte, maxOut int) ([]byte, error) {
	slog.Default().Debug("pipe Transact", "in_len", len(in), "max_out", maxOut)
	if len(in) > 0 {
		n := len(in)
		if n > 64 {
			n = 64
		}
		slog.Default().Debug("pipe Transact input", "bytes", fmt.Sprintf("%x", in[:n]))
	}
	// 把 handler 产出的响应**全部**交回 SMB 层，由 Open.pipeOut 保管。
	// maxOut 仅作为后端单次取数上限，不再用来截断总长 —— 旧实现用
	// io.ReadAll 抽干后只返回 out[:maxOut]，超出部分永久丢弃，客户端
	// 拿更大缓冲重试也取不到完整 PDU。后端 dcerpc.Pipe.Transact 自带
	// ErrMoreData + Transact(nil, n) 的续取契约，正好用在这里。
	const fetchChunk = 64 * 1024
	const responseHardMax = 4 << 20
	chunkCap := fetchChunk
	if maxOut > 0 && maxOut < chunkCap {
		chunkCap = maxOut
	}
	all := make([]byte, 0, chunkCap)
	chunk, err := a.p.Transact(in, chunkCap)
	for {
		if err != nil && !errors.Is(err, dcerpc.ErrMoreData) {
			return nil, err
		}
		all = append(all, chunk...)
		if len(all) > responseHardMax {
			return nil, fmt.Errorf("pipe 响应超过 %d 字节上限", responseHardMax)
		}
		if !errors.Is(err, dcerpc.ErrMoreData) {
			break
		}
		chunk, err = a.p.Transact(nil, chunkCap)
	}
	slog.Default().Debug("pipe Transact output", "out_len", len(all),
		"bytes", fmt.Sprintf("%x", all[:min(len(all), 256)]))
	return all, nil
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}

// Close 实现 command.Pipe。
func (a *pipeAdapter) Close() error { return a.p.Close() }

// shareLister 把已装配的共享表适配成 dcerpc.ShareLister，
// 并按发起者身份过滤。
//
// 过滤放在这里而不是 dcerpc 里：授权知识属于配置层
// （AGENTS.md §1.1 C8，授权完全由配置决定）。
type shareLister struct {
	settings *command.Settings
	id       *auth.Identity
}

// Shares 实现 dcerpc.ShareLister。
func (l *shareLister) Shares() []dcerpc.ShareEntry {
	out := make([]dcerpc.ShareEntry, 0, len(l.settings.Shares))
	for _, sh := range l.settings.Shares {
		// 不可浏览的共享不出现在枚举里；IPC$ 是例外 ——
		// 客户端（含 smbclient -L 与 Windows 资源管理器）期待看到它。
		if !sh.Browseable && !sh.IsIPC() {
			continue
		}
		// 连不上的共享也不该列出来，否则用户会看到一堆点不开的条目。
		if !sh.Authorize(l.id) {
			continue
		}

		t := stypeDiskTree
		if sh.IsIPC() {
			t = stypeIPC
		}
		// 名字以 $ 结尾的是隐藏共享（Windows 的约定）。
		if strings.HasSuffix(sh.Name, "$") {
			t |= stypeSpecial
		}

		out = append(out, dcerpc.ShareEntry{
			Name:   sh.Name,
			Type:   t,
			Remark: sh.Comment,
		})
	}
	return out
}
