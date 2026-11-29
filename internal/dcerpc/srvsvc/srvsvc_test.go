package srvsvc

import (
	"bytes"
	"encoding/binary"
	"errors"
	"io"
	"testing"
	"time"

	"github.com/idealisan/patrickSamba/internal/dcerpc"
)

type fakeLister struct{ shares []dcerpc.ShareEntry }

func (f fakeLister) Shares() []dcerpc.ShareEntry { return f.shares }

func sampleShares() []dcerpc.ShareEntry {
	return []dcerpc.ShareEntry{
		{Name: "public", Type: 0x00000000, Remark: "Public files"},
		{Name: "IPC$", Type: 0x00000003 | 0x80000000, Remark: "IPC"},
	}
}

// bindPDU 构造一次真实的 srvsvc bind（context 0，NDR32）。
func bindPDU(callID uint32) []byte {
	return dcerpc.MarshalBind(callID, 4280, []dcerpc.ContextElem{{
		ContextID:          0,
		AbstractSyntaxUUID: srvsvcUUID,
		AbstractSyntaxVer:  3,
		TransferSyntaxes: []dcerpc.TransferSyntax{{
			UUID:    dcerpc.NDR32TransferSyntax,
			Version: dcerpc.NDR32TransferVersion,
		}},
	}})
}

// alterContextPDU 把 bind 的 PTYPE 改成 14，body 线格式完全相同。
func alterContextPDU(callID uint32, ctxID uint16) []byte {
	b := dcerpc.MarshalBind(callID, 4280, []dcerpc.ContextElem{{
		ContextID:          ctxID,
		AbstractSyntaxUUID: srvsvcUUID,
		AbstractSyntaxVer:  3,
		TransferSyntaxes: []dcerpc.TransferSyntax{{
			UUID:    dcerpc.NDR32TransferSyntax,
			Version: dcerpc.NDR32TransferVersion,
		}},
	}})
	b[2] = dcerpc.PTYPEAlterContext
	return b
}

// setRequestContext 改写 request PDU 的 context_id（公共头 16 字节 + body 偏移 4）。
func setRequestContext(req []byte, ctxID uint16) {
	binary.LittleEndian.PutUint16(req[20:22], ctxID)
}

// newBoundHandler 走真实 bind 流程创建一个已绑定 context 0 的 Handler。
// association 状态引入后，未 bind 直接请求必须回 context_mismatch。
func newBoundHandler(t *testing.T) *Handler {
	t.Helper()
	h := NewHandler(fakeLister{sampleShares()})
	resp, err := h.Handle(bindPDU(99))
	if err != nil {
		t.Fatalf("bind: %v", err)
	}
	pdu, err := dcerpc.ParsePDU(resp)
	if err != nil || pdu.PType != dcerpc.PTYPEBindAck {
		t.Fatalf("bind 应答 = %v, err = %v", pdu, err)
	}
	return h
}

// ---- 请求构造（测试用，与 dcerpc.MarshalRequest 配合） ----

// buildEnumAllReq 复刻 smbclient 真实发出的 NetrShareEnum 请求布局
// （见 TestDecodeEnumAllReqFromCapture 的抓包）。
func buildEnumAllReq(callID, level uint32) []byte {
	e := dcerpc.NewNdrEnc(binary.LittleEndian)
	e.Ptr(func() { e.WString("127.0.0.1") }) // ServerName
	e.U32(level)                             // SHARE_ENUM_STRUCT.Level
	e.U32(level)                             // 联合 switch
	e.Ptr(func() {                           // 容器：客户端传空
		e.U32(0)
		e.Ptr(nil)
	})
	e.U32(0xFFFFFFFF)          // PreferedMaximumLength
	e.Ptr(func() { e.U32(0) }) // ResumeHandle
	return dcerpc.MarshalRequest(callID, 0, opnumNetShareEnumAll, e.Bytes())
}

func buildGetInfoReq(callID uint32, netName string, level uint32) []byte {
	e := dcerpc.NewNdrEnc(binary.LittleEndian)
	e.Ptr(func() { e.WString("") })      // ServerName
	e.Ptr(func() { e.WString(netName) }) // NetName
	e.U32(level)
	return dcerpc.MarshalRequest(callID, 0, opnumNetShareGetInfo, e.Bytes())
}

func buildServerGetInfoReq(callID, level uint32) []byte {
	e := dcerpc.NewNdrEnc(binary.LittleEndian)
	e.Ptr(func() { e.WString("") }) // ServerName
	e.U32(level)
	return dcerpc.MarshalRequest(callID, 0, opnumNetServerGetInfo, e.Bytes())
}

// ---- 响应解码（测试用，镜像 marshal 结构） ----

func decodeEnumAllResp(t *testing.T, stub []byte) (level uint32, entries []dcerpc.ShareEntry, werr uint32) {
	t.Helper()
	d := dcerpc.NewNdrDec(stub, binary.LittleEndian)
	level = d.U32()
	if sw := d.U32(); sw != level {
		t.Fatalf("联合 switch = %d, 应等于 Level %d", sw, level)
	}
	d.Ptr(func() { // 容器
		_ = d.U32() // EntriesRead
		d.Ptr(func() {
			mc := int(d.U32())
			entries = make([]dcerpc.ShareEntry, mc)
			d.Deferred(func() {
				for i := 0; i < mc; i++ {
					idx := i // 避免闭包捕获循环变量
					d.Ptr(func() { entries[idx].Name = d.WString() })
					if level == 1 {
						entries[idx].Type = d.U32()
						d.Ptr(func() { entries[idx].Remark = d.WString() })
					}
				}
			})
		})
	})
	_ = d.U32() // TotalEntries（ref 指针，直接是值）
	d.Ptr(func() { d.U32() })
	werr = d.U32()
	if err := d.Err(); err != nil {
		t.Fatalf("decode EnumAll: %v", err)
	}
	return
}

func decodeGetInfoResp(t *testing.T, stub []byte) (present bool, e dcerpc.ShareEntry, werr uint32) {
	t.Helper()
	d := dcerpc.NewNdrDec(stub, binary.LittleEndian)
	level := d.U32()
	d.Ptr(func() {
		present = true
		d.Deferred(func() {
			d.Ptr(func() { e.Name = d.WString() })
			if level != 0 {
				e.Type = d.U32()
				d.Ptr(func() { e.Remark = d.WString() })
			}
		})
	})
	werr = d.U32()
	if err := d.Err(); err != nil {
		t.Fatalf("decode GetInfo: %v", err)
	}
	return
}

func decodeServerGetInfoResp(t *testing.T, stub []byte) (present bool, name, comment string, svType uint32, werr uint32) {
	t.Helper()
	d := dcerpc.NewNdrDec(stub, binary.LittleEndian)
	_ = d.U32() // 联合 switch
	d.Ptr(func() {
		present = true
		d.Deferred(func() {
			_ = d.U32() // platform_id
			d.Ptr(func() { name = d.WString() })
			_ = d.U32() // version_major
			_ = d.U32() // version_minor
			svType = d.U32()
			d.Ptr(func() { comment = d.WString() })
		})
	})
	werr = d.U32()
	if err := d.Err(); err != nil {
		t.Fatalf("decode ServerGetInfo: %v", err)
	}
	return
}

// realEnumAllReqStub 是 smbclient 4.22 发出的 NetrShareEnum(level=1) 请求 stub，
// 由本服务端在管道入口抓下（AGENTS.md §3：字节向量取自真实抓包）。
//
// 它同时证明了 NDR 的一个关键点：**顶层参数的指针 referent 紧跟指针内联**，
// 而不是延迟到整个 stub 末尾。
var realEnumAllReqStub = []byte{
	0x00, 0x00, 0x02, 0x00, // ServerName referent id
	0x0a, 0x00, 0x00, 0x00, // max_count = 10
	0x00, 0x00, 0x00, 0x00, // offset
	0x0a, 0x00, 0x00, 0x00, // actual_count = 10
	0x31, 0x00, 0x32, 0x00, 0x37, 0x00, 0x2e, 0x00, 0x30, 0x00,
	0x2e, 0x00, 0x30, 0x00, 0x2e, 0x00, 0x31, 0x00, 0x00, 0x00, // "127.0.0.1\0"
	0x01, 0x00, 0x00, 0x00, // SHARE_ENUM_STRUCT.Level = 1
	0x01, 0x00, 0x00, 0x00, // 联合 switch = 1
	0x04, 0x00, 0x02, 0x00, // Level1 容器 referent id
	0x00, 0x00, 0x00, 0x00, // EntriesRead = 0
	0x00, 0x00, 0x00, 0x00, // Buffer = NULL
	0xff, 0xff, 0xff, 0xff, // PreferedMaximumLength = 0xFFFFFFFF
	0x08, 0x00, 0x02, 0x00, // ResumeHandle referent id
	0x00, 0x00, 0x00, 0x00, // *ResumeHandle = 0
}

func TestDecodeEnumAllReqFromCapture(t *testing.T) {
	r, err := decodeEnumAllReq(realEnumAllReqStub)
	if err != nil {
		t.Fatalf("decodeEnumAllReq: %v", err)
	}
	if r.ServerName != "127.0.0.1" {
		t.Errorf("ServerName = %q, want 127.0.0.1", r.ServerName)
	}
	if r.Level != 1 {
		t.Errorf("Level = %d, want 1", r.Level)
	}
	if !r.HasResume || r.Resume != 0 {
		t.Errorf("ResumeHandle: has=%v v=%d", r.HasResume, r.Resume)
	}
}

// ---- 测试 ----

func TestNetShareEnumAllLevel1(t *testing.T) {
	h := newBoundHandler(t)
	resp, _ := h.Handle(buildEnumAllReq(1, 1))
	pdu, err := dcerpc.ParsePDU(resp)
	if err != nil {
		t.Fatalf("ParsePDU: %v", err)
	}
	if pdu.PType != dcerpc.PTYPEResponse {
		t.Fatalf("PType = %d, want response", pdu.PType)
	}
	level, entries, werr := decodeEnumAllResp(t, pdu.Stub)
	if werr != werrOK {
		t.Fatalf("WERROR = %#x, want OK", werr)
	}
	if level != 1 {
		t.Fatalf("level = %d", level)
	}
	if len(entries) != 2 {
		t.Fatalf("entries = %d, want 2", len(entries))
	}
	if entries[0].Name != "public" || entries[0].Type != 0x00000000 || entries[0].Remark != "Public files" {
		t.Errorf("entry[0] 不符: %+v", entries[0])
	}
	if entries[1].Name != "IPC$" || entries[1].Type != (0x00000003|0x80000000) || entries[1].Remark != "IPC" {
		t.Errorf("entry[1] 不符: %+v", entries[1])
	}
}

func TestNetShareEnumAllLevel0(t *testing.T) {
	h := newBoundHandler(t)
	resp, _ := h.Handle(buildEnumAllReq(2, 0))
	pdu, _ := dcerpc.ParsePDU(resp)
	level, entries, werr := decodeEnumAllResp(t, pdu.Stub)
	if werr != werrOK || level != 0 || len(entries) != 2 {
		t.Fatalf("level=%d werr=%#x entries=%d", level, werr, len(entries))
	}
	if entries[0].Name != "public" || entries[0].Type != 0 || entries[0].Remark != "" {
		t.Errorf("level0 应只有名称: %+v", entries[0])
	}
}

func TestNetShareEnumAllUnsupportedLevel(t *testing.T) {
	h := newBoundHandler(t)
	resp, _ := h.Handle(buildEnumAllReq(3, 2))
	pdu, _ := dcerpc.ParsePDU(resp)
	_, entries, werr := decodeEnumAllResp(t, pdu.Stub)
	if werr != werrNotSupported {
		t.Fatalf("WERROR = %#x, want WERR_NOT_SUPPORTED", werr)
	}
	if len(entries) != 0 {
		t.Fatalf("不支持 level 时 union 应为空，得到 %d 项", len(entries))
	}
}

func TestUnknownOpnumReturnsFault(t *testing.T) {
	h := newBoundHandler(t)
	req := dcerpc.MarshalRequest(9, 0, 99, []byte{0x01, 0x02})
	resp, _ := h.Handle(req)
	pdu, err := dcerpc.ParsePDU(resp)
	if err != nil {
		t.Fatalf("ParsePDU: %v", err)
	}
	if pdu.PType != dcerpc.PTYPEFault {
		t.Fatalf("PType = %d, want fault", pdu.PType)
	}
	if pdu.Status != dcerpc.NCAStatusOpRangeError {
		t.Errorf("status = %#x", pdu.Status)
	}
}

func TestNetShareGetInfo(t *testing.T) {
	h := newBoundHandler(t)

	// 找到存在的共享。
	resp, _ := h.Handle(buildGetInfoReq(4, "public", 1))
	pdu, _ := dcerpc.ParsePDU(resp)
	present, e, werr := decodeGetInfoResp(t, pdu.Stub)
	if !present || werr != werrOK {
		t.Fatalf("present=%v werr=%#x", present, werr)
	}
	if e.Name != "public" || e.Remark != "Public files" {
		t.Errorf("GetInfo 结果不符: %+v", e)
	}

	// 不存在的共享 → NERR_NetNameNotFound，union 为空。
	resp2, _ := h.Handle(buildGetInfoReq(5, "nope", 1))
	pdu2, _ := dcerpc.ParsePDU(resp2)
	present2, _, werr2 := decodeGetInfoResp(t, pdu2.Stub)
	if present2 || werr2 != nerrNetNameNotFound {
		t.Errorf("不存在共享应回 NERR_NetNameNotFound: present=%v werr=%#x", present2, werr2)
	}
}

func TestNetServerGetInfo101(t *testing.T) {
	h := newBoundHandler(t)
	h.ServerName = "STUPIDSAMBA"
	h.ServerComment = "my server"
	resp, _ := h.Handle(buildServerGetInfoReq(6, 101))
	pdu, _ := dcerpc.ParsePDU(resp)
	present, name, comment, svType, werr := decodeServerGetInfoResp(t, pdu.Stub)
	if !present || werr != werrOK {
		t.Fatalf("present=%v werr=%#x", present, werr)
	}
	if name != "STUPIDSAMBA" {
		t.Errorf("name = %q", name)
	}
	if comment != "my server" {
		t.Errorf("comment = %q", comment)
	}
	if svType != 0x00800002 {
		t.Errorf("type = %#x", svType)
	}
}

func TestPipeIntegration(t *testing.T) {
	h := newBoundHandler(t)
	pipe, err := dcerpc.OpenPipe("srvsvc", h)
	if err != nil {
		t.Fatalf("OpenPipe: %v", err)
	}
	// 把完整请求写进管道，应能从 Read 拿到完整响应。
	req := buildEnumAllReq(7, 1)
	if _, err := pipe.Write(req); err != nil {
		t.Fatalf("Write: %v", err)
	}
	out := make([]byte, 4096)
	n, err := pipe.Read(out)
	if err != nil {
		t.Fatalf("Read: %v", err)
	}
	if n == 0 {
		t.Fatal("Read 返回 0 字节")
	}
	pdu, err := dcerpc.ParsePDU(out[:n])
	if err != nil {
		t.Fatalf("ParsePDU: %v", err)
	}
	if pdu.PType != dcerpc.PTYPEResponse {
		t.Fatalf("PType = %d", pdu.PType)
	}
	_, entries, werr := decodeEnumAllResp(t, pdu.Stub)
	if werr != werrOK || len(entries) != 2 {
		t.Fatalf("经 Pipe 往返失败: werr=%#x entries=%d", werr, len(entries))
	}
}

// TestPipeReadAll 覆盖 server 层的实际用法：Write 之后用 io.ReadAll 一次读完。
// Read 在缓冲取空后必须返回 io.EOF，否则 io.ReadAll 会死循环。
func TestPipeReadAll(t *testing.T) {
	h := newBoundHandler(t)
	pipe, err := dcerpc.OpenPipe("srvsvc", h)
	if err != nil {
		t.Fatalf("OpenPipe: %v", err)
	}
	if _, err := pipe.Write(buildEnumAllReq(7, 1)); err != nil {
		t.Fatalf("Write: %v", err)
	}

	done := make(chan []byte, 1)
	go func() {
		b, err := io.ReadAll(pipe)
		if err != nil {
			t.Errorf("ReadAll: %v", err)
		}
		done <- b
	}()
	select {
	case b := <-done:
		if _, err := dcerpc.ParsePDU(b); err != nil {
			t.Fatalf("ReadAll 结果不是完整 PDU: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("io.ReadAll 死循环：Read 在缓冲取空后没有返回 io.EOF")
	}
}

// TestAuthenticatedBindFailsClosed：没有 SSP 时带 verifier 的 bind 必须明确拒绝，
// 不能静默接受让客户端一直等 CHALLENGE。
func TestAuthenticatedBindFailsClosed(t *testing.T) {
	h := NewHandler(fakeLister{sampleShares()})
	b := bindPDU(130)
	b = append(b, 0x0a, 0x02, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00) // sec_trailer
	b = append(b, 0xde, 0xad, 0xbe, 0xef)                         // 4 字节 verifier token
	le := binary.LittleEndian
	le.PutUint16(b[10:12], 4)
	le.PutUint16(b[8:10], uint16(len(b)))
	resp, err := h.Handle(b)
	if err != nil {
		t.Fatal(err)
	}
	pdu, err := dcerpc.ParsePDU(resp)
	if err != nil {
		t.Fatalf("ParsePDU: %v", err)
	}
	if pdu.PType != dcerpc.PTYPEBindNak {
		t.Fatalf("PType = %d, want bind_nak(13)", pdu.PType)
	}
	if pdu.Status != 8 {
		t.Errorf("reason = %d, want 8 (authentication type not recognized)", pdu.Status)
	}
}

// TestRequestOnUnboundContextFaults：未 bind 的 context 必须回 context_mismatch，
// 不能像以前那样照常处理再按 context 0 回包。
func TestRequestOnUnboundContextFaults(t *testing.T) {
	h := newBoundHandler(t)
	req := buildEnumAllReq(120, 1)
	setRequestContext(req, 3)
	resp, err := h.Handle(req)
	if err != nil {
		t.Fatal(err)
	}
	pdu, err := dcerpc.ParsePDU(resp)
	if err != nil {
		t.Fatalf("ParsePDU: %v", err)
	}
	if pdu.PType != dcerpc.PTYPEFault {
		t.Fatalf("PType = %d, want fault", pdu.PType)
	}
	if pdu.Status != dcerpc.NCAStatusContextMismatch {
		t.Errorf("status = %#x, want context_mismatch", pdu.Status)
	}
	if pdu.ContextID != 3 {
		t.Errorf("context_id = %d, want 3（必须回显）", pdu.ContextID)
	}
}

// TestAlterContextAddsContext：alter_context 只追加 context，回 15 而非 12，
// 随后新 context 的请求能正常处理并回显其 context_id。
func TestAlterContextAddsContext(t *testing.T) {
	h := newBoundHandler(t)
	resp, err := h.Handle(alterContextPDU(121, 1))
	if err != nil {
		t.Fatal(err)
	}
	ack, err := dcerpc.ParsePDU(resp)
	if err != nil {
		t.Fatalf("ParsePDU alter_context_resp: %v", err)
	}
	if ack.PType != dcerpc.PTYPEAlterContextResp {
		t.Fatalf("PType = %d, want 15 (alter_context_resp)", ack.PType)
	}
	if len(ack.Results) != 1 || ack.Results[0].Result != dcerpc.ResultAcceptance {
		t.Fatalf("results = %+v, want 1 acceptance", ack.Results)
	}

	req := buildEnumAllReq(122, 1)
	setRequestContext(req, 1)
	resp2, err := h.Handle(req)
	if err != nil {
		t.Fatal(err)
	}
	out, err := dcerpc.ParsePDU(resp2)
	if err != nil {
		t.Fatalf("ParsePDU response: %v", err)
	}
	if out.PType != dcerpc.PTYPEResponse || out.ContextID != 1 {
		t.Errorf("PType=%d ContextID=%d, want response/1", out.PType, out.ContextID)
	}
}

// TestAlterContextAllRejectedKeepsBinding：alter_context 全拒也不能丢掉原绑定。
func TestAlterContextAllRejectedKeepsBinding(t *testing.T) {
	h := newBoundHandler(t)
	bad := dcerpc.MarshalBind(123, 4280, []dcerpc.ContextElem{{
		ContextID:          2,
		AbstractSyntaxUUID: dcerpc.UUID{},
		AbstractSyntaxVer:  1,
		TransferSyntaxes: []dcerpc.TransferSyntax{{
			UUID: dcerpc.NDR32TransferSyntax, Version: dcerpc.NDR32TransferVersion,
		}},
	}})
	bad[2] = dcerpc.PTYPEAlterContext
	resp, err := h.Handle(bad)
	if err != nil {
		t.Fatal(err)
	}
	ack, _ := dcerpc.ParsePDU(resp)
	if ack.PType != dcerpc.PTYPEAlterContextResp {
		t.Fatalf("PType = %d, want 15（全拒也要 alter_context_resp）", ack.PType)
	}
	if len(ack.Results) != 1 || ack.Results[0].Result != dcerpc.ResultProviderReject {
		t.Fatalf("results = %+v, want 1 provider_reject", ack.Results)
	}
	// 原有 context 0 仍然可用。
	out, err := h.Handle(buildEnumAllReq(124, 1))
	if err != nil {
		t.Fatal(err)
	}
	if p, _ := dcerpc.ParsePDU(out); p.PType != dcerpc.PTYPEResponse {
		t.Errorf("alter_context 全拒后 context 0 失效: PType=%d", p.PType)
	}
}

// TestPipeTransactTruncate 验证 maxOut 截断不会丢字节：
// NetShareEnumAll 的响应通常超过客户端首个 READ 缓冲，剩余部分必须还能取到。
func TestPipeTransactTruncate(t *testing.T) {
	h := newBoundHandler(t)
	pipe, err := dcerpc.OpenPipe("srvsvc", h)
	if err != nil {
		t.Fatalf("OpenPipe: %v", err)
	}

	// 先量一次完整响应长度。
	full, err := dcerpc.OpenPipe("srvsvc", newBoundHandler(t))
	if err != nil {
		t.Fatalf("OpenPipe: %v", err)
	}
	whole, err := full.Transact(buildEnumAllReq(7, 1), 0)
	if err != nil {
		t.Fatalf("Transact(maxOut=0): %v", err)
	}
	if len(whole) < 32 {
		t.Fatalf("完整响应过短: %d", len(whole))
	}

	// 再用一个小得多的 maxOut 分两次取。
	cut := 16
	head, err := pipe.Transact(buildEnumAllReq(7, 1), cut)
	if !errors.Is(err, dcerpc.ErrMoreData) {
		t.Fatalf("截断时应返回 ErrMoreData，得到 %v", err)
	}
	if len(head) != cut {
		t.Fatalf("首段长度 = %d, want %d", len(head), cut)
	}
	tail, err := pipe.Transact(nil, 0)
	if err != nil {
		t.Fatalf("取剩余: %v", err)
	}
	got := append(append([]byte{}, head...), tail...)
	if !bytes.Equal(got, whole) {
		t.Fatalf("截断丢字节: 拼回 %d 字节, 完整 %d 字节", len(got), len(whole))
	}
}
