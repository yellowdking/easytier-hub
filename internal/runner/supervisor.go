package runner

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/yellowdking/easytier-hub/internal/config"
)

const (
	DefaultSupervisorSocket = "/run/easytier-hub/supervisor.sock"
	DefaultSupervisorLogDir = "/var/log/easytier-hub"
)

type supervisorReq struct {
	Instance string `json:"instance"`
	Lines    int    `json:"lines,omitempty"`
}

type supervisorResp struct {
	OK    bool   `json:"ok"`
	State string `json:"state,omitempty"`
	Logs  string `json:"logs,omitempty"`
	Error string `json:"error,omitempty"`
}

// SupervisorClient talks to the in-container `easytier-hub serve` daemon over a Unix domain socket.
type SupervisorClient struct {
	BinDir     string
	ConfigDir  string
	SocketPath string
	LogDir     string
}

func NewSupervisorClient(binDir, configDir, socketPath string) *SupervisorClient {
	if binDir == "" {
		binDir = config.DefaultInstallDir
	}
	if configDir == "" {
		configDir = config.DefaultConfigDir
	}
	if socketPath == "" {
		socketPath = os.Getenv("EASYTIER_HUB_SOCKET")
	}
	if socketPath == "" {
		socketPath = DefaultSupervisorSocket
	}
	return &SupervisorClient{
		BinDir:     binDir,
		ConfigDir:  configDir,
		SocketPath: socketPath,
		LogDir:     DefaultSupervisorLogDir,
	}
}

func (c *SupervisorClient) BackendName() string { return BackendSupervisor }
func (c *SupervisorClient) EnsureReady() error {
	if _, err := os.Stat(c.SocketPath); err != nil {
		return fmt.Errorf("容器守护进程未运行 (%s)，请先以后台模式启动容器 (easytier-hub serve)", c.SocketPath)
	}
	return nil
}

func (c *SupervisorClient) EnableAndRestart(instance string) error {
	return c.callAction("/restart", instance)
}

func (c *SupervisorClient) Start(instance string) error {
	return c.callAction("/start", instance)
}

func (c *SupervisorClient) Stop(instance string) error {
	return c.callAction("/stop", instance)
}

func (c *SupervisorClient) Restart(instance string) error {
	return c.callAction("/restart", instance)
}

func (c *SupervisorClient) DisableAndStop(instance string) error {
	return c.callAction("/stop", instance)
}

func (c *SupervisorClient) State(instance string) string {
	resp, err := c.do("/state", supervisorReq{Instance: instance})
	if err != nil {
		return "inactive"
	}
	if resp.State == "" {
		return "inactive"
	}
	return resp.State
}

func (c *SupervisorClient) IsActive(instance string) bool {
	return c.State(instance) == "active"
}

func (c *SupervisorClient) Logs(instance string, lines int) (string, error) {
	if lines <= 0 {
		lines = 30
	}
	resp, err := c.do("/logs", supervisorReq{Instance: instance, Lines: lines})
	if err != nil {
		// Fall back to direct file read when daemon is offline
		return tailLogFile(filepath.Join(c.LogDir, instance+".log"), lines)
	}
	if !resp.OK && resp.Error != "" {
		return resp.Logs, errors.New(resp.Error)
	}
	return resp.Logs, nil
}

func (c *SupervisorClient) CleanupUnit() error { return nil }

func (c *SupervisorClient) callAction(path, instance string) error {
	resp, err := c.do(path, supervisorReq{Instance: instance})
	if err != nil {
		return err
	}
	if !resp.OK {
		if resp.Logs != "" {
			return fmt.Errorf("%s\n%s", resp.Error, resp.Logs)
		}
		return errors.New(resp.Error)
	}
	return nil
}

func (c *SupervisorClient) do(path string, reqBody supervisorReq) (*supervisorResp, error) {
	if err := c.EnsureReady(); err != nil {
		return nil, err
	}
	payload, err := json.Marshal(reqBody)
	if err != nil {
		return nil, err
	}
	client := &http.Client{
		Timeout: 10 * time.Second,
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, _, _ string) (net.Conn, error) {
				var d net.Dialer
				return d.DialContext(ctx, "unix", c.SocketPath)
			},
		},
	}
	resp, err := client.Post("http://unix"+path, "application/json", bytes.NewReader(payload))
	if err != nil {
		return nil, fmt.Errorf("连接容器守护进程失败: %w", err)
	}
	defer resp.Body.Close()
	body, err := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if err != nil {
		return nil, err
	}
	var out supervisorResp
	if err := json.Unmarshal(body, &out); err != nil {
		return nil, fmt.Errorf("解析守护进程响应失败: %w", err)
	}
	return &out, nil
}

// SupervisorDaemon runs as PID 1 inside a Docker container, supervising easytier-core instances.
type SupervisorDaemon struct {
	BinDir     string
	ConfigDir  string
	SocketPath string
	LogDir     string

	mu       sync.Mutex
	procs    map[string]*managedProc
	rpcPorts map[string]int
}

type managedProc struct {
	name    string
	cancel  context.CancelFunc
	done    chan struct{}
	mu      sync.Mutex
	running bool
	lastErr string
}

func NewSupervisorDaemon(binDir, configDir, socketPath, logDir string) *SupervisorDaemon {
	if binDir == "" {
		binDir = config.DefaultInstallDir
	}
	if configDir == "" {
		configDir = config.DefaultConfigDir
	}
	if socketPath == "" {
		socketPath = DefaultSupervisorSocket
	}
	if logDir == "" {
		logDir = DefaultSupervisorLogDir
	}
	return &SupervisorDaemon{
		BinDir:     binDir,
		ConfigDir:  configDir,
		SocketPath: socketPath,
		LogDir:     logDir,
		procs:      make(map[string]*managedProc),
		rpcPorts:   make(map[string]int),
	}
}

func (d *SupervisorDaemon) Run(ctx context.Context) error {
	if err := os.MkdirAll(filepath.Dir(d.SocketPath), 0o700); err != nil {
		return err
	}
	if err := os.MkdirAll(d.LogDir, 0o755); err != nil {
		return err
	}
	_ = os.Remove(d.SocketPath)

	ln, err := net.Listen("unix", d.SocketPath)
	if err != nil {
		return fmt.Errorf("listen unix socket %s: %w", d.SocketPath, err)
	}
	_ = os.Chmod(d.SocketPath, 0o600)

	mux := http.NewServeMux()
	mux.HandleFunc("/start", d.handleStart)
	mux.HandleFunc("/stop", d.handleStop)
	mux.HandleFunc("/restart", d.handleRestart)
	mux.HandleFunc("/state", d.handleState)
	mux.HandleFunc("/logs", d.handleLogs)

	srv := &http.Server{Handler: mux}

	// Auto-start all saved instances on container boot
	store := config.NewStore(d.ConfigDir)
	records, _ := store.List()
	if len(records) == 0 {
		fmt.Println("[easytier-hub] 暂无已配置实例，请执行: docker exec -it easytier-hub easytier-hub")
	} else {
		for _, rec := range records {
			fmt.Printf("[easytier-hub] 启动实例 %s (%s)\n", rec.Meta.Name, rec.Meta.Role)
			if err := d.startInstance(rec.Meta.Name); err != nil {
				fmt.Fprintf(os.Stderr, "[easytier-hub] 实例 %s 启动失败: %v\n", rec.Meta.Name, err)
			}
		}
	}

	errCh := make(chan error, 1)
	go func() {
		if err := srv.Serve(ln); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	select {
	case <-ctx.Done():
		fmt.Println("[easytier-hub] 收到退出信号，正在停止所有实例...")
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(shutdownCtx)
		d.stopAll()
		_ = os.Remove(d.SocketPath)
		return nil
	case err := <-errCh:
		d.stopAll()
		return err
	}
}

func (d *SupervisorDaemon) handleStart(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeReq(w, r)
	if !ok {
		return
	}
	if err := d.startInstance(req.Instance); err != nil {
		logs, _ := tailLogFile(d.logPath(req.Instance), 25)
		writeJSON(w, supervisorResp{OK: false, Error: err.Error(), Logs: logs})
		return
	}
	writeJSON(w, supervisorResp{OK: true, State: "active"})
}

func (d *SupervisorDaemon) handleStop(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeReq(w, r)
	if !ok {
		return
	}
	d.stopInstance(req.Instance)
	writeJSON(w, supervisorResp{OK: true, State: "inactive"})
}

func (d *SupervisorDaemon) handleRestart(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeReq(w, r)
	if !ok {
		return
	}
	d.stopInstance(req.Instance)
	if err := d.startInstance(req.Instance); err != nil {
		logs, _ := tailLogFile(d.logPath(req.Instance), 25)
		writeJSON(w, supervisorResp{OK: false, Error: err.Error(), Logs: logs})
		return
	}
	writeJSON(w, supervisorResp{OK: true, State: "active"})
}

func (d *SupervisorDaemon) handleState(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeReq(w, r)
	if !ok {
		return
	}
	writeJSON(w, supervisorResp{OK: true, State: d.instanceState(req.Instance)})
}

func (d *SupervisorDaemon) handleLogs(w http.ResponseWriter, r *http.Request) {
	req, ok := decodeReq(w, r)
	if !ok {
		return
	}
	lines := req.Lines
	if lines <= 0 {
		lines = 30
	}
	logs, err := tailLogFile(d.logPath(req.Instance), lines)
	if err != nil {
		writeJSON(w, supervisorResp{OK: false, Error: err.Error()})
		return
	}
	writeJSON(w, supervisorResp{OK: true, Logs: logs})
}

func (d *SupervisorDaemon) startInstance(name string) error {
	if err := config.ValidateInstanceName(name); err != nil {
		return err
	}
	tomlPath := filepath.Join(d.ConfigDir, name+".toml")
	if _, err := os.Stat(tomlPath); err != nil {
		return fmt.Errorf("找不到配置文件 %s", tomlPath)
	}

	d.mu.Lock()
	if existing, ok := d.procs[name]; ok {
		existing.mu.Lock()
		running := existing.running
		existing.mu.Unlock()
		if running {
			d.mu.Unlock()
			return nil
		}
	}

	pCtx, cancel := context.WithCancel(context.Background())
	mp := &managedProc{
		name:   name,
		cancel: cancel,
		done:   make(chan struct{}),
	}
	d.procs[name] = mp
	d.mu.Unlock()

	go d.superviseLoop(pCtx, mp)

	// Wait briefly to confirm easytier-core parsed config and stayed alive.
	time.Sleep(1000 * time.Millisecond)
	mp.mu.Lock()
	running := mp.running
	lastErr := mp.lastErr
	mp.mu.Unlock()
	if !running {
		d.stopInstance(name)
		if lastErr != "" {
			return fmt.Errorf("实例 %s 启动失败: %s", name, lastErr)
		}
		return fmt.Errorf("实例 %s 未能保持运行状态", name)
	}
	return nil
}

func (d *SupervisorDaemon) superviseLoop(ctx context.Context, mp *managedProc) {
	defer close(mp.done)
	coreBin := filepath.Join(d.BinDir, "easytier-core")
	tomlPath := filepath.Join(d.ConfigDir, mp.name+".toml")
	envPath := filepath.Join(d.ConfigDir, mp.name+".env")

	for {
		if ctx.Err() != nil {
			return
		}
		logFile, err := os.OpenFile(d.logPath(mp.name), os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o640)
		if err != nil {
			mp.setStopped(err.Error())
			return
		}

		cmd := exec.Command(coreBin, "-c", tomlPath)
		envList := readEnvFile(envPath)
		if !hasEnvKey(envList, "ET_RPC_PORTAL") {
			envList = append(envList, fmt.Sprintf("ET_RPC_PORTAL=127.0.0.1:%d", d.fallbackRPCPort(mp.name)))
		}
		cmd.Env = append(os.Environ(), envList...)
		cmd.Stdout = io.MultiWriter(os.Stdout, logFile)
		cmd.Stderr = io.MultiWriter(os.Stderr, logFile)

		if err := cmd.Start(); err != nil {
			_ = logFile.Close()
			mp.setStopped(err.Error())
			return
		}

		mp.mu.Lock()
		mp.running = true
		mp.lastErr = ""
		mp.mu.Unlock()

		waitDone := make(chan error, 1)
		go func() {
			waitDone <- cmd.Wait()
		}()

		select {
		case <-ctx.Done():
			_ = cmd.Process.Signal(syscall.SIGTERM)
			select {
			case <-waitDone:
			case <-time.After(3 * time.Second):
				_ = cmd.Process.Kill()
				<-waitDone
			}
			_ = logFile.Close()
			mp.setStopped("")
			return
		case err := <-waitDone:
			_ = logFile.Close()
			errMsg := ""
			if err != nil {
				errMsg = err.Error()
			}
			mp.setStopped(errMsg)
			// Backoff before restart unless canceled
			select {
			case <-ctx.Done():
				return
			case <-time.After(3 * time.Second):
			}
		}
	}
}

func (mp *managedProc) setStopped(errMsg string) {
	mp.mu.Lock()
	mp.running = false
	mp.lastErr = errMsg
	mp.mu.Unlock()
}

func (d *SupervisorDaemon) stopInstance(name string) {
	d.mu.Lock()
	mp, ok := d.procs[name]
	if ok {
		delete(d.procs, name)
	}
	d.mu.Unlock()
	if !ok {
		return
	}
	mp.cancel()
	select {
	case <-mp.done:
	case <-time.After(5 * time.Second):
	}
}

func (d *SupervisorDaemon) stopAll() {
	d.mu.Lock()
	names := make([]string, 0, len(d.procs))
	for name := range d.procs {
		names = append(names, name)
	}
	d.mu.Unlock()
	for _, name := range names {
		d.stopInstance(name)
	}
}

func (d *SupervisorDaemon) instanceState(name string) string {
	d.mu.Lock()
	mp, ok := d.procs[name]
	d.mu.Unlock()
	if !ok {
		return "inactive"
	}
	mp.mu.Lock()
	defer mp.mu.Unlock()
	if mp.running {
		return "active"
	}
	return "failed"
}

func (d *SupervisorDaemon) logPath(name string) string {
	return filepath.Join(d.LogDir, name+".log")
}

func (d *SupervisorDaemon) fallbackRPCPort(name string) int {
	d.mu.Lock()
	defer d.mu.Unlock()
	if p, ok := d.rpcPorts[name]; ok {
		return p
	}
	used := make(map[int]bool, len(d.rpcPorts))
	for _, p := range d.rpcPorts {
		used[p] = true
	}
	for p := config.DefaultRPCPortStart; p < config.DefaultRPCPortStart+1000; p++ {
		if !used[p] {
			d.rpcPorts[name] = p
			return p
		}
	}
	return config.DefaultRPCPortStart
}

func hasEnvKey(envs []string, key string) bool {
	prefix := key + "="
	for _, kv := range envs {
		if strings.HasPrefix(kv, prefix) {
			return true
		}
	}
	return false
}

func readEnvFile(path string) []string {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	var out []string
	scanner := bufio.NewScanner(bytes.NewReader(data))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" || strings.HasPrefix(line, "#") || !strings.Contains(line, "=") {
			continue
		}
		out = append(out, line)
	}
	return out
}

func tailLogFile(path string, lines int) (string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", err
	}
	all := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	if len(all) > lines {
		all = all[len(all)-lines:]
	}
	return strings.Join(all, "\n"), nil
}

func decodeReq(w http.ResponseWriter, r *http.Request) (supervisorReq, bool) {
	var req supervisorReq
	if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&req); err != nil {
		writeJSON(w, supervisorResp{OK: false, Error: "invalid request"})
		return req, false
	}
	if err := config.ValidateInstanceName(req.Instance); err != nil {
		writeJSON(w, supervisorResp{OK: false, Error: err.Error()})
		return req, false
	}
	return req, true
}

func writeJSON(w http.ResponseWriter, resp supervisorResp) {
	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(resp)
}
