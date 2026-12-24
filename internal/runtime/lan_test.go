package runtime

import "testing"

func TestExtractRouteProxyCIDRs(t *testing.T) {
	raw := []byte(`[
		{"ipv4":"10.126.126.1/24","hostname":"home","proxy_cidrs":"192.168.1.0/24, 192.168.2.0/24->10.200.2.0/24"},
		{"ipv4":"10.126.126.2/24","hostname":"vps","proxy_cidrs":""}
	]`)
	got := ExtractRouteProxyCIDRs(raw)
	if len(got) != 2 || got[0] != "10.200.2.0/24" || got[1] != "192.168.1.0/24" {
		t.Fatalf("unexpected extracted proxy CIDRs: %#v", got)
	}
}

func TestIsVirtualInterface(t *testing.T) {
	if !isVirtualInterface("docker0") || !isVirtualInterface("tun0") || !isVirtualInterface("veth1234") || !isVirtualInterface("br-abc") {
		t.Fatal("expected virtual interfaces to be ignored")
	}
	if isVirtualInterface("enp5s0") || isVirtualInterface("eth0") || isVirtualInterface("wlan0") {
		t.Fatal("expected physical interfaces to be kept")
	}
}
