package app

import (
	"errors"
	"testing"

	"github.com/yellowdking/easytier-hub/internal/config"
)

type fakeRunner struct {
	failRestart bool
	restarted   int
	active      map[string]bool
}

func (f *fakeRunner) BackendName() string               { return "fake" }
func (f *fakeRunner) EnsureReady() error                { return nil }
func (f *fakeRunner) Start(string) error                { return nil }
func (f *fakeRunner) Stop(string) error                 { return nil }
func (f *fakeRunner) DisableAndStop(string) error       { return nil }
func (f *fakeRunner) Logs(string, int) (string, error)  { return "", nil }
func (f *fakeRunner) CleanupUnit() error                { return nil }
func (f *fakeRunner) State(name string) string {
	if f.active[name] {
		return "active"
	}
	return "inactive"
}
func (f *fakeRunner) IsActive(name string) bool { return f.active[name] }
func (f *fakeRunner) Restart(string) error {
	f.restarted++
	return nil
}
func (f *fakeRunner) EnableAndRestart(name string) error {
	if f.failRestart {
		return errors.New("simulated startup failure")
	}
	if f.active == nil {
		f.active = make(map[string]bool)
	}
	f.active[name] = true
	return nil
}

func TestBuildServerAndClientFromJoinToken(t *testing.T) {
	a := New(t.TempDir(), t.TempDir())

	srvCfg, srvMeta, err := a.BuildServerConfig(ServerInput{
		InstanceName:  "srv",
		NetworkName:   "private-mesh",
		Protection:    config.ProtectionPrivate,
		ListenPort:    11010,
		PublicAddr:    "203.0.113.10",
		IPMode:        IPModeDHCP,
		WireGuardPort: 51820,
		Socks5Proxy:   "1080",
		PortForwards:  "tcp:0.0.0.0:8080->10.126.126.2:80",
	})
	if err != nil {
		t.Fatalf("build server config: %v", err)
	}
	if len(srvCfg.NetworkIdentity.NetworkSecret) < 16 {
		t.Fatalf("expected auto-generated strong secret, got len=%d", len(srvCfg.NetworkIdentity.NetworkSecret))
	}
	if srvCfg.VpnPortalConfig == nil || srvCfg.VpnPortalConfig.WireguardListen != "0.0.0.0:51820" {
		t.Fatalf("expected wireguard portal on 51820, got %+v", srvCfg.VpnPortalConfig)
	}
	if srvCfg.Socks5Proxy != "socks5://127.0.0.1:1080" {
		t.Fatalf("unexpected socks5: %s", srvCfg.Socks5Proxy)
	}
	if len(srvCfg.PortForwards) != 1 {
		t.Fatalf("expected 1 port forward, got %+v", srvCfg.PortForwards)
	}

	tok, err := BuildJoinToken(&config.InstanceRecord{Config: srvCfg, Meta: srvMeta})
	if err != nil {
		t.Fatalf("build join token: %v", err)
	}

	cliCfg, cliMeta, err := a.BuildClientConfig(ClientInput{
		Token:  tok,
		IPMode: IPModeDHCP,
	})
	if err != nil {
		t.Fatalf("build client config from token: %v", err)
	}
	if cliMeta.Role != config.RoleClient {
		t.Fatalf("expected client role, got %s", cliMeta.Role)
	}
	if cliMeta.Name != "srv" || cliCfg.InstanceName != "srv" {
		t.Fatalf("expected client to inherit instance name 'srv' from token, got meta=%q cfg=%q", cliMeta.Name, cliCfg.InstanceName)
	}
	if cliCfg.NetworkIdentity.NetworkName != "private-mesh" {
		t.Fatalf("unexpected network name: %s", cliCfg.NetworkIdentity.NetworkName)
	}
	if cliCfg.NetworkIdentity.NetworkSecret != srvCfg.NetworkIdentity.NetworkSecret {
		t.Fatal("client secret mismatch")
	}
}

func TestSaveAndRestartRollsBackOnFailure(t *testing.T) {
	store := config.NewStore(t.TempDir())
	fr := &fakeRunner{active: map[string]bool{}}
	a := NewWithRunner(store, fr, t.TempDir())

	cfg1, meta1, err := a.BuildServerConfig(ServerInput{
		InstanceName:  "srv",
		NetworkName:   "net-v1",
		NetworkSecret: "secret-v1-123456",
		ListenPort:    11010,
	})
	if err != nil {
		t.Fatalf("build v1: %v", err)
	}
	if err := a.SaveAndRestartWithRollback(cfg1, meta1, nil); err != nil {
		t.Fatalf("save v1: %v", err)
	}

	// Simulate failure when saving v2
	fr.failRestart = true
	cfg2, meta2, err := a.BuildServerConfig(ServerInput{
		InstanceName:  "srv",
		NetworkName:   "net-v2",
		NetworkSecret: "secret-v2-123456",
		ListenPort:    11010,
	})
	if err != nil {
		t.Fatalf("build v2: %v", err)
	}
	if err := a.SaveAndRestartWithRollback(cfg2, meta2, nil); err == nil {
		t.Fatal("expected failure from fake runner")
	}

	restored, err := store.Load("srv")
	if err != nil {
		t.Fatalf("reload after rollback: %v", err)
	}
	if restored.Config.NetworkIdentity.NetworkName != "net-v1" {
		t.Fatalf("expected rollback to net-v1, got %s", restored.Config.NetworkIdentity.NetworkName)
	}
}

func TestRewriteWGEndpoint(t *testing.T) {
	in := "[Peer]\nEndpoint = 0.0.0.0:51820 # replace wildcard with the public address\nPersistentKeepalive = 25"
	got := rewriteWGEndpoint(in, "203.0.113.10")
	want := "[Peer]\nEndpoint = 203.0.113.10:51820\nPersistentKeepalive = 25"
	if got != want {
		t.Fatalf("rewriteWGEndpoint:\ngot:  %q\nwant: %q", got, want)
	}
}

func TestMergeWGAllowedIPsAndQR(t *testing.T) {
	in := "[Peer]\nAllowedIPs = 10.126.126.0/24\nEndpoint = 1.2.3.4:51820"
	got := mergeWGAllowedIPs(in, []string{"192.168.1.0/24", "10.126.126.0/24", "10.200.2.0/24"})
	want := "[Peer]\nAllowedIPs = 10.126.126.0/24, 192.168.1.0/24, 10.200.2.0/24\nEndpoint = 1.2.3.4:51820"
	if got != want {
		t.Fatalf("mergeWGAllowedIPs:\ngot:  %q\nwant: %q", got, want)
	}
	qr, err := RenderQRCode(got)
	if err != nil || len(qr) < 20 {
		t.Fatalf("RenderQRCode failed: err=%v len=%d", err, len(qr))
	}
}

func TestGameOptimizeFlags(t *testing.T) {
	a := New(t.TempDir(), t.TempDir())
	cfg, _, err := a.BuildServerConfig(ServerInput{
		InstanceName: "game",
		NetworkName:  "ror2-room",
		ListenPort:   45124,
		GameOptimize: true,
	})
	if err != nil {
		t.Fatalf("build game server: %v", err)
	}
	if cfg.Flags.LatencyFirst == nil || !*cfg.Flags.LatencyFirst {
		t.Fatal("expected latency_first=true for game optimize")
	}
	if cfg.Flags.EnableUDPBroadcastRelay == nil || !*cfg.Flags.EnableUDPBroadcastRelay {
		t.Fatal("expected enable_udp_broadcast_relay=true for game optimize")
	}
}
