package dcerpc

import (
	"encoding/binary"
	"testing"
)

var le = binary.LittleEndian

func TestMarshalBindAckRoundTrip(t *testing.T) {
	const sec = "\x5C\x50\x49\x50\x45\x5C\x73\x72\x76\x73\x76\x63" // "\PIPE\srvsvc"
	xfer := TransferSyntax{UUID: NDR32TransferSyntax, Version: NDR32TransferVersion}
	b := MarshalBindAck(0x1234, sec, []Result{{Result: ResultAcceptance, Syntax: xfer}}, 4280, 0)

	pdu, err := ParsePDU(b)
	if err != nil {
		t.Fatalf("ParsePDU: %v", err)
	}
	if pdu.PType != PTYPEBindAck {
		t.Errorf("PType = %d, want %d", pdu.PType, PTYPEBindAck)
	}
	if pdu.CallID != 0x1234 {
		t.Errorf("CallID = %#x, want 0x1234", pdu.CallID)
	}
	if pdu.AssocGroupID != 0x1234 {
		t.Errorf("AssocGroupID = %#x, want 0x1234（客户端传 0 时服务端必须分配非零值）", pdu.AssocGroupID)
	}
	if pdu.SecAddr != sec {
		t.Errorf("SecAddr = %q, want %q", pdu.SecAddr, sec)
	}
	if len(pdu.Results) != 1 {
		t.Fatalf("len(Results) = %d, want 1", len(pdu.Results))
	}
	if pdu.Results[0].Result != ResultAcceptance {
		t.Errorf("Result = %d, want acceptance(0)", pdu.Results[0].Result)
	}
	if !pdu.Results[0].Syntax.UUID.Equal(NDR32TransferSyntax) {
		t.Errorf("transfer syntax = %v, want NDR32", pdu.Results[0].Syntax.UUID)
	}
}

func TestMarshalFaultRoundTrip(t *testing.T) {
	b := MarshalFault(0x9, 7, NCAStatusOpRangeError)
	pdu, err := ParsePDU(b)
	if err != nil {
		t.Fatalf("ParsePDU: %v", err)
	}
	if pdu.PType != PTYPEFault {
		t.Errorf("PType = %d, want fault", pdu.PType)
	}
	if pdu.Status != NCAStatusOpRangeError {
		t.Errorf("Status = %#x, want %#x", pdu.Status, NCAStatusOpRangeError)
	}
	if pdu.CallID != 0x9 {
		t.Errorf("CallID = %#x", pdu.CallID)
	}
	if pdu.ContextID != 7 {
		t.Errorf("ContextID = %d, want 7（必须回显请求 context）", pdu.ContextID)
	}
}

func TestMarshalResponseRoundTrip(t *testing.T) {
	stub := []byte{0xAA, 0xBB, 0xCC, 0xDD, 0x01, 0x02}
	b := MarshalResponse(0x42, 7, stub)
	pdu, err := ParsePDU(b)
	if err != nil {
		t.Fatalf("ParsePDU: %v", err)
	}
	if pdu.PType != PTYPEResponse {
		t.Errorf("PType = %d", pdu.PType)
	}
	if pdu.ContextID != 7 {
		t.Errorf("ContextID = %d, want 7（必须回显请求 context）", pdu.ContextID)
	}
	if len(pdu.Stub) != len(stub) || pdu.Stub[0] != 0xAA {
		t.Errorf("Stub 往返失败: %v", pdu.Stub)
	}
	if pdu.Opnum != 0 {
		t.Errorf("Opnum 应为 0（response 不含 opnum）")
	}
}

// smbclientBind 是 smbclient 4.22（Samba）连 \PIPE\srvsvc 时发出的真实 bind PDU，
// 由本服务端在管道入口抓下来（AGENTS.md §3：字节向量取自真实抓包）。
//
// 要点：两个 presentation context —— ctx 0 用 NDR32，ctx 1 用
// "bind time feature negotiation" 伪 transfer syntax。
var smbclientBind = []byte{
	// —— 公共头 ——
	0x05, 0x00, 0x0b, 0x03, 0x10, 0x00, 0x00, 0x00, // ver/ptype=bind/flags/drep(小端)
	0x74, 0x00, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00, // frag_length=116 auth_length=0 call_id=1
	// —— bind body ——
	0xb8, 0x10, 0xb8, 0x10, // max_xmit=4280 max_recv=4280
	0x00, 0x00, 0x00, 0x00, // assoc_group_id
	0x02, 0x00, 0x00, 0x00, // n_context_elem=2 + reserved
	// ctx 0
	0x00, 0x00, 0x01, 0x00, // p_cont_id=0, n_transfer_syn=1, reserved
	0xc8, 0x4f, 0x32, 0x4b, 0x70, 0x16, 0xd3, 0x01,
	0x12, 0x78, 0x5a, 0x47, 0xbf, 0x6e, 0xe1, 0x88, // srvsvc UUID
	0x03, 0x00, 0x00, 0x00, // if_version = 3.0
	0x04, 0x5d, 0x88, 0x8a, 0xeb, 0x1c, 0xc9, 0x11,
	0x9f, 0xe8, 0x08, 0x00, 0x2b, 0x10, 0x48, 0x60, // NDR32
	0x02, 0x00, 0x00, 0x00, // if_version = 2.0（注意是 2，不是 0x00020000）
	// ctx 1
	0x01, 0x00, 0x01, 0x00, // p_cont_id=1, n_transfer_syn=1, reserved
	0xc8, 0x4f, 0x32, 0x4b, 0x70, 0x16, 0xd3, 0x01,
	0x12, 0x78, 0x5a, 0x47, 0xbf, 0x6e, 0xe1, 0x88, // srvsvc UUID
	0x03, 0x00, 0x00, 0x00,
	0x2c, 0x1c, 0xb7, 0x6c, 0x12, 0x98, 0x40, 0x45,
	0x03, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, 0x00, // bind time feature negotiation, 特性位 0x0003
	0x01, 0x00, 0x00, 0x00,
}

// TestParseBindFromCapture 用真实抓包验证 p_context_elem 的字段顺序
// （p_cont_id → n_transfer_syn → reserved → abstract_syntax → transfer_syntaxes）。
func TestParseBindFromCapture(t *testing.T) {
	srvsvcUUID := mustParseUUID("4b324fc8-1670-01d3-1278-5a47bf6ee188")

	pdu, err := ParsePDU(smbclientBind)
	if err != nil {
		t.Fatalf("ParsePDU: %v", err)
	}
	if pdu.PType != PTYPEBind || pdu.CallID != 1 {
		t.Fatalf("ptype=%d call_id=%d", pdu.PType, pdu.CallID)
	}
	if pdu.MaxXmitFrag != 4280 || pdu.MaxRecvFrag != 4280 {
		t.Errorf("max_xmit=%d max_recv=%d", pdu.MaxXmitFrag, pdu.MaxRecvFrag)
	}
	if len(pdu.ContextElems) != 2 {
		t.Fatalf("len(ContextElems) = %d, want 2", len(pdu.ContextElems))
	}
	for i, e := range pdu.ContextElems {
		if e.ContextID != uint16(i) {
			t.Errorf("ctx[%d].ContextID = %d", i, e.ContextID)
		}
		if !e.AbstractSyntaxUUID.Equal(srvsvcUUID) {
			t.Errorf("ctx[%d] abstract syntax = %v, want srvsvc", i, e.AbstractSyntaxUUID)
		}
		if e.AbstractSyntaxVer != 3 {
			t.Errorf("ctx[%d] if_version = %d, want 3", i, e.AbstractSyntaxVer)
		}
		if len(e.TransferSyntaxes) != 1 {
			t.Fatalf("ctx[%d] transfer 数 = %d", i, len(e.TransferSyntaxes))
		}
	}
	if !pdu.ContextElems[0].TransferSyntaxes[0].UUID.Equal(NDR32TransferSyntax) {
		t.Error("ctx0 应为 NDR32")
	}
	if pdu.ContextElems[0].TransferSyntaxes[0].Version != NDR32TransferVersion {
		t.Errorf("NDR32 if_version = %#x, want %#x",
			pdu.ContextElems[0].TransferSyntaxes[0].Version, NDR32TransferVersion)
	}
	flags, ok := IsBindTimeFeature(pdu.ContextElems[1].TransferSyntaxes[0].UUID)
	if !ok || flags != 0x0003 {
		t.Errorf("ctx1 应为 bind time feature negotiation, flags=%#x ok=%v", flags, ok)
	}
}

// TestNegotiateResultsFromCapture 验证 p_result_list 与 p_context_elem 一一对应：
// 少一项会让 Samba 按 frag_length 继续读并报 NT_STATUS_BUFFER_TOO_SMALL。
func TestNegotiateResultsFromCapture(t *testing.T) {
	srvsvcUUID := mustParseUUID("4b324fc8-1670-01d3-1278-5a47bf6ee188")
	pdu, err := ParsePDU(smbclientBind)
	if err != nil {
		t.Fatalf("ParsePDU: %v", err)
	}
	results, ok := NegotiateResults(pdu.ContextElems, srvsvcUUID)
	if !ok {
		t.Fatal("应至少接受一个 context")
	}
	if len(results) != 2 {
		t.Fatalf("len(results) = %d, want 2", len(results))
	}
	if results[0].Result != ResultAcceptance ||
		!results[0].Syntax.UUID.Equal(NDR32TransferSyntax) ||
		results[0].Syntax.Version != 2 {
		t.Errorf("results[0] = %+v, want acceptance + NDR32 v2", results[0])
	}
	if results[1].Result != ResultNegotiateAck || results[1].Reason != 0x0002 {
		t.Errorf("results[1] = %+v, want negotiate_ack + 特性位 0x0002", results[1])
	}

	ack := MarshalBindAck(pdu.CallID, `\PIPE\srvsvc`, results, 4280, pdu.AssocGroupID)
	// 16 头 + (2+2+4) + (2 + 13 sec_addr + 1 对齐) + 4 + 2*24 = 92
	if len(ack) != 92 {
		t.Fatalf("bind_ack 长度 = %d, want 92", len(ack))
	}
	if got := le.Uint16(ack[8:10]); int(got) != len(ack) {
		t.Errorf("frag_length = %d, 实际 %d", got, len(ack))
	}
	// sec_addr 的 p_len 必须把结尾 NUL 算进去。
	if got := le.Uint16(ack[24:26]); got != 13 {
		t.Errorf("sec_addr p_len = %d, want 13", got)
	}
	if ack[26+12] != 0 {
		t.Error("sec_addr 必须以 NUL 结尾")
	}

	back, err := ParsePDU(ack)
	if err != nil {
		t.Fatalf("回读 bind_ack: %v", err)
	}
	if len(back.Results) != 2 {
		t.Fatalf("回读 results = %d", len(back.Results))
	}
	if back.SecAddr != `\PIPE\srvsvc` {
		t.Errorf("SecAddr = %q", back.SecAddr)
	}
}

func TestParsePDUTooShort(t *testing.T) {
	if _, err := ParsePDU([]byte{1, 2, 3}); err == nil {
		t.Error("短输入应当报错")
	}
}

// TestParseAlterContextBody：alter_context 的 body 与 bind 同形。
// 之前只解析公共头，ContextElems 为空，调用方误判为 malformed bind 回 bind_nak。
func TestParseAlterContextBody(t *testing.T) {
	b := append([]byte(nil), smbclientBind...)
	b[2] = PTYPEAlterContext
	pdu, err := ParsePDU(b)
	if err != nil {
		t.Fatalf("ParsePDU: %v", err)
	}
	if pdu.PType != PTYPEAlterContext {
		t.Errorf("PType = %d, want 14", pdu.PType)
	}
	if len(pdu.ContextElems) != 2 {
		t.Fatalf("ContextElems = %d, want 2（body 必须按 bind 解析）", len(pdu.ContextElems))
	}
}

func TestMarshalAlterContextRespType(t *testing.T) {
	xfer := TransferSyntax{UUID: NDR32TransferSyntax, Version: NDR32TransferVersion}
	out := MarshalAlterContextResp(0x2a, "", []Result{{Result: ResultAcceptance, Syntax: xfer}}, 4280, 0x1234)
	if out[2] != PTYPEAlterContextResp {
		t.Fatalf("PTYPE = %d, want 15 (alter_context_resp)", out[2])
	}
	pdu, err := ParsePDU(out)
	if err != nil {
		t.Fatalf("ParsePDU: %v", err)
	}
	if pdu.PType != PTYPEAlterContextResp || pdu.CallID != 0x2a || len(pdu.Results) != 1 {
		t.Errorf("应答解析错误: %+v", pdu)
	}
}

// TestParsePDUHonoursDrep：公共头三个字段按 packed_drep 端序读，不再硬编码小端。
func TestParsePDUHonoursDrep(t *testing.T) {
	b := []byte{
		5, 0, PTYPERequest, 0x03,
		0x00, 0, 0, 0, // packed_drep 高半字节 0 → 大端
		0, 28, // frag_length = 28（大端）
		0, 0, // auth_length
		0, 0, 0, 0x42, // call_id = 0x42（大端）
		0, 0, 0, 8, // alloc_hint
		0, 5, // context_id
		0, 15, // opnum
		1, 2, 3, 4, // stub
	}
	pdu, err := ParsePDU(b)
	if err != nil {
		t.Fatalf("ParsePDU: %v", err)
	}
	if pdu.FragLength != 28 || pdu.CallID != 0x42 {
		t.Errorf("FragLength=%d CallID=%#x, want 28/0x42", pdu.FragLength, pdu.CallID)
	}
	if pdu.ContextID != 5 || pdu.Opnum != 15 {
		t.Errorf("ContextID=%d Opnum=%d, want 5/15", pdu.ContextID, pdu.Opnum)
	}
	if string(pdu.Stub) != string([]byte{1, 2, 3, 4}) {
		t.Errorf("Stub = %v", pdu.Stub)
	}
}

// TestResponseFragmentsRespectMaxFrag：大 stub 必须切成多片，PFC 标志、call_id、
// context_id、alloc_hint 都正确，拼回的 stub 与原始一致。
func TestResponseFragmentsRespectMaxFrag(t *testing.T) {
	stub := make([]byte, 9000)
	for i := range stub {
		stub[i] = byte(i)
	}
	frags := MarshalResponseFragments(0x42, 5, 4280, stub)
	if len(frags) < 2 {
		t.Fatalf("9000 字节 stub 只产生 %d 片，应至少 2 片", len(frags))
	}
	var joined []byte
	for i, f := range frags {
		if len(f) > 4280 {
			t.Errorf("片 %d 长度 %d 超出 maxFrag 4280", i, len(f))
		}
		pdu, err := ParsePDU(f)
		if err != nil {
			t.Fatalf("片 %d ParsePDU: %v", i, err)
		}
		if pdu.PType != PTYPEResponse || pdu.CallID != 0x42 || pdu.ContextID != 5 {
			t.Errorf("片 %d 头部错误: %+v", i, pdu.Header)
		}
		wantFirst := i == 0
		wantLast := i == len(frags)-1
		if (pdu.PFCFlags&PFCFirstFrag != 0) != wantFirst ||
			(pdu.PFCFlags&PFCLastFrag != 0) != wantLast {
			t.Errorf("片 %d PFCFlags=%#x, want first=%v last=%v", i, pdu.PFCFlags, wantFirst, wantLast)
		}
		joined = append(joined, pdu.Stub...)
	}
	if len(joined) != len(stub) {
		t.Fatalf("重组 stub 长度 = %d, want %d", len(joined), len(stub))
	}
	for i := range stub {
		if joined[i] != stub[i] {
			t.Fatalf("重组 stub 第 %d 字节不符", i)
		}
	}
}

func TestResponseFragmentsTinyMaxFragFallback(t *testing.T) {
	frags := MarshalResponseFragments(1, 0, 16, make([]byte, 100))
	if len(frags) != 1 {
		t.Fatalf("tiny maxFrag 应回落到单片段，得到 %d 片", len(frags))
	}
}

// TestParseBindAuthVerifier：尾部 sec_trailer + token 必须被解析出来，
// 而不是被当成普通 body 字节。
func TestParseBindAuthVerifier(t *testing.T) {
	b := append([]byte(nil), smbclientBind...)
	// 追加 8 字节 sec_trailer + 4 字节 token，并修正 auth_length / frag_length。
	b = append(b, 0x0a, 0x02, 0x00, 0x00, 0x01, 0x00, 0x00, 0x00) // NTLMSSP, level=2, ctx=1
	b = append(b, 0xde, 0xad, 0xbe, 0xef)
	le.PutUint16(b[10:12], 4)
	le.PutUint16(b[8:10], uint16(len(b)))
	pdu, err := ParsePDU(b)
	if err != nil {
		t.Fatalf("ParsePDU: %v", err)
	}
	if pdu.Auth == nil {
		t.Fatal("Auth 未解析")
	}
	if pdu.Auth.Trailer.AuthType != 0x0a || pdu.Auth.Trailer.AuthLevel != 2 ||
		pdu.Auth.Trailer.AuthContextID != 1 {
		t.Errorf("Trailer = %+v", pdu.Auth.Trailer)
	}
	if len(pdu.Auth.Value) != 4 || le.Uint32(pdu.Auth.Value) != 0xefbeadde {
		t.Errorf("Value = %x", pdu.Auth.Value)
	}
}

func TestRejectInvalidDrep(t *testing.T) {
	b := append([]byte(nil), smbclientBind...)
	b[4] = 0x20
	if _, err := ParsePDU(b); err == nil {
		t.Error("非法 packed_drep 应报错")
	}
}
