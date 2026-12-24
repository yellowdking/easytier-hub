package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"os/exec"
	"strings"
	"time"

	"github.com/yellowdking/easytier-hub/internal/installer"
)

func PeerTable(binDir, rpcPortal string) (string, error) {
	return runCLI(binDir, rpcPortal, "peer")
}

func RouteTable(binDir, rpcPortal string) (string, error) {
	return runCLI(binDir, rpcPortal, "route")
}

// RouteProxyCIDRs queries `easytier-cli -o json route` and collects all advertised proxy CIDRs in the mesh.
func RouteProxyCIDRs(binDir, rpcPortal string) []string {
	raw, err := runCLI(binDir, rpcPortal, "-o", "json", "route")
	if err != nil || raw == "" {
		return nil
	}
	return ExtractRouteProxyCIDRs([]byte(raw))
}

func NodeInfo(binDir, rpcPortal string) (string, error) {
	return runCLI(binDir, rpcPortal, "node")
}

// VPNPortalInfo returns the raw output from `easytier-cli vpn-portal`.
func VPNPortalInfo(binDir, rpcPortal string) (string, error) {
	return runCLI(binDir, rpcPortal, "vpn-portal")
}

type VPNPortalJSON struct {
	PortalName   string              `json:"portal_name"`
	ClientConfig string              `json:"client_config"`
	Clients      []VPNPortalClientJS `json:"clients"`
}

type VPNPortalClientJS struct {
	Name         string `json:"name"`
	VirtualIP    string `json:"virtual_ip"`
	ClientConfig string `json:"client_config"`
}

// VPNPortalJSONInfo queries `easytier-cli -o json vpn-portal` for structured WireGuard configs.
func VPNPortalJSONInfo(binDir, rpcPortal string) (*VPNPortalJSON, string, error) {
	raw, err := runCLI(binDir, rpcPortal, "-o", "json", "vpn-portal")
	if err != nil {
		return nil, raw, err
	}
	var parsed VPNPortalJSON
	if err := json.Unmarshal([]byte(raw), &parsed); err != nil {
		return nil, raw, nil
	}
	return &parsed, raw, nil
}

func runCLI(binDir, rpcPortal string, args ...string) (string, error) {
	cliBin := installer.CLIPath(binDir)
	cmdArgs := append([]string{"-p", rpcPortal}, args...)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	out, err := exec.CommandContext(ctx, cliBin, cmdArgs...).CombinedOutput()
	text := strings.TrimSpace(string(out))
	if err != nil {
		return text, fmt.Errorf("easytier-cli %s 失败: %w (%s)", strings.Join(args, " "), err, text)
	}
	return text, nil
}

func DetectPublicIP(ctx context.Context) string {
	endpoints := []string{
		"https://api.ipify.org",
		"https://ifconfig.me/ip",
		"https://ip.sb",
	}
	client := &http.Client{Timeout: 3 * time.Second}
	for _, ep := range endpoints {
		req, err := http.NewRequestWithContext(ctx, http.MethodGet, ep, nil)
		if err != nil {
			continue
		}
		req.Header.Set("User-Agent", "curl/8.0")
		resp, err := client.Do(req)
		if err != nil {
			continue
		}
		body, err := io.ReadAll(io.LimitReader(resp.Body, 64))
		resp.Body.Close()
		if err != nil || resp.StatusCode != http.StatusOK {
			continue
		}
		candidate := strings.TrimSpace(string(body))
		if addr, err := netip.ParseAddr(candidate); err == nil && addr.Is4() {
			return addr.String()
		}
	}
	return ""
}

func ProbeTCPPeer(peerURI string, timeout time.Duration) (time.Duration, error) {
	u, err := url.Parse(peerURI)
	if err != nil {
		return 0, err
	}
	if strings.ToLower(u.Scheme) != "tcp" {
		return 0, nil
	}
	start := time.Now()
	conn, err := net.DialTimeout("tcp", u.Host, timeout)
	if err != nil {
		return 0, err
	}
	_ = conn.Close()
	return time.Since(start), nil
}
