package core

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"
)

type mrpackIndex struct {
	FormatVersion int    `json:"formatVersion"`
	Name          string `json:"name"`
	VersionID     string `json:"versionId"`
	Files         []struct {
		Path      string            `json:"path"`
		Hashes    map[string]string `json:"hashes"`
		Env       map[string]string `json:"env"`
		Downloads []string          `json:"downloads"`
	} `json:"files"`
	Dependencies map[string]string `json:"dependencies"`
}

func (p *Pack) loadModrinth(root string, opts ScanOptions) error {
	data, err := os.ReadFile(filepath.Join(root, "modrinth.index.json"))
	if err != nil {
		return err
	}
	var index mrpackIndex
	if err := json.Unmarshal(data, &index); err != nil {
		return fmt.Errorf("modrinth.index.json 解析失败: %w", err)
	}
	if opts.Online == false && len(index.Files) > 0 {
		return fmt.Errorf("Modrinth .mrpack 需要联网下载 Mod 文件；请勾选“联网识别”后重试")
	}
	p.MinecraftVersion = index.Dependencies["minecraft"]
	for key, value := range index.Dependencies {
		switch key {
		case "forge":
			p.Loader, p.LoaderVersion = "Forge", value
		case "neoforge":
			p.Loader, p.LoaderVersion = "NeoForge", value
		case "fabric-loader":
			p.Loader, p.LoaderVersion = "Fabric", value
		case "quilt-loader":
			p.Loader, p.LoaderVersion = "Quilt", value
		}
	}
	if err := p.addLayer(filepath.Join(root, "overrides"), "", nil); err != nil {
		return err
	}
	if err := p.addLayer(filepath.Join(root, "server-overrides"), "", nil); err != nil {
		return err
	}

	downloadRoot := filepath.Join(root, "__pack2server_downloads")
	if len(index.Files) > 0 {
		if err := os.MkdirAll(downloadRoot, 0o755); err != nil {
			return err
		}
	}
	for i, file := range index.Files {
		rel, err := normalizeRelPath(file.Path)
		if err != nil {
			return fmt.Errorf("Modrinth 文件路径非法 %q: %w", file.Path, err)
		}
		serverEnv := strings.ToLower(file.Env["server"])
		if opts.Progress != nil {
			opts.Progress(Progress{Stage: "下载整合包文件", Done: i, Total: len(index.Files), Message: rel})
		}
		if serverEnv == "unsupported" {
			if isPackModPath(rel) {
				name := strings.TrimSuffix(filepath.Base(rel), filepath.Ext(rel))
				p.Mods = append(p.Mods, &Mod{
					Key:        rel,
					RelPath:    rel,
					FileName:   filepath.Base(rel),
					Name:       name,
					Side:       SideClient,
					Reason:     "Modrinth 清单标记 server=unsupported，已自动排除",
					Evidence:   "modrinth.index.json",
					AutoRemove: true,
					Removable:  true,
				})
			}
			continue
		}
		if len(file.Downloads) == 0 {
			return fmt.Errorf("Modrinth 文件 %s 没有下载地址", rel)
		}
		dest, err := safeJoin(downloadRoot, rel)
		if err != nil {
			return err
		}
		if err := downloadModrinthFile(file.Downloads, dest, file.Hashes["sha1"]); err != nil {
			return fmt.Errorf("下载 %s 失败: %w", rel, err)
		}
		info, err := os.Stat(dest)
		if err != nil {
			return err
		}
		p.putEntry(&FileEntry{Rel: rel, Abs: dest, Mode: info.Mode(), Size: info.Size()})
	}
	if opts.Progress != nil {
		opts.Progress(Progress{Stage: "下载整合包文件", Done: len(index.Files), Total: len(index.Files), Message: "完成"})
	}
	return nil
}

var downloadHTTPClient = &http.Client{
	Timeout: 5 * time.Minute,
	CheckRedirect: func(req *http.Request, via []*http.Request) error {
		if len(via) >= 5 {
			return fmt.Errorf("下载重定向次数过多")
		}
		if !strings.HasPrefix(strings.ToLower(req.URL.Scheme), "https") {
			return fmt.Errorf("下载重定向必须使用 HTTPS")
		}
		return nil
	},
}

func downloadModrinthFile(urls []string, dest, expectedSHA1 string) error {
	if strings.TrimSpace(expectedSHA1) == "" {
		return fmt.Errorf("Modrinth 文件缺少 SHA1 校验值")
	}
	var lastErr error
	for _, rawURL := range urls {
		if !strings.HasPrefix(strings.ToLower(rawURL), "https://") {
			lastErr = fmt.Errorf("仅允许 HTTPS 下载地址")
			continue
		}
		if err := downloadOne(rawURL, dest); err == nil {
			if expectedSHA1 != "" {
				actual, _, err := fileSHA1(dest)
				if err != nil {
					return err
				}
				if !strings.EqualFold(actual, expectedSHA1) {
					_ = os.Remove(dest)
					lastErr = fmt.Errorf("SHA1 校验失败（期望 %s，实际 %s）", expectedSHA1, actual)
					continue
				}
			}
			return nil
		} else {
			lastErr = err
		}
	}
	if lastErr == nil {
		lastErr = fmt.Errorf("没有可用的 HTTPS 下载地址")
	}
	return lastErr
}

func downloadOne(rawURL, dest string) error {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Minute)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return err
	}
	req.Header.Set("User-Agent", "Pack2Server/"+Version+" (Minecraft modpack converter)")
	resp, err := downloadHTTPClient.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("HTTP %d", resp.StatusCode)
	}
	if resp.ContentLength > 0 && resp.ContentLength > 8<<30 {
		return fmt.Errorf("文件超过 8 GiB 大小上限")
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	tmp := dest + ".part"
	f, err := os.OpenFile(tmp, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	const maxDownload = int64(8 << 30)
	written, copyErr := io.Copy(f, io.LimitReader(resp.Body, maxDownload+1))
	if copyErr == nil && written > maxDownload {
		copyErr = fmt.Errorf("文件超过 8 GiB 大小上限")
	}
	closeErr := f.Close()
	if copyErr != nil {
		_ = os.Remove(tmp)
		return copyErr
	}
	if closeErr != nil {
		_ = os.Remove(tmp)
		return closeErr
	}
	return os.Rename(tmp, dest)
}
