package app

import (
	"testing"

	"github.com/yellowdking/easytier-hub/internal/config"
)

func TestBuildServerAndClientFromJoinToken(t *testing.T) {
	a := New(t.TempDir(), t.TempDir())

	srvCfg, srvMeta, err := a.BuildServerConfig(ServerInput{
		InstanceName: "srv",
		NetworkName:  "private-mesh",
		Protection:   config.ProtectionPrivate,
		ListenPort:   11010,
		PublicAddr:   "203.0.113.10",
		IPMode:       IPModeDHCP,
	})
	if err != nil {
		t.Fatalf("build server config: %v", err)
	}
	if len(srvCfg.NetworkIdentity.NetworkSecret) < 16 {
		t.Fatalf("expected auto-generated strong secret, got len=%d", len(srvCfg.NetworkIdentity.NetworkSecret))
	}
	if srvCfg.Flags.PrivateMode == nil || !*srvCfg.Flags.PrivateMode {
		t.Fatal("expected private_mode=true")
	}
	if srvCfg.Flags.RelayNetworkWhitelist == nil || *srvCfg.Flags.RelayNetworkWhitelist != "" {
		t.Fatal("expected empty relay_network_whitelist")
	}

	tok, err := BuildJoinToken(&config.InstanceRecord{Config: srvCfg, Meta: srvMeta})
	if err != nil {
		t.Fatalf("build join token: %v", err)
	}

	cliCfg, cliMeta, err := a.BuildClientConfig(ClientInput{
		InstanceName: "cli",
		Token:        tok,
		IPMode:       IPModeDHCP,
	})
	if err != nil {
		t.Fatalf("build client config from token: %v", err)
	}
	if cliMeta.Role != config.RoleClient {
		t.Fatalf("expected client role, got %s", cliMeta.Role)
	}
	if cliCfg.NetworkIdentity.NetworkName != "private-mesh" {
		t.Fatalf("unexpected network name: %s", cliCfg.NetworkIdentity.NetworkName)
	}
	if cliCfg.NetworkIdentity.NetworkSecret != srvCfg.NetworkIdentity.NetworkSecret {
		t.Fatal("client secret mismatch")
	}
	if len(cliCfg.Peers) != 2 || cliCfg.Peers[0].URI != "tcp://203.0.113.10:11010" {
		t.Fatalf("unexpected client peers: %+v", cliCfg.Peers)
	}
}
