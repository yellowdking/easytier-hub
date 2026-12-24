package installer

import (
	"archive/zip"
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"github.com/yellowdking/easytier-hub/internal/config"
)

const (
	easyTierRepo    = "EasyTier/EasyTier"
	hubRepo         = "yellowdking/easytier-hub"
	downloadTimeout = 5 * time.Minute
	metadataTimeout = 20 * time.Second
	userAgent       = "easytier-hub"
)

var apiBase = "https://api.github.com"

type Options struct {
	Version string // "latest" or tag like "v2.7.2"
	Mirror  string // optional proxy prefix like "https://ghfast.top/"
	BinDir  string // defaults to /opt/easytier/bin
}

type Result struct {
	Version string
	CoreBin string
	CLIBin  string
}

type githubRelease struct {
	TagName string `json:"tag_name"`
	Assets  []struct {
		Name               string `json:"name"`
		BrowserDownloadURL string `json:"browser_download_url"`
	} `json:"assets"`
}

func ArchName(goarch string) (string, error) {
	switch goarch {
	case "amd64":
		return "x86_64", nil
	case "arm64":
		return "aarch64", nil
	case "arm":
		return "armv7", nil
	default:
		return "", fmt.Errorf("不支持的 CPU 架构: %s", goarch)
	}
}

func CorePath(binDir string) string {
	if binDir == "" {
		binDir = config.DefaultInstallDir
	}
	return filepath.Join(binDir, "easytier-core")
}

func CLIPath(binDir string) string {
	if binDir == "" {
		binDir = config.DefaultInstallDir
	}
	return filepath.Join(binDir, "easytier-cli")
}

func IsInstalled(binDir string) bool {
	if _, err := os.Stat(CorePath(binDir)); err != nil {
		return false
	}
	if _, err := os.Stat(CLIPath(binDir)); err != nil {
		return false
	}
	return true
}

func InstalledVersion(binDir string) (string, error) {
	core := CorePath(binDir)
	if _, err := os.Stat(core); err != nil {
		return "", err
	}
	out, err := exec.Command(core, "--version").CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("query easytier-core version: %w", err)
	}
	line := strings.TrimSpace(string(out))
	if idx := strings.IndexByte(line, '\n'); idx >= 0 {
		line = strings.TrimSpace(line[:idx])
	}
	return line, nil
}

func Install(ctx context.Context, opts Options, progress func(msg string)) (*Result, error) {
	if opts.BinDir == "" {
		opts.BinDir = config.DefaultInstallDir
	}
	if opts.Version == "" {
		opts.Version = "latest"
	}
	if strings.TrimSpace(opts.Mirror) == "" {
		opts.Mirror = strings.TrimSpace(os.Getenv("EASYTIER_HUB_MIRROR"))
	}
	arch, err := ArchName(runtime.GOARCH)
	if err != nil {
		return nil, err
	}
	emit(progress, "查询 EasyTier 版本...")
	rel, err := fetchReleaseForRepo(ctx, easyTierRepo, opts.Version, opts.Mirror)
	if err != nil {
		return nil, err
	}
	assetName := fmt.Sprintf("easytier-linux-%s-%s.zip", arch, rel.TagName)
	var assetURL, checksumURL string
	for _, a := range rel.Assets {
		switch a.Name {
		case assetName:
			assetURL = applyMirror(a.BrowserDownloadURL, opts.Mirror)
		case "SHA256SUMS":
			checksumURL = applyMirror(a.BrowserDownloadURL, opts.Mirror)
		}
	}
	if assetURL == "" {
		return nil, fmt.Errorf("未在 %s 中找到安装包 %s", rel.TagName, assetName)
	}

	tmpDir, err := os.MkdirTemp("", "easytier-install-*")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(tmpDir)

	zipPath := filepath.Join(tmpDir, assetName)
	emit(progress, fmt.Sprintf("下载 %s ...", assetName))
	if err := downloadFile(ctx, assetURL, zipPath); err != nil {
		return nil, fmt.Errorf("下载失败: %w", err)
	}

	if checksumURL != "" {
		emit(progress, "校验文件完整性...")
		if err := verifyChecksum(ctx, checksumURL, assetName, zipPath); err != nil {
			return nil, err
		}
	}

	emit(progress, "解压并安装核心文件...")
	if err := os.MkdirAll(opts.BinDir, 0o755); err != nil {
		return nil, fmt.Errorf("创建目录失败: %w", err)
	}
	if err := extractEasyTierBinaries(zipPath, opts.BinDir); err != nil {
		return nil, err
	}

	return &Result{
		Version: rel.TagName,
		CoreBin: CorePath(opts.BinDir),
		CLIBin:  CLIPath(opts.BinDir),
	}, nil
}

func SelfUpdate(ctx context.Context, version, mirror string, progress func(string)) (string, error) {
	if strings.TrimSpace(version) == "" {
		version = "latest"
	}
	if strings.TrimSpace(mirror) == "" {
		mirror = strings.TrimSpace(os.Getenv("EASYTIER_HUB_MIRROR"))
	}
	var arch string
	switch runtime.GOARCH {
	case "amd64", "arm64":
		arch = runtime.GOARCH
	default:
		return "", fmt.Errorf("不支持的 CPU 架构: %s", runtime.GOARCH)
	}

	execPath, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("定位当前程序路径失败: %w", err)
	}
	if resolved, err := filepath.EvalSymlinks(execPath); err == nil {
		execPath = resolved
	}

	emit(progress, "查询 easytier-hub 版本...")
	rel, err := fetchReleaseForRepo(ctx, hubRepo, version, mirror)
	if err != nil {
		return "", err
	}

	assetName := fmt.Sprintf("easytier-hub-linux-%s", arch)
	var assetURL, checksumURL string
	for _, a := range rel.Assets {
		switch a.Name {
		case assetName:
			assetURL = applyMirror(a.BrowserDownloadURL, mirror)
		case "SHA256SUMS":
			checksumURL = applyMirror(a.BrowserDownloadURL, mirror)
		}
	}
	if assetURL == "" {
		return "", fmt.Errorf("未在 %s 中找到安装包 %s", rel.TagName, assetName)
	}

	tmp, err := os.CreateTemp(filepath.Dir(execPath), ".ethub-update-*")
	if err != nil {
		return "", fmt.Errorf("创建临时文件失败: %w", err)
	}
	tmpPath := tmp.Name()
	_ = tmp.Close()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	emit(progress, fmt.Sprintf("下载 %s (%s) ...", assetName, rel.TagName))
	if err := downloadFile(ctx, assetURL, tmpPath); err != nil {
		return "", fmt.Errorf("下载失败: %w", err)
	}
	if checksumURL != "" {
		emit(progress, "校验文件完整性...")
		if err := verifyChecksum(ctx, checksumURL, assetName, tmpPath); err != nil {
			return "", err
		}
	}
	if err := os.Chmod(tmpPath, 0o755); err != nil {
		return "", err
	}
	if err := os.Rename(tmpPath, execPath); err != nil {
		return "", fmt.Errorf("替换程序失败: %w", err)
	}
	cleanup = false
	return rel.TagName, nil
}

func fetchRelease(ctx context.Context, version, mirror string) (*githubRelease, error) {
	return fetchReleaseForRepo(ctx, easyTierRepo, version, mirror)
}

func fetchReleaseForRepo(ctx context.Context, repo, version, mirror string) (*githubRelease, error) {
	endpoint := fmt.Sprintf("%s/repos/%s/releases/latest", strings.TrimRight(apiBase, "/"), repo)
	if version != "" && version != "latest" {
		if !strings.HasPrefix(version, "v") {
			version = "v" + version
		}
		endpoint = fmt.Sprintf("%s/repos/%s/releases/tags/%s", strings.TrimRight(apiBase, "/"), repo, version)
	}
	if strings.TrimSpace(mirror) != "" {
		if rel, err := fetchReleaseURL(ctx, applyMirror(endpoint, mirror)); err == nil {
			return rel, nil
		}
	}
	return fetchReleaseURL(ctx, endpoint)
}

func fetchReleaseURL(ctx context.Context, endpoint string) (*githubRelease, error) {
	reqCtx, cancel := context.WithTimeout(ctx, metadataTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, endpoint, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", userAgent)
	req.Header.Set("Accept", "application/vnd.github+json")

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return nil, fmt.Errorf("请求 GitHub Release 失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return nil, fmt.Errorf("GitHub API 返回 %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var rel githubRelease
	if err := json.NewDecoder(resp.Body).Decode(&rel); err != nil {
		return nil, fmt.Errorf("解析版本信息失败: %w", err)
	}
	if rel.TagName == "" {
		return nil, errors.New("未获取到有效版本号")
	}
	return &rel, nil
}

func downloadFile(ctx context.Context, rawURL, dstPath string) error {
	reqCtx, cancel := context.WithTimeout(ctx, downloadTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", userAgent)

	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d (%s)", resp.StatusCode, rawURL)
	}
	f, err := os.OpenFile(dstPath, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	if _, err := io.Copy(f, resp.Body); err != nil {
		return err
	}
	return f.Sync()
}

func verifyChecksum(ctx context.Context, checksumURL, assetName, filePath string) error {
	reqCtx, cancel := context.WithTimeout(ctx, metadataTimeout)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodGet, checksumURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", userAgent)
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return fmt.Errorf("下载 SHA256SUMS 失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("获取 SHA256SUMS 返回 HTTP %d", resp.StatusCode)
	}
	data, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return err
	}
	expected := ParseSHA256Sums(data, assetName)
	if expected == "" {
		return nil
	}
	f, err := os.Open(filePath)
	if err != nil {
		return err
	}
	defer f.Close()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return err
	}
	actual := hex.EncodeToString(h.Sum(nil))
	if !strings.EqualFold(actual, expected) {
		return fmt.Errorf("SHA256 校验不匹配: 期望 %s，实际 %s", expected, actual)
	}
	return nil
}

func ParseSHA256Sums(content []byte, targetName string) string {
	scanner := bufio.NewScanner(bytes.NewReader(content))
	for scanner.Scan() {
		fields := strings.Fields(scanner.Text())
		if len(fields) < 2 {
			continue
		}
		name := strings.TrimPrefix(fields[1], "*")
		if filepath.Base(name) == targetName {
			return fields[0]
		}
	}
	return ""
}

func extractEasyTierBinaries(zipPath, binDir string) error {
	r, err := zip.OpenReader(zipPath)
	if err != nil {
		return fmt.Errorf("打开压缩包失败: %w", err)
	}
	defer r.Close()

	wanted := map[string]bool{
		"easytier-core": false,
		"easytier-cli":  false,
	}
	for _, f := range r.File {
		if f.FileInfo().IsDir() {
			continue
		}
		base := filepath.Base(f.Name)
		if _, ok := wanted[base]; !ok {
			continue
		}
		if err := extractSingleBinary(f, filepath.Join(binDir, base)); err != nil {
			return err
		}
		wanted[base] = true
	}
	for name, ok := range wanted {
		if !ok {
			return fmt.Errorf("压缩包中缺少 %s", name)
		}
	}
	return nil
}

func extractSingleBinary(zf *zip.File, dstPath string) error {
	src, err := zf.Open()
	if err != nil {
		return err
	}
	defer src.Close()

	tmp, err := os.CreateTemp(filepath.Dir(dstPath), ".extract-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()
	if _, err := io.Copy(tmp, src); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Chmod(0o755); err != nil {
		_ = tmp.Close()
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, dstPath); err != nil {
		return err
	}
	cleanup = false
	return nil
}

func applyMirror(rawURL, mirror string) string {
	mirror = strings.TrimSpace(mirror)
	if mirror == "" {
		return rawURL
	}
	if !strings.HasSuffix(mirror, "/") {
		mirror += "/"
	}
	if strings.HasPrefix(rawURL, mirror) {
		return rawURL
	}
	return mirror + rawURL
}

func emit(fn func(string), msg string) {
	if fn != nil {
		fn(msg)
	}
}
