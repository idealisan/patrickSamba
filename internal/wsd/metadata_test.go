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
		`<wsd:Types>pub:Computer</wsd:Types>`,
	} {
		if !strings.Contains(s, want) {
			t.Errorf("元数据缺少 %q\n%s", want, s)
		}
	}
}
