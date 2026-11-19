//go:build windows
// +build windows

package main

import (
	"archive/zip"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"time"
)

type adoptiumAsset struct {
	Binary struct {
		Package struct {
			Link string `json:"link"`
			Name string `json:"name"`
		} `json:"package"`
	} `json:"binary"`
	Version struct {
		Semver string `json:"semver"`
	} `json:"version"`
}

func detectJavaPath(preferred string) string {
	if isJavaExe(preferred) {
		return preferred
	}
	if home := os.Getenv("JAVA_HOME"); home != "" {
		candidate := filepath.Join(home, "bin", "java.exe")
		if isJavaExe(candidate) {
			return candidate
		}
	}
	if path, err := exec.LookPath("java"); err == nil && isJavaExe(path) {
		return path
	}
	globs := []string{
		`C:\Program Files\Eclipse Adoptium\*\bin\java.exe`,
		`C:\Program Files\Java\*\bin\java.exe`,
		`C:\Program Files\Microsoft\jdk-*\bin\java.exe`,
		`C:\Program Files\BellSoft\*\bin\java.exe`,
	}
	for _, pattern := range globs {
		matches, _ := filepath.Glob(pattern)
		for _, match := range matches {
			if isJavaExe(match) {
				return match
			}
		}
	}
	return ""
}

func isJavaExe(path string) bool {
	if strings.TrimSpace(path) == "" {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && !info.IsDir() && strings.EqualFold(filepath.Base(path), "java.exe")
}

// downloadJavaJRE downloads an Eclipse Temurin JRE ZIP from the official
// Adoptium API and extracts it under the user's Pack2Server config directory.
func downloadJavaJRE(major int, progress func(string)) (string, error) {
	if major != 17 && major != 21 {
		return "", fmt.Errorf("只支持 Java 17 或 21")
	}
	configDir, err := os.UserConfigDir()
	if err != nil || configDir == "" {
		return "", fmt.Errorf("无法定位用户配置目录: %w", err)
	}
	root := filepath.Join(configDir, "Pack2Server", "java", fmt.Sprintf("jre-%d", major))
	if found := findJavaExe(root); found != "" {
		return found, nil
	}
	apiURL := fmt.Sprintf("https://api.adoptium.net/v3/assets/latest/%d/hotspot?architecture=x64&image_type=jre&os=windows&vendor=eclipse", major)
	client := &http.Client{Timeout: 30 * time.Minute}
	if progress != nil {
		progress("正在查询 Adoptium Java 下载地址...")
	}
	resp, err := client.Get(apiURL)
	if err != nil {
		return "", fmt.Errorf("查询 Java 下载地址失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("Adoptium API 返回 HTTP %d", resp.StatusCode)
	}
	var assets []adoptiumAsset
	if err := json.NewDecoder(io.LimitReader(resp.Body, 2<<20)).Decode(&assets); err != nil {
		return "", fmt.Errorf("解析 Adoptium 响应失败: %w", err)
	}
	if len(assets) == 0 || assets[0].Binary.Package.Link == "" {
		return "", fmt.Errorf("没有找到适用于 Windows x64 的 Java %d", major)
	}
	link := assets[0].Binary.Package.Link
	if err := os.MkdirAll(filepath.Dir(root), 0o755); err != nil {
		return "", err
	}
	zipPath := filepath.Join(filepath.Dir(root), fmt.Sprintf("jre-%d-download.zip", major))
	if err := downloadJavaArchive(client, link, zipPath, progress); err != nil {
		return "", err
	}
	defer os.Remove(zipPath)
	if progress != nil {
		progress("正在解压 Java...")
	}
	if err := unzipSafely(zipPath, filepath.Dir(root)); err != nil {
		return "", err
	}
	if found := findJavaExe(root); found != "" {
		return found, nil
	}
	// Some archives use jdk-...-jre as a sibling under the parent.
	if found := findJavaExe(filepath.Dir(root)); found != "" {
		return found, nil
	}
	return "", fmt.Errorf("Java 解压完成，但没有找到 bin\\java.exe")
}

func downloadJavaArchive(client *http.Client, url, dest string, progress func(string)) error {
	resp, err := client.Get(url)
	if err != nil {
		return fmt.Errorf("下载 Java 失败: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("下载 Java 返回 HTTP %d", resp.StatusCode)
	}
	tmp := dest + ".part"
	out, err := os.Create(tmp)
	if err != nil {
		return err
	}
	defer func() {
		out.Close()
		os.Remove(tmp)
	}()
	total := resp.ContentLength
	var written int64
	buf := make([]byte, 256*1024)
	for {
		n, readErr := resp.Body.Read(buf)
		if n > 0 {
			if _, err := out.Write(buf[:n]); err != nil {
				return err
			}
			written += int64(n)
			if progress != nil && total > 0 {
				progress(fmt.Sprintf("正在下载 Java：%d%%（%d / %d MB）", written*100/total, written>>20, total>>20))
			}
		}
		if readErr == io.EOF {
			break
		}
		if readErr != nil {
			return readErr
		}
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Rename(tmp, dest)
}

func unzipSafely(zipPath, destRoot string) error {
	archive, err := zip.OpenReader(zipPath)
	if err != nil {
		return err
	}
	defer archive.Close()
	root, err := filepath.Abs(destRoot)
	if err != nil {
		return err
	}
	for _, file := range archive.File {
		name := filepath.Clean(file.Name)
		if name == "." || strings.HasPrefix(name, "..") || filepath.IsAbs(name) {
			return fmt.Errorf("Java 压缩包包含非法路径: %s", file.Name)
		}
		target := filepath.Join(root, name)
		if !strings.HasPrefix(target, root+string(os.PathSeparator)) && target != root {
			return fmt.Errorf("Java 压缩包路径越界: %s", file.Name)
		}
		if file.FileInfo().IsDir() {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		src, err := file.Open()
		if err != nil {
			return err
		}
		dst, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o644)
		if err != nil {
			src.Close()
			return err
		}
		_, copyErr := io.Copy(dst, src)
		closeErr := dst.Close()
		src.Close()
		if copyErr != nil {
			return copyErr
		}
		if closeErr != nil {
			return closeErr
		}
	}
	return nil
}

func findJavaExe(root string) string {
	var found string
	_ = filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil || found != "" {
			return nil
		}
		if !d.IsDir() && strings.EqualFold(filepath.Base(path), "java.exe") {
			found = path
		}
		return nil
	})
	return found
}
