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
		DHCP:         BoolPtr(true),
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

	// Wildcard must be rejected
	cfg, meta := base()
	cfg.Flags.RelayNetworkWhitelist = StrPtr("*")
	if err := ValidateInstance(cfg, meta); err == nil {
		t.Fatal("expected wildcard whitelist to be rejected")
	}

	// Non-private with empty whitelist must be rejected
	cfg, meta = base()
	cfg.Flags.RelayNetworkWhitelist = StrPtr("")
	if err := ValidateInstance(cfg, meta); err == nil {
		t.Fatal("expected empty whitelist when private_mode=false to be rejected")
	}

	// Exposed RPC portal must be rejected
	cfg, meta = base()
	meta.RPCPortal = "0.0.0.0:15888"
	if err := ValidateInstance(cfg, meta); err == nil {
		t.Fatal("expected public rpc_portal to be rejected")
	}

	// Short server secret must be rejected
	cfg, meta = base()
	cfg.NetworkIdentity.NetworkSecret = "1234"
	if err := ValidateInstance(cfg, meta); err == nil {
		t.Fatal("expected short server secret to be rejected")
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

func TestStoreSaveLoadAndRollback(t *testing.T) {
	dir := t.TempDir()
	store := NewStore(dir)

	cfg := &EasyTierConfig{
		InstanceName: "alpha",
		Hostname:     "node-a",
		DHCP:         BoolPtr(true),
		Listeners:    BuildServerListeners(11010),
		NetworkIdentity: NetworkIdentity{
			NetworkName:   "net-alpha",
			NetworkSecret: "secret-alpha-1234",
		},
		Flags: FlagsConfig{
			PrivateMode:           BoolPtr(true),
			RelayNetworkWhitelist: StrPtr(""),
		},
	}
	meta := &InstanceMeta{
		Name:       "alpha",
		Role:       RoleServer,
		Protection: ProtectionPrivate,
		PublicAddr: "1.2.3.4",
		ListenPort: 11010,
	}

	if err := store.Save(cfg, meta); err != nil {
		t.Fatalf("save failed: %v", err)
	}
	loaded, err := store.Load("alpha")
	if err != nil {
		t.Fatalf("load failed: %v", err)
	}
	if loaded.Meta.RPCPortal != "127.0.0.1:15888" {
		t.Fatalf("expected auto RPC port 15888, got %s", loaded.Meta.RPCPortal)
	}

	snap := store.Snapshot("alpha")
	cfg.NetworkIdentity.NetworkName = "net-beta"
	if err := store.Save(cfg, meta); err != nil {
		t.Fatalf("second save failed: %v", err)
	}
	if err := store.Restore("alpha", snap); err != nil {
		t.Fatalf("restore failed: %v", err)
	}
	restored, err := store.Load("alpha")
	if err != nil {
		t.Fatalf("reload failed: %v", err)
	}
	if restored.Config.NetworkIdentity.NetworkName != "net-alpha" {
		t.Fatalf("expected restored network net-alpha, got %s", restored.Config.NetworkIdentity.NetworkName)
	}

	// Verify env file content
	envData, err := os.ReadFile(store.EnvPath("alpha"))
	if err != nil || !strings.Contains(string(envData), "ET_RPC_PORTAL=127.0.0.1:15888") {
		t.Fatalf("unexpected env file: %q, err=%v", string(envData), err)
	}
}
