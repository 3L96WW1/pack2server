package core

import (
	"archive/zip"
	"bufio"
	"bytes"
	"crypto/sha1"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/BurntSushi/toml"
)

type inspectResult struct {
	Name         string
	ModID        string
	Version      string
	Loader       string
	Side         Side
	Reason       string
	Evidence     string
	Warnings     []string
	Dependencies []string
}

type fabricMetadata struct {
	ID          string            `json:"id"`
	Name        string            `json:"name"`
	Version     string            `json:"version"`
	Environment string            `json:"environment"`
	Depends     map[string]string `json:"depends"`
}

type quiltMetadata struct {
	QuiltLoader struct {
		ID      string `json:"id"`
		Version string `json:"version"`
	} `json:"quilt_loader"`
	Minecraft struct {
		Environment string `json:"environment"`
	} `json:"minecraft"`
	Metadata struct {
		Name    string `json:"name"`
		Version string `json:"version"`
	} `json:"metadata"`
}

type forgeModsTOML struct {
	Mods []struct {
		ModID       string `toml:"modId"`
		DisplayName string `toml:"displayName"`
		Version     string `toml:"version"`
		DisplayTest string `toml:"displayTest"`
	} `toml:"mods"`
}

type mcmodInfoEntry struct {
	ModID          string `json:"modid"`
	Name           string `json:"name"`
	Version        string `json:"version"`
	ClientSideOnly bool   `json:"clientSideOnly"`
	ServerSideOnly bool   `json:"serverSideOnly"`
}

func inspectModJar(path string) (inspectResult, error) {
	zr, err := zip.OpenReader(path)
	if err != nil {
		return inspectResult{}, err
	}
	defer zr.Close()

	files := zr.File
	res := inspectResult{Side: SideUnknown}
	var clientEvidence, serverEvidence, bothEvidence []string
	var mcmodPartial bool

	if data, ok := readZipEntryFromReaders(files, "fabric.mod.json"); ok {
		var meta fabricMetadata
		if err := json.Unmarshal(data, &meta); err == nil {
			res.Loader = "Fabric"
			fillIdentity(&res, meta.Name, meta.ID, meta.Version)
			res.Dependencies = appendDependencies(res.Dependencies, meta.Depends)
			switch strings.ToLower(strings.TrimSpace(meta.Environment)) {
			case "client":
				clientEvidence = append(clientEvidence, "fabric.mod.json: environment=client")
				res.Evidence = "fabric.mod.json"
			case "server":
				serverEvidence = append(serverEvidence, "fabric.mod.json: environment=server")
				res.Evidence = "fabric.mod.json"
			case "*", "":
				bothEvidence = append(bothEvidence, "fabric.mod.json: environment=*")
				if res.Evidence == "" {
					res.Evidence = "fabric.mod.json"
				}
			default:
				bothEvidence = append(bothEvidence, "fabric.mod.json: environment="+meta.Environment)
			}
		} else {
			res.Warnings = append(res.Warnings, "fabric.mod.json 解析失败")
		}
	}

	if data, ok := readZipEntryFromReaders(files, "quilt.mod.json"); ok {
		var meta quiltMetadata
		if err := json.Unmarshal(data, &meta); err == nil {
			if res.Loader == "" {
				res.Loader = "Quilt"
			}
			res.ModID = firstNonEmpty(res.ModID, meta.QuiltLoader.ID)
			res.Version = firstNonEmpty(res.Version, meta.Metadata.Version, meta.QuiltLoader.Version)
			res.Name = firstNonEmpty(res.Name, meta.Metadata.Name)
			switch strings.ToLower(strings.TrimSpace(meta.Minecraft.Environment)) {
			case "client":
				clientEvidence = append(clientEvidence, "quilt.mod.json: environment=client")
				if res.Evidence == "" {
					res.Evidence = "quilt.mod.json"
				}
			case "dedicated_server", "server":
				serverEvidence = append(serverEvidence, "quilt.mod.json: environment=dedicated_server")
				if res.Evidence == "" {
					res.Evidence = "quilt.mod.json"
				}
			case "*", "":
				bothEvidence = append(bothEvidence, "quilt.mod.json: environment=*")
			}
		} else {
			res.Warnings = append(res.Warnings, "quilt.mod.json 解析失败")
		}
	}

	for _, tomlName := range []string{"META-INF/neoforge.mods.toml", "META-INF/mods.toml"} {
		if data, ok := readZipEntryFromReaders(files, tomlName); ok {
			var meta forgeModsTOML
			if err := toml.Unmarshal(data, &meta); err == nil {
				if strings.Contains(strings.ToLower(tomlName), "neoforge") {
					res.Loader = firstNonEmpty(res.Loader, "NeoForge")
				} else {
					res.Loader = firstNonEmpty(res.Loader, "Forge")
				}
				if len(meta.Mods) > 0 {
					m := meta.Mods[0]
					fillIdentity(&res, m.DisplayName, m.ModID, strings.ReplaceAll(m.Version, "${file.jarVersion}", ""))
					if res.Evidence == "" {
						res.Evidence = filepath.Base(tomlName)
					}
				}
				res.Dependencies = append(res.Dependencies, parseForgeDependencies(data)...)
			} else {
				res.Warnings = append(res.Warnings, filepath.Base(tomlName)+" 解析失败")
			}
		}
	}

	if data, ok := readZipEntryFromReaders(files, "mcmod.info"); ok {
		entries, err := parseMcmodInfo(data)
		if err == nil && len(entries) > 0 {
			if res.Loader == "" {
				res.Loader = "Forge"
			}
			clientCount, serverCount := 0, 0
			for _, e := range entries {
				fillIdentity(&res, e.Name, e.ModID, e.Version)
				if e.ServerSideOnly {
					serverCount++
				}
				if e.ClientSideOnly {
					clientCount++
				}
			}
			res.Evidence = "mcmod.info"
			switch {
			case serverCount > 0:
				serverEvidence = append(serverEvidence, "mcmod.info: 包含 serverSideOnly=true 的模块")
			case clientCount > 0 && clientCount == len(entries):
				clientEvidence = append(clientEvidence, "mcmod.info: 所有模块 clientSideOnly=true")
			case clientCount > 0:
				mcmodPartial = true
			}
		} else if err != nil {
			res.Warnings = append(res.Warnings, "mcmod.info 解析失败")
		}
	}

	if res.Name == "" || res.Version == "" || res.ModID == "" {
		if data, ok := readZipEntryFromReaders(files, "META-INF/MANIFEST.MF"); ok {
			manifest := parseManifest(data)
			res.Name = firstNonEmpty(res.Name, manifest["Implementation-Title"])
			res.Version = firstNonEmpty(res.Version, manifest["Implementation-Version"])
			res.ModID = firstNonEmpty(res.ModID, manifest["Mod-ID"], manifest["ModId"])
		}
	}
	if res.Version == "" || strings.Contains(res.Version, "${") {
		res.Version = ""
	}

	switch {
	case len(clientEvidence) > 0 && len(serverEvidence) == 0:
		res.Side = SideClient
		res.Reason = strings.Join(clientEvidence, "；")
	case len(serverEvidence) > 0 && len(clientEvidence) == 0:
		res.Side = SideServer
		res.Reason = strings.Join(serverEvidence, "；")
	case len(clientEvidence) > 0 && len(serverEvidence) > 0:
		res.Side = SideUnknown
		res.Reason = "元数据同时声明客户端与服务端，需人工确认"
		res.Evidence = "冲突"
	case len(bothEvidence) > 0:
		res.Side = SideBoth
		res.Reason = "元数据声明双端兼容"
	default:
		res.Side = SideUnknown
	}
	if mcmodPartial && len(clientEvidence) == 0 && len(serverEvidence) == 0 {
		res.Side = SideUnknown
		res.Reason = "mcmod.info 只有部分模块声明仅客户端，需人工确认"
		res.Evidence = "mcmod.info"
	}
	return res, nil
}

func parseMcmodInfo(data []byte) ([]mcmodInfoEntry, error) {
	data = bytes.TrimSpace(data)
	if len(data) == 0 {
		return nil, nil
	}
	var entries []mcmodInfoEntry
	if err := json.Unmarshal(data, &entries); err == nil {
		return entries, nil
	}
	var wrapper struct {
		ModList []mcmodInfoEntry `json:"modList"`
	}
	if err := json.Unmarshal(data, &wrapper); err != nil {
		return nil, err
	}
	return wrapper.ModList, nil
}

func fillIdentity(res *inspectResult, name, id, version string) {
	res.Name = firstNonEmpty(res.Name, strings.TrimSpace(name))
	res.ModID = firstNonEmpty(res.ModID, strings.TrimSpace(id))
	res.Version = firstNonEmpty(res.Version, strings.TrimSpace(version))
}

func firstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func parseManifest(data []byte) map[string]string {
	out := make(map[string]string)
	scanner := bufio.NewScanner(bytes.NewReader(data))
	var current string
	for scanner.Scan() {
		line := strings.TrimRight(scanner.Text(), "\r")
		if strings.HasPrefix(line, " ") && current != "" {
			out[current] += strings.TrimPrefix(line, " ")
			continue
		}
		i := strings.IndexByte(line, ':')
		if i < 0 {
			continue
		}
		current = strings.TrimSpace(line[:i])
		out[current] = strings.TrimSpace(line[i+1:])
	}
	return out
}

func fileSHA1(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha1.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return fmt.Sprintf("%x", h.Sum(nil)), n, nil
}

func appendDependencies(dst []string, depends map[string]string) []string {
	skip := map[string]bool{
		"minecraft": true, "java": true, "fabricloader": true,
		"forge": true, "neoforge": true, "quilt_loader": true,
	}
	for id := range depends {
		id = strings.TrimSpace(id)
		if id == "" || skip[strings.ToLower(id)] {
			continue
		}
		dst = append(dst, id)
	}
	sort.Strings(dst)
	return dst
}

func parseForgeDependencies(data []byte) []string {
	var root map[string]any
	if err := toml.Unmarshal(data, &root); err != nil {
		return nil
	}
	raw, ok := root["dependencies"].(map[string]any)
	if !ok {
		return nil
	}
	var out []string
	for _, value := range raw {
		entries, ok := value.([]map[string]any)
		if !ok {
			if generic, ok := value.([]any); ok {
				for _, item := range generic {
					if m, ok := item.(map[string]any); ok {
						entries = append(entries, m)
					}
				}
			}
		}
		for _, entry := range entries {
			mandatory := true
			if v, ok := entry["mandatory"].(bool); ok {
				mandatory = v
			}
			if typ, _ := entry["type"].(string); strings.EqualFold(typ, "optional") {
				mandatory = false
			}
			if !mandatory {
				continue
			}
			id, _ := entry["modId"].(string)
			id = strings.TrimSpace(id)
			if id != "" {
				out = append(out, id)
			}
		}
	}
	sort.Strings(out)
	return dedupeStrings(out)
}
