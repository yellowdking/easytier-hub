package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/pelletier/go-toml/v2"
)

type Store struct {
	BaseDir string
}

type InstanceRecord struct {
	Config *EasyTierConfig
	Meta   *InstanceMeta
}

// managedTopKeys and managedFlagKeys enumerate the exact TOML keys owned by easytier-hub.
// Any other user-added TOML fields (e.g. [acl], stun_servers, socket_mark) are preserved on Save.
var managedTopKeys = []string{
	"instance_name",
	"hostname",
	"ipv4",
	"dhcp",
	"listeners",
	"mapped_listeners",
	"exit_nodes",
	"socks5_proxy",
	"network_identity",
	"peer",
	"proxy_network",
	"port_forward",
	"vpn_portal_config",
}

var managedFlagKeys = []string{
	"private_mode",
	"relay_network_whitelist",
	"relay_all_peer_rpc",
	"foreign_relay_bps_limit",
	"no_tun",
	"use_smoltcp",
	"latency_first",
	"disable_p2p",
	"enable_exit_node",
	"enable_encryption",
	"accept_dns",
	"enable_kcp_proxy",
	"enable_quic_proxy",
	"enable_udp_broadcast_relay",
	"data_compress_algo",
	"mtu",
}

func NewStore(baseDir string) *Store {
	if baseDir == "" {
		baseDir = DefaultConfigDir
	}
	return &Store{BaseDir: baseDir}
}

func (s *Store) TOMLPath(name string) string {
	return filepath.Join(s.BaseDir, name+".toml")
}

func (s *Store) EnvPath(name string) string {
	return filepath.Join(s.BaseDir, name+".env")
}

func (s *Store) MetaPath(name string) string {
	return filepath.Join(s.BaseDir, name+".meta.json")
}

func (s *Store) Exists(name string) bool {
	_, err := os.Stat(s.TOMLPath(name))
	return err == nil
}

func (s *Store) AllocateRPCPort(name string) (int, error) {
	if rec, err := s.Load(name); err == nil && rec.Meta.RPCPortal != "" {
		if port := parsePortalPort(rec.Meta.RPCPortal); port > 0 {
			return port, nil
		}
	}
	used := make(map[int]bool)
	records, _ := s.List()
	for _, r := range records {
		if port := parsePortalPort(r.Meta.RPCPortal); port > 0 {
			used[port] = true
		}
	}
	for port := DefaultRPCPortStart; port < DefaultRPCPortStart+1000; port++ {
		if !used[port] {
			return port, nil
		}
	}
	return 0, errors.New("无可用本地管理端口")
}

func (s *Store) Save(cfg *EasyTierConfig, meta *InstanceMeta) error {
	if err := ValidateInstanceName(cfg.InstanceName); err != nil {
		return err
	}
	if meta.Name == "" {
		meta.Name = cfg.InstanceName
	}
	if meta.Backend == "" {
		meta.Backend = "systemd"
	}
	if meta.RPCPortal == "" {
		port, err := s.AllocateRPCPort(cfg.InstanceName)
		if err != nil {
			return err
		}
		meta.RPCPortal = fmt.Sprintf("127.0.0.1:%d", port)
	}
	if err := ValidateInstance(cfg, meta); err != nil {
		return err
	}
	if err := s.CheckHostConflicts(cfg, meta); err != nil {
		return err
	}
	meta.UpdatedAt = time.Now().UTC()

	if err := os.MkdirAll(s.BaseDir, 0o700); err != nil {
		return fmt.Errorf("create config dir: %w", err)
	}

	tomlBytes, err := s.marshalPreservingUnknown(cfg)
	if err != nil {
		return fmt.Errorf("marshal toml: %w", err)
	}
	metaBytes, err := json.MarshalIndent(meta, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal meta: %w", err)
	}
	envContent := fmt.Sprintf("ET_RPC_PORTAL=%s\n", meta.RPCPortal)

	if err := writeFileAtomic(s.TOMLPath(cfg.InstanceName), tomlBytes, 0o600); err != nil {
		return err
	}
	if err := writeFileAtomic(s.EnvPath(cfg.InstanceName), []byte(envContent), 0o600); err != nil {
		return err
	}
	if err := writeFileAtomic(s.MetaPath(cfg.InstanceName), metaBytes, 0o600); err != nil {
		return err
	}
	return nil
}

func (s *Store) marshalPreservingUnknown(cfg *EasyTierConfig) ([]byte, error) {
	managedBytes, err := toml.Marshal(cfg)
	if err != nil {
		return nil, err
	}
	existingBytes, err := os.ReadFile(s.TOMLPath(cfg.InstanceName))
	if err != nil {
		if os.IsNotExist(err) {
			return managedBytes, nil
		}
		return nil, err
	}

	var existingDoc map[string]any
	if err := toml.Unmarshal(existingBytes, &existingDoc); err != nil || existingDoc == nil {
		return managedBytes, nil
	}
	var managedDoc map[string]any
	if err := toml.Unmarshal(managedBytes, &managedDoc); err != nil {
		return nil, err
	}

	for _, k := range managedTopKeys {
		if v, ok := managedDoc[k]; ok {
			existingDoc[k] = v
		} else {
			delete(existingDoc, k)
		}
	}

	existingFlags, _ := existingDoc["flags"].(map[string]any)
	if existingFlags == nil {
		existingFlags = make(map[string]any)
	}
	managedFlags, _ := managedDoc["flags"].(map[string]any)
	for _, fk := range managedFlagKeys {
		if managedFlags != nil {
			if v, ok := managedFlags[fk]; ok {
				existingFlags[fk] = v
				continue
			}
		}
		delete(existingFlags, fk)
	}
	existingDoc["flags"] = existingFlags

	return toml.Marshal(existingDoc)
}

func (s *Store) Load(name string) (*InstanceRecord, error) {
	if err := ValidateInstanceName(name); err != nil {
		return nil, err
	}
	tomlBytes, err := os.ReadFile(s.TOMLPath(name))
	if err != nil {
		return nil, err
	}
	var cfg EasyTierConfig
	if err := toml.Unmarshal(tomlBytes, &cfg); err != nil {
		return nil, fmt.Errorf("parse %s: %w", s.TOMLPath(name), err)
	}
	if cfg.InstanceName == "" {
		cfg.InstanceName = name
	}

	meta := &InstanceMeta{
		Name:      name,
		Backend:   "systemd",
		RPCPortal: fmt.Sprintf("127.0.0.1:%d", DefaultRPCPortStart),
	}
	if metaBytes, err := os.ReadFile(s.MetaPath(name)); err == nil {
		if err := json.Unmarshal(metaBytes, meta); err != nil {
			return nil, fmt.Errorf("parse %s: %w", s.MetaPath(name), err)
		}
		if meta.Backend == "" {
			meta.Backend = "systemd"
		}
	} else {
		if len(cfg.Listeners) > 0 && len(cfg.Peers) == 0 {
			meta.Role = RoleServer
		} else {
			meta.Role = RoleClient
		}
	}
	return &InstanceRecord{Config: &cfg, Meta: meta}, nil
}

func (s *Store) List() ([]*InstanceRecord, error) {
	entries, err := os.ReadDir(s.BaseDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	var names []string
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".toml") {
			continue
		}
		name := strings.TrimSuffix(entry.Name(), ".toml")
		if ValidateInstanceName(name) == nil {
			names = append(names, name)
		}
	}
	sort.Strings(names)
	records := make([]*InstanceRecord, 0, len(names))
	for _, name := range names {
		rec, err := s.Load(name)
		if err != nil {
			continue
		}
		records = append(records, rec)
	}
	return records, nil
}

func (s *Store) Delete(name string) error {
	if err := ValidateInstanceName(name); err != nil {
		return err
	}
	for _, p := range []string{s.TOMLPath(name), s.EnvPath(name), s.MetaPath(name)} {
		if err := os.Remove(p); err != nil && !os.IsNotExist(err) {
			return err
		}
	}
	return nil
}

type Snapshot struct {
	existed   bool
	tomlBytes []byte
	envBytes  []byte
	metaBytes []byte
}

func (s *Store) Snapshot(name string) *Snapshot {
	snap := &Snapshot{}
	if b, err := os.ReadFile(s.TOMLPath(name)); err == nil {
		snap.existed = true
		snap.tomlBytes = b
	}
	if b, err := os.ReadFile(s.EnvPath(name)); err == nil {
		snap.envBytes = b
	}
	if b, err := os.ReadFile(s.MetaPath(name)); err == nil {
		snap.metaBytes = b
	}
	return snap
}

func (s *Store) Restore(name string, snap *Snapshot) error {
	if snap == nil {
		return nil
	}
	if !snap.existed {
		return s.Delete(name)
	}
	if len(snap.tomlBytes) > 0 {
		if err := writeFileAtomic(s.TOMLPath(name), snap.tomlBytes, 0o600); err != nil {
			return err
		}
	}
	if len(snap.envBytes) > 0 {
		if err := writeFileAtomic(s.EnvPath(name), snap.envBytes, 0o600); err != nil {
			return err
		}
	}
	if len(snap.metaBytes) > 0 {
		if err := writeFileAtomic(s.MetaPath(name), snap.metaBytes, 0o600); err != nil {
			return err
		}
	}
	return nil
}

func writeFileAtomic(path string, data []byte, perm os.FileMode) error {
	dir := filepath.Dir(path)
	tmp, err := os.CreateTemp(dir, ".tmp-*")
	if err != nil {
		return fmt.Errorf("create temp file for %s: %w", path, err)
	}
	tmpName := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpName)
		}
	}()
	if err := tmp.Chmod(perm); err != nil {
		_ = tmp.Close()
		return err
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpName, path); err != nil {
		return fmt.Errorf("rename %s: %w", path, err)
	}
	cleanup = false
	return nil
}

func parsePortalPort(portal string) int {
	idx := strings.LastIndex(portal, ":")
	if idx < 0 || idx+1 >= len(portal) {
		return 0
	}
	port, err := strconv.Atoi(portal[idx+1:])
	if err != nil {
		return 0
	}
	return port
}
