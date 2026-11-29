package wsd

import (
	"net"
	"testing"
)

func TestFilterXAddrsIPs(t *testing.T) {
	in := []net.IP{
		net.ParseIP("192.168.3.108"),
		net.ParseIP("fe80::ec31:34ff:fe14:d597"), // 链路本地：必须丢
		net.ParseIP("127.0.0.1"),                  // 回环：必须丢
		net.ParseIP("0.0.0.0"),                    // 未指定：必须丢
		net.ParseIP("2001:db8::1"),                // 全局 IPv6：保留
		nil,
	}
	got := filterXAddrsIPs(in)
	if len(got) != 2 {
		t.Fatalf("过滤后 = %v，期望 2 个地址", got)
	}
	if got[0].String() != "192.168.3.108" || got[1].String() != "2001:db8::1" {
		t.Errorf("过滤后 = %v，期望 [192.168.3.108 2001:db8::1]", got)
	}
}

func TestFilterXAddrsIPsAllLinkLocal(t *testing.T) {
	got := filterXAddrsIPs([]net.IP{net.ParseIP("fe80::1")})
	if len(got) != 0 {
		t.Errorf("只有链路本地地址时应返回空，实际 %v", got)
	}
}
