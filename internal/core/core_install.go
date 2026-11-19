package core

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

// CoreInstallResult describes a downloaded/installed server core.
type CoreInstallResult struct {
	Installed    bool
	Loader       string
	Version      string
	InstallerURL string
}

// InstallServerCore downloads and runs the loader's official server installer
// inside targetDir. Java must be available on PATH or supplied in opts.JavaPath.
func InstallServerCore(targetDir string, opts CoreInstallOptions, progress ProgressFunc) (*CoreInstallResult, error) {
	if !opts.Install {
		return &CoreInstallResult{}, nil
	}
	loader := strings.TrimSpace(opts.Loader)
	if loader == "" {
		return nil, errors.New("没有指定服务端加载器")
	}
	if strings.TrimSpace(opts.MinecraftVersion) == "" || strings.TrimSpace(opts.LoaderVersion) == "" {
		return nil, fmt.Errorf("自动安装 %s 核心需要 Minecraft 版本和加载器版本", loader)
	}
	java, err := resolveJava(opts.JavaPath)
	if err != nil {
		return nil, err
	}

	installer := strings.TrimSpace(opts.InstallerPath)
	cleanupInstaller := false
	if installer == "" {
		if !opts.AutoDownload {
			return nil, errors.New("已关闭自动下载，请手动选择服务端安装器")
		}
		url, err := coreInstallerURL(loader, opts.MinecraftVersion, opts.LoaderVersion)
		if err != nil {
			return nil, err
		}
		installer = filepath.Join(targetDir, ".pack2server-core-installer.jar")
		if progress != nil {
			progress(Progress{Stage: "下载服务端核心", Done: 0, Total: 1, Message: url})
		}
		if err := downloadOne(url, installer); err != nil {
			return nil, fmt.Errorf("下载 %s 安装器失败: %w\n\n请在 Pack2Server「设置 → 常规 → HTTP 代理」填写可用代理（例如 http://127.0.0.1:7890），保存后重启再试；也可以打开下载页手动下载安装器，在向导中选择本地文件。\n下载地址：%s", loader, err, url)
		}
		cleanupInstaller = true
	} else {
		if _, err := os.Stat(installer); err != nil {
			return nil, fmt.Errorf("找不到核心安装器: %w", err)
		}
	}
	if cleanupInstaller {
		defer os.Remove(installer)
	}

	if progress != nil {
		progress(Progress{Stage: "安装服务端核心", Done: 0, Total: 1, Message: loader + " " + opts.LoaderVersion})
	}
	args := []string{"-jar", installer}
	if strings.EqualFold(loader, "Fabric") {
		args = append(args, "server", "-mcversion", opts.MinecraftVersion, "-loader", opts.LoaderVersion, "-downloadMinecraft")
	} else {
		args = append(args, "--installServer")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Minute)
	defer cancel()
	cmd := exec.CommandContext(ctx, java, args...)
	cmd.Dir = targetDir
	output, err := cmd.CombinedOutput()
	if err != nil {
		if ctx.Err() == context.DeadlineExceeded {
			return nil, fmt.Errorf("服务端核心安装超时（30 分钟）")
		}
		return nil, fmt.Errorf("服务端核心安装失败: %w\n%s", err, tailText(string(output), 4000))
	}
	if progress != nil {
		progress(Progress{Stage: "安装服务端核心", Done: 1, Total: 1, Message: "完成"})
	}
	return &CoreInstallResult{Installed: true, Loader: loader, Version: opts.LoaderVersion}, nil
}

func resolveJava(javaPath string) (string, error) {
	if strings.TrimSpace(javaPath) != "" {
		if info, err := os.Stat(javaPath); err == nil && !info.IsDir() {
			return javaPath, nil
		}
		return "", fmt.Errorf("指定的 Java 路径不存在: %s", javaPath)
	}
	java, err := exec.LookPath("java")
	if err != nil {
		return "", errors.New("未找到 Java。请先安装 Java 17/21，或填写 java.exe 的完整路径")
	}
	return java, nil
}

func coreInstallerURL(loader, mcVersion, loaderVersion string) (string, error) {
	switch strings.ToLower(strings.TrimSpace(loader)) {
	case "forge":
		return fmt.Sprintf("https://maven.minecraftforge.net/net/minecraftforge/forge/%s-%s/forge-%s-%s-installer.jar", mcVersion, loaderVersion, mcVersion, loaderVersion), nil
	case "neoforge":
		if mcVersion == "1.20.1" {
			return fmt.Sprintf("https://maven.neoforged.net/releases/net/neoforged/forge/%s-%s/forge-%s-%s-installer.jar", mcVersion, loaderVersion, mcVersion, loaderVersion), nil
		}
		return fmt.Sprintf("https://maven.neoforged.net/releases/net/neoforged/neoforge/%s/neoforge-%s-installer.jar", loaderVersion, loaderVersion), nil
	case "fabric":
		installerVersion, err := latestFabricInstallerVersion()
		if err != nil {
			return "", err
		}
		return fmt.Sprintf("https://maven.fabricmc.net/net/fabricmc/fabric-installer/%s/fabric-installer-%s.jar", installerVersion, installerVersion), nil
	case "quilt":
		return "", errors.New("Quilt 自动安装暂未支持，请手动选择 Quilt 服务端启动器")
	default:
		return "", fmt.Errorf("暂不支持自动安装 %s 服务端核心", loader)
	}
}

func latestFabricInstallerVersion() (string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, "https://meta.fabricmc.net/v2/versions/installer", nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "Pack2Server/"+Version)
	resp, err := httpClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("Fabric 安装器版本查询失败: HTTP %d", resp.StatusCode)
	}
	var list []struct {
		Version string `json:"version"`
		Stable  bool   `json:"stable"`
	}
	if err := json.NewDecoder(io.LimitReader(resp.Body, 1<<20)).Decode(&list); err != nil {
		return "", err
	}
	for _, item := range list {
		if item.Stable && item.Version != "" {
			return item.Version, nil
		}
	}
	if len(list) > 0 && list[0].Version != "" {
		return list[0].Version, nil
	}
	return "", errors.New("没有找到 Fabric 安装器版本")
}

func tailText(text string, max int) string {
	text = strings.TrimSpace(text)
	if len(text) <= max {
		return text
	}
	return text[len(text)-max:]
}

// CoreInstallerURL returns the official installer URL for the selected loader.
func CoreInstallerURL(loader, mcVersion, loaderVersion string) (string, error) {
	return coreInstallerURL(loader, mcVersion, loaderVersion)
}
