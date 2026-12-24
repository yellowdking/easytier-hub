package config

import (
	"os"
	"strings"
	"testing"

	"github.com/pelletier/go-toml/v2"
)

func TestServerPrivateModeTOMLContainsExplicitWhitelist(t *testing.T) {
	cfg := &EasyTierConfig{
		InstanceName: "default",
		Hostname:     "srv-1",
		DHCP:         true,
		Listeners:    BuildServerListeners(11010),
		NetworkIdentity: NetworkIdentity{
			NetworkName:   "prod-net",
			NetworkSecret: "super-secret-key-1234",
		},
		Flags: FlagsConfig{
			PrivateMode:           BoolPtr(true),
			RelayNetworkWhitelist: StrPtr(""),
			RelayAllPeerRPC:       BoolPtr(false),
			EnableEncryption:      BoolPtr(true),
		},
	}
	meta := &InstanceMeta{
		Name:       "default",
		Role:       RoleServer,
		Protection: ProtectionPrivate,
		ListenPort: 11010,
		RPCPortal:  "127.0.0.1:15888",
	}
	if err := ValidateInstance(cfg, meta); err != nil {
		t.Fatalf("expected valid server config, got: %v", err)
	}
	raw, err := toml.Marshal(cfg)
	if err != nil {
		t.Fatalf("marshal toml: %v", err)
	}
	text := string(raw)
	if !strings.Contains(text, "private_mode = true") {
		t.Fatalf("expected private_mode = true in TOML:\n%s", text)
	}
	if !strings.Contains(text, "relay_network_whitelist = ''") && !strings.Contains(text, `relay_network_whitelist = ""`) {
		t.Fatalf("expected explicit empty relay_network_whitelist in TOML:\n%s", text)
	}
}

func TestServerProtectionRejectsWildcardAndEmptySecret(t *testing.T) {
	base := func() (*EasyTierConfig, *InstanceMeta) {
		return &EasyTierConfig{
				InstanceName: "srv",
				Listeners:    BuildServerListeners(11010),
				NetworkIdentity: NetworkIdentity{
					NetworkName:   "net-a",
					NetworkSecret: "strong-secret-99",
				},
				Flags: FlagsConfig{
					PrivateMode:           BoolPtr(false),
					RelayNetworkWhitelist: StrPtr("net-a"),
				},
			}, &InstanceMeta{
				Name:       "srv",
				Role:       RoleServer,
				Protection: ProtectionWhitelist,
				RPCPortal:  "127.0.0.1:15888",
			}
	}

	cfg, meta := base()
	cfg.Flags.RelayNetworkWhitelist = StrPtr("*")
	if err := ValidateInstance(cfg, meta); err == nil {
		t.Fatal("expected wildcard whitelist to be rejected")
	}

	cfg, meta = base()
	cfg.Flags.RelayNetworkWhitelist = StrPtr("")
	if err := ValidateInstance(cfg, meta); err == nil {
		t.Fatal("expected empty whitelist when private_mode=false to be rejected")
	}

	cfg, meta = base()
	meta.RPCPortal = "0.0.0.0:15888"
	if err := ValidateInstance(cfg, meta); err == nil {
		t.Fatal("expected public rpc_portal to be rejected")
	}

	cfg, meta = base()
	cfg.NetworkIdentity.NetworkSecret = "1234"
	if err := ValidateInstance(cfg, meta); err == nil {
		t.Fatal("expected short server secret to be rejected")
	}
}

func TestExtensionsParsing(t *testing.T) {
	proxies, err := ParseProxyNetworks("192.168.1.0/24, 192.168.2.0/24->10.200.2.0/24")
	if err != nil {
		t.Fatalf("parse proxy networks: %v", err)
	}
	if len(proxies) != 2 || proxies[1].MappedCIDR != "10.200.2.0/24" {
		t.Fatalf("unexpected proxy networks: %+v", proxies)
	}
	if _, err := ParseProxyNetworks("192.168.1.0/24->10.200.0.0/16"); err == nil {
		t.Fatal("expected mismatched mask length error")
	}

	s5, err := NormalizeSocks5Proxy("1080")
	if err != nil || s5 != "socks5://127.0.0.1:1080" {
		t.Fatalf("unexpected socks5: %q, err=%v", s5, err)
	}

	pfs, err := ParsePortForwardList("tcp:0.0.0.0:8080->10.126.126.2:80, udp://127.0.0.1:5353/10.126.126.2:53")
	if err != nil || len(pfs) != 2 || pfs[0].Proto != "tcp" || pfs[1].Proto != "udp" {
		t.Fatalf("unexpected port forwards: %+v, err=%v", pfs, err)
	}

	wgKey, err := GenerateWireGuardPrivateKey()
	if err != nil {
		t.Fatalf("generate wg key: %v", err)
	}
	vp := &VpnPortalConfig{
		Enabled:             BoolPtr(true),
		WireguardListen:     "0.0.0.0:51820",
		WireguardPrivateKey: wgKey,
		Clients: []VpnPortalClientConfig{
			{Name: "phone", VirtualIP: "10.126.126.200/24"},
			{Name: "phone", VirtualIP: "10.126.126.201/24"},
		},
	}
	if err := ValidateVpnPortal(vp); err == nil {
		t.Fatal("expected duplicate wg client name to fail")
	}
}

func TestStorePreservesUnknownTOMLFields(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(dir)

	// Simulate an existing TOML with user-added custom sections/flags
	initial := `instance_name = "alpha"
hostname = "old-host"
dhcp = true
listeners = ["tcp://0.0.0.0:11010", "udp://0.0.0.0:11010"]
stun_servers = ["udp://stun.example.com:3478"]
socks5_proxy = "socks5://127.0.0.1:1080"

[network_identity]
network_name = "net-alpha"
network_secret = "secret-alpha-1234"

[flags]
private_mode = true
relay_network_whitelist = ""
socket_mark = 66

[acl]
enabled = true
`
	if err := os.WriteFile(store.TOMLPath("alpha"), []byte(initial), 0o600); err != nil {
		t.Fatalf("seed toml: %v", err)
	}

	rec, err := store.Load("alpha")
	if err != nil {
		t.Fatalf("load seeded toml: %v", err)
	}
	rec.Config.Hostname = "new-host"
	rec.Config.Socks5Proxy = "" // explicitly cleared managed field
	wgKey, err := GenerateWireGuardPrivateKey()
	if err != nil {
		t.Fatalf("generate wg key: %v", err)
	}
	rec.Config.VpnPortalConfig = &VpnPortalConfig{
		Enabled:             BoolPtr(true),
		WireguardListen:     "0.0.0.0:51820",
		WireguardPrivateKey: wgKey,
		Clients: []VpnPortalClientConfig{
			{Name: "phone", VirtualIP: "10.126.126.200/24"},
		},
	}
	rec.Meta.Role = RoleServer
	rec.Meta.Protection = ProtectionPrivate
	rec.Meta.RPCPortal = "127.0.0.1:15888"

	if err := store.Save(rec.Config, rec.Meta); err != nil {
		t.Fatalf("save updated config: %v", err)
	}

	outBytes, err := os.ReadFile(store.TOMLPath("alpha"))
	if err != nil {
		t.Fatalf("read saved toml: %v", err)
	}
	out := string(outBytes)
	if !strings.Contains(out, "stun.example.com:3478") {
		t.Fatalf("expected unknown stun_servers to be preserved:\n%s", out)
	}
	if !strings.Contains(out, "socket_mark = 66") {
		t.Fatalf("expected unknown flags.socket_mark to be preserved:\n%s", out)
	}
	if !strings.Contains(out, "[acl]") {
		t.Fatalf("expected unknown [acl] section to be preserved:\n%s", out)
	}
	if strings.Contains(out, "socks5_proxy") {
		t.Fatalf("expected cleared managed field socks5_proxy to be removed:\n%s", out)
	}
	if !strings.Contains(out, "wireguard_listen = '0.0.0.0:51820'") && !strings.Contains(out, `wireguard_listen = "0.0.0.0:51820"`) {
		t.Fatalf("expected vpn_portal_config to be written:\n%s", out)
	}
}

func TestNormalizePeerURIs(t *testing.T) {
	got, err := NormalizePeerURIs("1.2.3.4:11010")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 2 || got[0] != "tcp://1.2.3.4:11010" || got[1] != "udp://1.2.3.4:11010" {
		t.Fatalf("unexpected peers: %#v", got)
	}

	got, err = NormalizePeerURIs("tcp://example.com:11010, wg://1.2.3.4:11011")
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got) != 2 || got[0] != "tcp://example.com:11010" || got[1] != "wg://1.2.3.4:11011" {
		t.Fatalf("unexpected explicit peers: %#v", got)
	}

	if _, err := NormalizePeerURIs("http://1.2.3.4:11010"); err == nil {
		t.Fatal("expected unsupported scheme to fail")
	}
}
