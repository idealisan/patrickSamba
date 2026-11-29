package wsd

import (
	"strings"
	"testing"
)

func TestGetResponseDeclaresWorkgroupComputer(t *testing.T) {
	m := &metadataServer{dev: deviceInfo{
		UUID:         "11111111-2222-3333-4444-555555555555",
		FriendlyName: "PATRICK-SAMBA",
		ComputerName: "PATRICK-SAMBA",
		Workgroup:    "WORKGROUP",
	}}
	got, err := m.buildGetResponse("urn:uuid:req")
	if err != nil {
		t.Fatal(err)
	}
	s := string(got)
	for _, want := range []string{
		`<wsx:Metadata>`, `xmlns:wsx="` + nsWSX + `"`,
		`xmlns:pub="` + nsPub + `"`,
		`<pub:Computer>PATRICK-SAMBA/Workgroup:WORKGROUP</pub:Computer>`,
		`<pnpx:DeviceCategory>Computers</pnpx:DeviceCategory>`,
		// Windows 按 devprof 命名空间定位 Relationship→Host→pub:Computer；
		// 用 wsd:（discovery）前缀时 Windows 识别不到主机，设备不进网络列表。
		`<wsdp:Relationship Type="` + nsDevProf + `/host">`,
		`<wsdp:Host>`,
		`<wsdp:Types>pub:Computer</wsdp:Types>`,
		`<wsdp:ServiceId>urn:uuid:11111111-2222-3333-4444-555555555555</wsdp:ServiceId>`,
		`</wsdp:Host></wsdp:Relationship>`,
	} {
		if !strings.Contains(s, want) {
			t.Errorf("元数据缺少 %q\n%s", want, s)
		}
	}
}
