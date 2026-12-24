package config

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

type Settings struct {
	Mirror string `json:"mirror,omitempty"`
}

func (s *Store) SettingsPath() string {
	return filepath.Join(filepath.Dir(s.BaseDir), "settings.json")
}

// NormalizeMirror validates and normalizes an optional GitHub proxy prefix.
// Empty input clears the mirror (direct GitHub).
func NormalizeMirror(raw string) (string, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", nil
	}
	u, err := url.Parse(raw)
	if err != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Host == "" {
		return "", fmt.Errorf("无效的加速地址: %s（示例: https://proxy.example.com）", raw)
	}
	return strings.TrimRight(raw, "/"), nil
}

func (s *Store) LoadSettings() (*Settings, error) {
	data, err := os.ReadFile(s.SettingsPath())
	if err != nil {
		if os.IsNotExist(err) {
			return &Settings{}, nil
		}
		return nil, err
	}
	var st Settings
	if err := json.Unmarshal(data, &st); err != nil {
		return nil, fmt.Errorf("parse %s: %w", s.SettingsPath(), err)
	}
	st.Mirror = strings.TrimRight(strings.TrimSpace(st.Mirror), "/")
	return &st, nil
}

func (s *Store) SaveSettings(st *Settings) error {
	if st == nil {
		st = &Settings{}
	}
	norm, err := NormalizeMirror(st.Mirror)
	if err != nil {
		return err
	}
	st.Mirror = norm

	dir := filepath.Dir(s.SettingsPath())
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return fmt.Errorf("create settings dir: %w", err)
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return fmt.Errorf("marshal settings: %w", err)
	}
	return writeFileAtomic(s.SettingsPath(), data, 0o600)
}
