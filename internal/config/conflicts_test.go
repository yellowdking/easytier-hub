package config

import (
	"strings"
	"testing"
)

func TestAllocateServerDHCPSubnetAndPort(t *testing.T) {
	store := NewStore(t.TempDir())

	// First server gets default DHCP ("" -> dhcp = true) and default port 11010
	if sub := store.AllocateServerDHCPSubnet("s1"); sub != "" {
		t.Fatalf("expected empty default subnet for first server, got %q", sub)
	}
	if port := store.AllocateServerListenPort("s1"); port != DefaultListenPort {
		t.Fatalf("expected default port %d, got %d", DefaultListenPort, port)
	}

	s1Cfg := &EasyTierConfig{
		InstanceName: "s1",
		DHCP:         true,
		Listeners:    BuildServerListeners(11010),
		NetworkIdentity: NetworkIdentity{
			NetworkName:   "net1",
			NetworkSecret: "secret-one-1234",
		},
		Flags: FlagsConfig{
			PrivateMode:           BoolPtr(true),
			RelayNetworkWhitelist: StrPtr(""),
		},
	}
	s1Meta := &InstanceMeta{Name: "s1", Role: RoleServer, Protection: ProtectionPrivate, ListenPort: 11010}
	if err := store.Save(s1Cfg, s1Meta); err != nil {
		t.Fatalf("save s1: %v", err)
	}

	// Second server must get 10.126.127.0/24 and port 11011
	if sub := store.AllocateServerDHCPSubnet("s2"); sub != "10.126.127.0/24" {
		t.Fatalf("expected 10.126.127.0/24 for second server, got %q", sub)
	}
	if port := store.AllocateServerListenPort("s2"); port != 11011 {
		t.Fatalf("expected port 11011 for second server, got %d", port)
	}

	// Updating s1 itself must still see default subnet as available
	if sub := store.AllocateServerDHCPSubnet("s1"); sub != "" {
		t.Fatalf("expected empty default subnet when editing s1 itself, got %q", sub)
	}
}

func TestCheckHostConflictsRejectsSubnetAndPortOverlap(t *testing.T) {
	store := NewStore(t.TempDir())
	wgKey, _ := GenerateWireGuardPrivateKey()

	s1Cfg := &EasyTierConfig{
		InstanceName: "s1",
		DHCP:         true,
		Listeners:    BuildServerListeners(11010),
		Socks5Proxy:  "socks5://127.0.0.1:1080",
		VpnPortalConfig: &VpnPortalConfig{
			Enabled:             BoolPtr(true),
			WireguardListen:     "0.0.0.0:51820",
			WireguardPrivateKey: wgKey,
		},
		NetworkIdentity: NetworkIdentity{
			NetworkName:   "net1",
			NetworkSecret: "secret-one-1234",
		},
		Flags: FlagsConfig{
			PrivateMode:           BoolPtr(true),
			RelayNetworkWhitelist: StrPtr(""),
		},
	}
	if err := store.Save(s1Cfg, &InstanceMeta{Name: "s1", Role: RoleServer, Protection: ProtectionPrivate, ListenPort: 11010}); err != nil {
		t.Fatalf("save s1: %v", err)
	}

	// 1. Overlapping default DHCP subnet on a second server must be rejected
	s2SameSub := &EasyTierConfig{
		InstanceName: "s2",
		DHCP:         true,
		Listeners:    BuildServerListeners(11020),
		NetworkIdentity: NetworkIdentity{
			NetworkName:   "net2",
			NetworkSecret: "secret-two-1234",
		},
		Flags: FlagsConfig{
			PrivateMode:           BoolPtr(true),
			RelayNetworkWhitelist: StrPtr(""),
		},
	}
	if err := store.Save(s2SameSub, &InstanceMeta{Name: "s2", Role: RoleServer, Protection: ProtectionPrivate, ListenPort: 11020}); err == nil || !strings.Contains(err.Error(), "虚拟网段") {
		t.Fatalf("expected subnet conflict error, got: %v", err)
	}

	// 2. Duplicate listen port must be rejected even with distinct subnet
	s2SamePort := &EasyTierConfig{
		InstanceName: "s2",
		DHCP:         "10.126.127.0/24",
		Listeners:    BuildServerListeners(11010),
		NetworkIdentity: NetworkIdentity{
			NetworkName:   "net2",
			NetworkSecret: "secret-two-1234",
		},
		Flags: FlagsConfig{
			PrivateMode:           BoolPtr(true),
			RelayNetworkWhitelist: StrPtr(""),
		},
	}
	if err := store.Save(s2SamePort, &InstanceMeta{Name: "s2", Role: RoleServer, Protection: ProtectionPrivate, ListenPort: 11010}); err == nil || !strings.Contains(err.Error(), "监听地址") {
		t.Fatalf("expected listen port conflict error, got: %v", err)
	}

	// 3. Duplicate WireGuard port must be rejected
	s2SameWG := &EasyTierConfig{
		InstanceName: "s2",
		DHCP:         "10.126.127.0/24",
		Listeners:    BuildServerListeners(11020),
		VpnPortalConfig: &VpnPortalConfig{
			Enabled:             BoolPtr(true),
			WireguardListen:     "0.0.0.0:51820",
			WireguardPrivateKey: wgKey,
		},
		NetworkIdentity: NetworkIdentity{
			NetworkName:   "net2",
			NetworkSecret: "secret-two-1234",
		},
		Flags: FlagsConfig{
			PrivateMode:           BoolPtr(true),
			RelayNetworkWhitelist: StrPtr(""),
		},
	}
	if err := store.Save(s2SameWG, &InstanceMeta{Name: "s2", Role: RoleServer, Protection: ProtectionPrivate, ListenPort: 11020}); err == nil || !strings.Contains(err.Error(), "WireGuard") {
		t.Fatalf("expected WireGuard port conflict error, got: %v", err)
	}

	// 4. Cross-protocol conflict: s2's WireGuard UDP port colliding with s1's main UDP listener (11010)
	s2WGHitsListener := &EasyTierConfig{
		InstanceName: "s2",
		DHCP:         "10.126.127.0/24",
		Listeners:    BuildServerListeners(11020),
		VpnPortalConfig: &VpnPortalConfig{
			Enabled:             BoolPtr(true),
			WireguardListen:     "0.0.0.0:11010",
			WireguardPrivateKey: wgKey,
		},
		NetworkIdentity: NetworkIdentity{
			NetworkName:   "net2",
			NetworkSecret: "secret-two-1234",
		},
		Flags: FlagsConfig{
			PrivateMode:           BoolPtr(true),
			RelayNetworkWhitelist: StrPtr(""),
		},
	}
	if err := store.Save(s2WGHitsListener, &InstanceMeta{Name: "s2", Role: RoleServer, Protection: ProtectionPrivate, ListenPort: 11020}); err == nil || !strings.Contains(err.Error(), "UDP/11010") {
		t.Fatalf("expected cross-instance WG vs UDP listener conflict, got: %v", err)
	}

	// 5. Self-instance conflict: s2's WireGuard UDP port colliding with its own main UDP listener (11020)
	s2SelfConflict := &EasyTierConfig{
		InstanceName: "s2",
		DHCP:         "10.126.127.0/24",
		Listeners:    BuildServerListeners(11020),
		VpnPortalConfig: &VpnPortalConfig{
			Enabled:             BoolPtr(true),
			WireguardListen:     "0.0.0.0:11020",
			WireguardPrivateKey: wgKey,
		},
		NetworkIdentity: NetworkIdentity{
			NetworkName:   "net2",
			NetworkSecret: "secret-two-1234",
		},
		Flags: FlagsConfig{
			PrivateMode:           BoolPtr(true),
			RelayNetworkWhitelist: StrPtr(""),
		},
	}
	if err := store.Save(s2SelfConflict, &InstanceMeta{Name: "s2", Role: RoleServer, Protection: ProtectionPrivate, ListenPort: 11020}); err == nil || !strings.Contains(err.Error(), "同一实例内端口冲突") {
		t.Fatalf("expected self-instance port conflict, got: %v", err)
	}

	// 6. AllocateWireGuardPort skips s1's 51820 and suggests 51821
	if wgPort := store.AllocateWireGuardPort("s2"); wgPort != 51821 {
		t.Fatalf("expected allocated WG port 51821, got %d", wgPort)
	}

	// 7. Distinct subnet + distinct port succeeds!
	s2Clean := &EasyTierConfig{
		InstanceName: "s2",
		DHCP:         "10.126.127.0/24",
		Listeners:    BuildServerListeners(11020),
		NetworkIdentity: NetworkIdentity{
			NetworkName:   "net2",
			NetworkSecret: "secret-two-1234",
		},
		Flags: FlagsConfig{
			PrivateMode:           BoolPtr(true),
			RelayNetworkWhitelist: StrPtr(""),
		},
	}
	if err := store.Save(s2Clean, &InstanceMeta{Name: "s2", Role: RoleServer, Protection: ProtectionPrivate, ListenPort: 11020}); err != nil {
		t.Fatalf("expected clean second server to save, got: %v", err)
	}
}
