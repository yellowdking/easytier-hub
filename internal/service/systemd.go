package service

import (
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"

	"github.com/yellowdking/easytier-hub/internal/config"
)

const (
	UnitTemplatePath = "/etc/systemd/system/easytier-hub@.service"
	UnitPrefix       = "easytier-hub@"
)

type Manager struct {
	BinDir    string
	ConfigDir string
	UnitPath  string
}

func NewManager(binDir, configDir string) *Manager {
	if binDir == "" {
		binDir = config.DefaultInstallDir
	}
	if configDir == "" {
		configDir = config.DefaultConfigDir
	}
	return &Manager{
		BinDir:    binDir,
		ConfigDir: configDir,
		UnitPath:  UnitTemplatePath,
	}
}

func CheckRoot() error {
	if os.Geteuid() != 0 {
		return errors.New("需要 root 权限，请使用 sudo 运行")
	}
	return nil
}

func UnitName(instance string) string {
	return UnitPrefix + instance + ".service"
}

func (m *Manager) RenderUnitTemplate() string {
	coreBin := filepath.Join(m.BinDir, "easytier-core")
	envFile := filepath.Join(m.ConfigDir, "%i.env")
	cfgFile := filepath.Join(m.ConfigDir, "%i.toml")
	return fmt.Sprintf(`[Unit]
Description=EasyTier Hub (%%i)
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
EnvironmentFile=%s
ExecStart=%s -c %s
Restart=always
RestartSec=3
LimitNOFILE=1048576

[Install]
WantedBy=multi-user.target
`, envFile, coreBin, cfgFile)
}

func (m *Manager) EnsureUnit() error {
	content := m.RenderUnitTemplate()
	existing, err := os.ReadFile(m.UnitPath)
	if err == nil && string(existing) == content {
		return nil
	}
	if err := os.WriteFile(m.UnitPath, []byte(content), 0o644); err != nil {
		return fmt.Errorf("写入 systemd 服务模板失败: %w", err)
	}
	if out, err := exec.Command("systemctl", "daemon-reload").CombinedOutput(); err != nil {
		return fmt.Errorf("systemctl daemon-reload 失败: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (m *Manager) EnableAndRestart(instance string) error {
	if err := m.EnsureUnit(); err != nil {
		return err
	}
	unit := UnitName(instance)
	if out, err := exec.Command("systemctl", "enable", unit).CombinedOutput(); err != nil {
		return fmt.Errorf("启用服务失败: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	if out, err := exec.Command("systemctl", "restart", unit).CombinedOutput(); err != nil {
		logs, _ := m.Logs(instance, 20)
		return fmt.Errorf("启动服务失败: %w (%s)\n%s", err, strings.TrimSpace(string(out)), logs)
	}
	return m.waitHealthy(instance, 3*time.Second)
}

func (m *Manager) Start(instance string) error {
	if err := m.EnsureUnit(); err != nil {
		return err
	}
	unit := UnitName(instance)
	if out, err := exec.Command("systemctl", "start", unit).CombinedOutput(); err != nil {
		logs, _ := m.Logs(instance, 20)
		return fmt.Errorf("启动服务失败: %w (%s)\n%s", err, strings.TrimSpace(string(out)), logs)
	}
	return m.waitHealthy(instance, 3*time.Second)
}

func (m *Manager) Stop(instance string) error {
	unit := UnitName(instance)
	if out, err := exec.Command("systemctl", "stop", unit).CombinedOutput(); err != nil {
		return fmt.Errorf("停止服务失败: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func (m *Manager) Restart(instance string) error {
	unit := UnitName(instance)
	if out, err := exec.Command("systemctl", "restart", unit).CombinedOutput(); err != nil {
		logs, _ := m.Logs(instance, 20)
		return fmt.Errorf("重启服务失败: %w (%s)\n%s", err, strings.TrimSpace(string(out)), logs)
	}
	return m.waitHealthy(instance, 3*time.Second)
}

func (m *Manager) DisableAndStop(instance string) error {
	unit := UnitName(instance)
	_ = exec.Command("systemctl", "stop", unit).Run()
	_ = exec.Command("systemctl", "disable", unit).Run()
	return nil
}

func (m *Manager) State(instance string) string {
	out, err := exec.Command("systemctl", "is-active", UnitName(instance)).CombinedOutput()
	state := strings.TrimSpace(string(out))
	if state == "" && err != nil {
		return "unknown"
	}
	return state
}

func (m *Manager) IsActive(instance string) bool {
	return m.State(instance) == "active"
}

func (m *Manager) Logs(instance string, lines int) (string, error) {
	if lines <= 0 {
		lines = 30
	}
	out, err := exec.Command("journalctl", "-u", UnitName(instance), "-n", fmt.Sprintf("%d", lines), "--no-pager").CombinedOutput()
	return strings.TrimSpace(string(out)), err
}

func (m *Manager) RemoveUnit() error {
	if err := os.Remove(m.UnitPath); err != nil && !os.IsNotExist(err) {
		return err
	}
	_ = exec.Command("systemctl", "daemon-reload").Run()
	return nil
}

func (m *Manager) waitHealthy(instance string, timeout time.Duration) error {
	deadline := time.Now().Add(timeout)
	// Give easytier-core a short moment to parse TOML and bind ports before declaring healthy.
	time.Sleep(800 * time.Millisecond)
	for {
		state := m.State(instance)
		if state == "active" {
			return nil
		}
		if state == "failed" || state == "inactive" {
			logs, _ := m.Logs(instance, 25)
			return fmt.Errorf("服务状态异常 (%s):\n%s", state, logs)
		}
		if time.Now().After(deadline) {
			logs, _ := m.Logs(instance, 25)
			return fmt.Errorf("服务启动超时 (%s):\n%s", state, logs)
		}
		time.Sleep(250 * time.Millisecond)
	}
}
