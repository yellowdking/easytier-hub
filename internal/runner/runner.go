package runner

import (
	"errors"
	"os"
)

// Runner abstracts the lifecycle backend for EasyTier instances
// so systemd (binary) and docker backends stay completely decoupled.
type Runner interface {
	BackendName() string
	EnsureReady() error
	EnableAndRestart(instance string) error
	Start(instance string) error
	Stop(instance string) error
	Restart(instance string) error
	DisableAndStop(instance string) error
	State(instance string) string
	IsActive(instance string) bool
	Logs(instance string, lines int) (string, error)
	CleanupUnit() error
}

func CheckRoot() error {
	if os.Geteuid() != 0 {
		return errors.New("需要 root 权限，请使用 sudo 运行")
	}
	return nil
}
