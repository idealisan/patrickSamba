package command

import (
	"bytes"
	"encoding/binary"
	"testing"
)

// scriptedPipe 是 command.Pipe 的最小假实现：输入非空时依次交回预设响应。
type scriptedPipe struct {
	replies [][]byte
	calls   int
}

func (p *scriptedPipe) Transact(in []byte, maxOut int) ([]byte, error) {
	p.calls++
	if len(in) > 0 && len(p.replies) > 0 {
		r := p.replies[0]
		p.replies = p.replies[1:]
		return r, nil
	}
	return nil, nil
}

func (p *scriptedPipe) Close() error { return nil }

// fakePDU 造一个只填了公共头的 DCERPC PDU，frag_length = total。
func fakePDU(total int, callID uint32) []byte {
	b := make([]byte, total)
	b[4] = 0x10 // packed_drep：小端（否则 dcerpcMessageLen 会按大端读 frag_length）
	binary.LittleEndian.PutUint16(b[8:10], uint16(total))
	binary.LittleEndian.PutUint32(b[12:16], callID)
	return b
}

func newPipeOpen(replies ...[]byte) (*Open, *scriptedPipe) {
	p := &scriptedPipe{replies: replies}
	return &Open{Pipe: p}, p
}

// TestPipeReadReturnsOneMessage：一次 READ 至多吐一条 DCERPC PDU，
// 不能把两条 PDU 拼在一起返回（客户端按 frag_length 解析会失败）。
func TestPipeReadReturnsOneMessage(t *testing.T) {
	first := fakePDU(40, 1)
	second := fakePDU(30, 2)
	o, _ := newPipeOpen(append(append([]byte{}, first...), second...))
	if err := o.PipeTransact([]byte{1}, 4096); err != nil {
		t.Fatal(err)
	}
	got := o.PipeRead(4096)
	if len(got) != len(first) || !bytes.Equal(got, first) {
		t.Fatalf("第一次 READ 长度=%d，want %d（只含一条 PDU）", len(got), len(first))
	}
	got2 := o.PipeRead(4096)
	if len(got2) != len(second) || binary.LittleEndian.Uint32(got2[12:16]) != 2 {
		t.Fatalf("第二次 READ = %d 字节 call_id=%d，want 30/2", len(got2),
			binary.LittleEndian.Uint32(got2[12:16]))
	}
	if o.PipeRead(4096) != nil {
		t.Error("读完还应返回 nil")
	}
}

// TestPipeReadSplitsSinglePDU：客户端缓冲小于整条 PDU 时按字节切，
// 中途不能把 PDU 中间当新头重新解析。
func TestPipeReadSplitsSinglePDU(t *testing.T) {
	pdu := fakePDU(100, 7)
	o, _ := newPipeOpen(pdu)
	if err := o.PipeTransact([]byte{1}, 4096); err != nil {
		t.Fatal(err)
	}
	var all []byte
	for _, want := range []int{30, 30, 30, 10} {
		got := o.PipeRead(30)
		if len(got) != want {
			t.Fatalf("分段长度=%d, want %d", len(got), want)
		}
		all = append(all, got...)
	}
	if !bytes.Equal(all, pdu) {
		t.Error("分段拼回不等于原 PDU")
	}
	if o.PipePending() != 0 {
		t.Errorf("PipePending=%d, want 0", o.PipePending())
	}
}

// TestPipeBusyTracksPending：pending 非空即 busy，读完才解除。
func TestPipeBusyTracksPending(t *testing.T) {
	o, _ := newPipeOpen(fakePDU(40, 1))
	if o.pipeBusy() {
		t.Fatal("初始不应 busy")
	}
	if err := o.PipeTransact([]byte{1}, 4096); err != nil {
		t.Fatal(err)
	}
	if !o.pipeBusy() {
		t.Fatal("有 pending 时应急 busy")
	}
	o.PipeRead(4096)
	if o.pipeBusy() {
		t.Fatal("读完应解除 busy")
	}
}

// TestPipeReadBigEndianFragLength：消息边界按 packed_drep 端序解析。
func TestPipeReadBigEndianFragLength(t *testing.T) {
	b := fakePDU(48, 1)
	b[4] = 0x00 // 大端（覆盖 fakePDU 的小端 drep）
	binary.BigEndian.PutUint16(b[8:10], 48)
	o, _ := newPipeOpen(b)
	if err := o.PipeTransact([]byte{1}, 4096); err != nil {
		t.Fatal(err)
	}
	if got := o.PipeRead(4096); len(got) != 48 {
		t.Fatalf("大端 frag_length 解析错误: READ 长度=%d, want 48", len(got))
	}
}
