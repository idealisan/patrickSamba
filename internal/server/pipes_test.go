package server

import (
	"encoding/binary"
	"testing"

	"github.com/idealisan/patrickSamba/internal/dcerpc"
	"github.com/idealisan/patrickSamba/internal/dcerpc/srvsvc"
)

type testShareLister struct{ shares []dcerpc.ShareEntry }

func (l testShareLister) Shares() []dcerpc.ShareEntry { return l.shares }

// TestPipeAdapterDoesNotDropTail：adapter 必须把完整响应交回 SMB 层。
// 旧实现 io.ReadAll 后只返回 out[:maxOut]，超出部分永久丢失。
func TestPipeAdapterDoesNotDropTail(t *testing.T) {
	shares := make([]dcerpc.ShareEntry, 40)
	for i := range shares {
		shares[i] = dcerpc.ShareEntry{
			Name:   "share-with-a-long-name-" + string(rune('A'+i%26)),
			Type:   0,
			Remark: "a remark long enough to make the response sizeable",
		}
	}
	handler := srvsvc.NewHandler(testShareLister{shares: shares})

	uuid, err := dcerpc.ParseUUID("4b324fc8-1670-01d3-1278-5a47bf6ee188")
	if err != nil {
		t.Fatal(err)
	}
	bind := dcerpc.MarshalBind(1, 4280, []dcerpc.ContextElem{{
		ContextID:          0,
		AbstractSyntaxUUID: uuid,
		AbstractSyntaxVer:  3,
		TransferSyntaxes: []dcerpc.TransferSyntax{{
			UUID: dcerpc.NDR32TransferSyntax, Version: dcerpc.NDR32TransferVersion,
		}},
	}})

	dp, err := dcerpc.OpenPipe("srvsvc", handler)
	if err != nil {
		t.Fatal(err)
	}
	a := &pipeAdapter{p: dp}
	if _, err := a.Transact(bind, 16); err != nil {
		t.Fatalf("bind: %v", err)
	}

	// 造一个真实的 NetShareEnum(level=1) request。
	e := dcerpc.NewNdrEnc(binary.LittleEndian)
	e.Ptr(func() { e.WString("") }) // ServerName
	e.U32(1)                        // Level
	e.U32(1)                        // union switch
	e.Ptr(func() { e.U32(0); e.Ptr(nil) })
	e.U32(0xFFFFFFFF)          // PreferedMaximumLength
	e.Ptr(func() { e.U32(0) }) // ResumeHandle
	req := dcerpc.MarshalRequest(2, 0, 15, e.Bytes())

	// maxOut=16 时旧实现只回 16 字节，完整响应有数百字节。
	got, err := a.Transact(req, 16)
	if err != nil {
		t.Fatalf("Transact: %v", err)
	}
	if len(got) <= 16 {
		t.Fatalf("响应仅 %d 字节：尾部被丢弃（旧实现会等于 maxOut=16）", len(got))
	}
	pdu, err := dcerpc.ParsePDU(got)
	if err != nil {
		t.Fatalf("交回的字节不是完整 PDU: %v", err)
	}
	if pdu.PType != dcerpc.PTYPEResponse {
		t.Fatalf("PType = %d, want response", pdu.PType)
	}
}
