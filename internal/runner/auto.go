package runner

import (
	"os"
	"strings"
)

const (
	BackendAuto       = "auto"
	BackendSystemd    = "systemd"
	BackendSupervisor = "supervisor"
)

// NewAuto selects the appropriate instance lifecycle backend:
// explicit flag/env first, otherwise systemd if available, falling back to supervisor (Docker/container).
func NewAuto(binDir, configDir, explicitBackend string) Runner {
	choice := strings.ToLower(strings.TrimSpace(explicitBackend))
	if choice == "" || choice == BackendAuto {
		choice = strings.ToLower(strings.TrimSpace(os.Getenv("EASYTIER_HUB_BACKEND")))
	}
	switch choice {
	case BackendSystemd:
		return NewSystemd(binDir, configDir)
	case BackendSupervisor:
		return NewSupervisorClient(binDir, configDir, "")
	default:
		if hasSystemd() {
			return NewSystemd(binDir, configDir)
		}
		return NewSupervisorClient(binDir, configDir, "")
	}
}

func hasSystemd() bool {
	fi, err := os.Stat("/run/systemd/system")
	return err == nil && fi.IsDir()
}
