package core

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"sort"
	"strings"
	"time"
)

const modrinthAPI = "https://api.modrinth.com/v2"

var httpClient = &http.Client{Timeout: 30 * time.Second}

type modrinthVersion struct {
	ProjectID     string `json:"project_id"`
	VersionNumber string `json:"version_number"`
	Name          string `json:"name"`
}

type modrinthProject struct {
	ID         string `json:"id"`
	Slug       string `json:"slug"`
	Title      string `json:"title"`
	ServerSide string `json:"server_side"`
	ClientSide string `json:"client_side"`
}

// enrichWithModrinth updates mods with authoritative project side data. It is
// best-effort and deliberately does not return an error: a network failure
// must not make an offline conversion impossible.
func enrichWithModrinth(mods []*Mod, progress ProgressFunc) []string {
	var warnings []string
	hashToMods := make(map[string][]*Mod)
	for _, m := range mods {
		if m.AbsPath == "" {
			continue
		}
		hash, size, err := fileSHA1(m.AbsPath)
		if err != nil {
			continue
		}
		m.SHA1 = strings.ToLower(hash)
		m.Size = size
		hashToMods[m.SHA1] = append(hashToMods[m.SHA1], m)
	}
	if len(hashToMods) == 0 {
		return warnings
	}

	hashes := make([]string, 0, len(hashToMods))
	for hash := range hashToMods {
		hashes = append(hashes, hash)
	}
	sort.Strings(hashes)

	versionByHash := make(map[string]modrinthVersion)
	for start := 0; start < len(hashes); start += 100 {
		end := start + 100
		if end > len(hashes) {
			end = len(hashes)
		}
		if progress != nil {
			progress(Progress{Stage: "联网识别", Done: start, Total: len(hashes), Message: "查询 Modrinth 文件指纹"})
		}
		batch := hashes[start:end]
		body, _ := json.Marshal(map[string]any{"hashes": batch, "algorithm": "sha1"})
		respBody, status, err := doModrinthRequest(http.MethodPost, modrinthAPI+"/version_files", body)
		if err != nil {
			warnings = append(warnings, "Modrinth 联网识别失败，已使用本地规则: "+err.Error())
			break
		}
		if status != http.StatusOK {
			warnings = append(warnings, fmt.Sprintf("Modrinth 联网识别返回 HTTP %d，已使用本地规则", status))
			break
		}
		var found map[string]modrinthVersion
		if err := json.Unmarshal(respBody, &found); err != nil {
			warnings = append(warnings, "Modrinth 返回数据无法解析，已使用本地规则")
			break
		}
		for hash, version := range found {
			versionByHash[strings.ToLower(hash)] = version
		}
	}

	projectIDs := make(map[string]bool)
	for _, version := range versionByHash {
		if version.ProjectID != "" {
			projectIDs[version.ProjectID] = true
		}
	}
	idList := make([]string, 0, len(projectIDs))
	for id := range projectIDs {
		idList = append(idList, id)
	}
	sort.Strings(idList)

	projects := make(map[string]modrinthProject)
	for start := 0; start < len(idList); start += 50 {
		end := start + 50
		if end > len(idList) {
			end = len(idList)
		}
		idsJSON, _ := json.Marshal(idList[start:end])
		endpoint := modrinthAPI + "/projects?ids=" + url.QueryEscape(string(idsJSON))
		respBody, status, err := doModrinthRequest(http.MethodGet, endpoint, nil)
		if err != nil {
			warnings = append(warnings, "Modrinth 项目信息查询失败，已使用本地规则: "+err.Error())
			break
		}
		if status != http.StatusOK {
			warnings = append(warnings, fmt.Sprintf("Modrinth 项目信息返回 HTTP %d，已使用本地规则", status))
			break
		}
		var list []modrinthProject
		if err := json.Unmarshal(respBody, &list); err != nil {
			warnings = append(warnings, "Modrinth 项目信息无法解析，已使用本地规则")
			break
		}
		for _, project := range list {
			projects[project.ID] = project
		}
	}

	for hash, modsForHash := range hashToMods {
		version, ok := versionByHash[hash]
		if !ok {
			continue
		}
		project, ok := projects[version.ProjectID]
		if !ok {
			continue
		}
		for _, m := range modsForHash {
			serverSide := strings.ToLower(project.ServerSide)
			if serverSide == "required" {
				if m.Side == SideClient {
					warnings = append(warnings, fmt.Sprintf("%s 本地规则判定为客户端 Mod，但 Modrinth 标记服务端必需，已改为保留", m.FileName))
				}
				m.Side = SideServer
				m.ServerRequired = true
				m.Removable = false
				m.AutoRemove = false
				m.Reason = "Modrinth 项目标记服务端必需 (server_side=required)"
				m.Evidence = "Modrinth"
			} else if m.Side == SideUnknown {
				switch serverSide {
				case "unsupported":
					m.Side = SideClient
					m.AutoRemove = true
					m.Reason = "Modrinth 项目标记服务端不兼容 (server_side=unsupported)"
					m.Evidence = "Modrinth"
					m.Risky = true
				case "optional":
					m.Side = SideBoth
					m.Reason = "Modrinth 项目标记服务端可选 (server_side=optional)"
					m.Evidence = "Modrinth"
				}
			}
			if m.Name == "" || strings.EqualFold(m.Name, strings.TrimSuffix(m.FileName, ".jar")) {
				m.Name = firstNonEmpty(project.Title, m.Name)
			}
			if m.Version == "" && version.VersionNumber != "" {
				m.Version = version.VersionNumber
			}
		}
	}
	if progress != nil {
		progress(Progress{Stage: "联网识别", Done: len(hashes), Total: len(hashes), Message: "完成"})
	}
	return warnings
}

func doModrinthRequest(method, endpoint string, body []byte) ([]byte, int, error) {
	for attempt := 0; attempt < 2; attempt++ {
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		var reader io.Reader
		if body != nil {
			reader = bytes.NewReader(body)
		}
		req, err := http.NewRequestWithContext(ctx, method, endpoint, reader)
		if err != nil {
			cancel()
			return nil, 0, err
		}
		req.Header.Set("User-Agent", "Pack2Server/"+Version+" (Minecraft modpack converter)")
		req.Header.Set("Accept", "application/json")
		if body != nil {
			req.Header.Set("Content-Type", "application/json")
		}
		resp, err := httpClient.Do(req)
		if err != nil {
			cancel()
			return nil, 0, err
		}
		data, readErr := io.ReadAll(io.LimitReader(resp.Body, 16<<20))
		_ = resp.Body.Close()
		cancel()
		if readErr != nil {
			return nil, resp.StatusCode, readErr
		}
		if resp.StatusCode == http.StatusTooManyRequests && attempt == 0 {
			time.Sleep(1500 * time.Millisecond)
			continue
		}
		return data, resp.StatusCode, nil
	}
	return nil, 0, fmt.Errorf("Modrinth 请求被限流")
}
