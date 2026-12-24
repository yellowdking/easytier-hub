package bootstrap

import (
	"context"
	"testing"

	"github.com/yellowdking/easytier-hub/internal/app"
	"github.com/yellowdking/easytier-hub/internal/config"
)

func TestApplyServerEnvPersistsSecretAndWGKey(t *testing.T) {
	cfgDir := t.TempDir()
	a := app.NewWithBackend(cfgDir, t.TempDir(), "supervisor")

	t.Setenv("ET_ROLE", "server")
	t.Setenv("ET_NETWORK", "compose-mesh")
	t.Setenv("ET_SECRET", "")
	t.Setenv("ET_PORT", "11010")
	t.Setenv("ET_PUBLIC_ADDR", "203.0.113.10")
	t.Setenv("ET_WG_PORT", "51820")
	t.Setenv("ET_WG_CLIENTS", "phone=10.126.126.200/24,ipad=10.126.126.201/24")

	sum1, err := ApplyFromEnv(context.Background(), a)
	if err != nil {
		t.Fatalf("first apply: %v", err)
	}
	if !sum1.Configured || sum1.JoinToken == "" {
		t.Fatalf("expected configured summary with join token, got %+v", sum1)
	}
	firstSecret := sum1.Record.Config.NetworkIdentity.NetworkSecret
	firstWGKey := sum1.Record.Config.VpnPortalConfig.WireguardPrivateKey
	if len(sum1.Record.Config.VpnPortalConfig.Clients) != 2 {
		t.Fatalf("expected 2 wg clients, got %+v", sum1.Record.Config.VpnPortalConfig.Clients)
	}

	// Second boot (simulating container recreate): auto-generated secret and WG key must be reused.
	sum2, err := ApplyFromEnv(context.Background(), a)
	if err != nil {
		t.Fatalf("second apply: %v", err)
	}
	if sum2.Record.Config.NetworkIdentity.NetworkSecret != firstSecret {
		t.Fatal("expected network secret to persist across container restarts")
	}
	if sum2.Record.Config.VpnPortalConfig.WireguardPrivateKey != firstWGKey {
		t.Fatal("expected wireguard private key to persist across container restarts")
	}
}

func TestApplyClientEnvFromTokenOnly(t *testing.T) {
	cfgDir := t.TempDir()
	a := app.NewWithBackend(cfgDir, t.TempDir(), "supervisor")

	srvCfg, srvMeta, err := a.BuildServerConfig(app.ServerInput{
		InstanceName:  "srv",
		NetworkName:   "my-net",
		NetworkSecret: "strong-secret-9999",
		PublicAddr:    "203.0.113.10",
		ListenPort:    11010,
	})
	if err != nil {
		t.Fatalf("build server: %v", err)
	}
	realTok, err := app.BuildJoinToken(&config.InstanceRecord{Config: srvCfg, Meta: srvMeta})
	if err != nil {
		t.Fatalf("build token: %v", err)
	}

	cliApp := app.NewWithBackend(t.TempDir(), t.TempDir(), "supervisor")
	t.Setenv("ET_ROLE", "")
	t.Setenv("ET_TOKEN", realTok)
	t.Setenv("ET_SOCKS5", "1080")

	sum, err := ApplyFromEnv(context.Background(), cliApp)
	if err != nil {
		t.Fatalf("apply client env: %v", err)
	}
	if !sum.Configured || sum.Record.Config.NetworkIdentity.NetworkName != "my-net" {
		t.Fatalf("unexpected client summary: %+v", sum)
	}
	if sum.Record.Config.Socks5Proxy != "socks5://127.0.0.1:1080" {
		t.Fatalf("unexpected socks5: %s", sum.Record.Config.Socks5Proxy)
	}
}

func TestApplyNoOpWhenNoEnvSet(t *testing.T) {
	a := app.NewWithBackend(t.TempDir(), t.TempDir(), "supervisor")
	t.Setenv("ET_ROLE", "")
	t.Setenv("ET_TOKEN", "")
	sum, err := ApplyFromEnv(context.Background(), a)
	if err != nil {
		t.Fatalf("unexpected err: %v", err)
	}
	if sum.Configured {
		t.Fatal("expected no-op when neither ET_ROLE nor ET_TOKEN is set")
	}
}
