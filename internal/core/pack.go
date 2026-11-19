package core

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"
)

// OpenPack opens a client pack from a folder or zip archive and analyzes it.
func OpenPack(input string, opts ScanOptions) (*Pack, error) {
	if strings.TrimSpace(input) == "" {
		return nil, errors.New("请选择整合包文件或文件夹")
	}
	abs, err := filepath.Abs(input)
	if err != nil {
		return nil, err
	}
	st, err := os.Stat(abs)
	if err != nil {
		return nil, fmt.Errorf("无法读取整合包: %w", err)
	}

	p := &Pack{Input: abs, Entries: make(map[string]*FileEntry)}
	root := abs
	if !st.IsDir() {
		if !isZipLike(abs) {
			return nil, errors.New("仅支持 ZIP / mrpack 整合包，或直接选择已解压的整合包文件夹")
		}
		temp, err := newWorkDir("pack2server-pack-*")
		if err != nil {
			return nil, err
		}
		p.tempDir = temp
		if _, err := ExtractZip(abs, temp, opts.Progress); err != nil {
			_ = removeTempDir(temp)
			return nil, err
		}
		root = temp
	}

	root = descendSingleWrapper(root)
	if st2, err := os.Stat(filepath.Join(root, ".minecraft")); err == nil && st2.IsDir() {
		p.Kind = KindMultiMC
	}
	if _, err := os.Stat(filepath.Join(root, "modrinth.index.json")); err == nil {
		p.Kind = KindModrinth
	} else if _, err := os.Stat(filepath.Join(root, "manifest.json")); err == nil {
		p.Kind = KindCurseForge
	} else if _, err := os.Stat(filepath.Join(root, "mmc-pack.json")); err == nil {
		p.Kind = KindMultiMC
	} else if _, err := os.Stat(filepath.Join(root, "instance.cfg")); err == nil {
		p.Kind = KindMultiMC
	} else if p.Kind == "" {
		p.Kind = KindGeneric
	}
	p.Root = root

	switch p.Kind {
	case KindCurseForge:
		if err := p.loadCurseForge(root, opts); err != nil {
			p.Close()
			return nil, err
		}
	case KindModrinth:
		if err := p.loadModrinth(root, opts); err != nil {
			p.Close()
			return nil, err
		}
	case KindMultiMC:
		contentRoot := filepath.Join(root, ".minecraft")
		if _, err := os.Stat(contentRoot); err != nil {
			contentRoot = root
		}
		if err := p.addTree(contentRoot, ""); err != nil {
			p.Close()
			return nil, err
		}
		p.readMultiMCMetadata(root)
	default:
		if err := p.addTree(root, ""); err != nil {
			p.Close()
			return nil, err
		}
	}
	if len(p.Entries) == 0 {
		p.Close()
		return nil, errors.New("整合包内容为空，或目录结构无法识别")
	}

	p.readGenericMetadata()
	p.scanPackMods(opts)
	p.inferLoaderFromMods()
	if len(p.Mods) == 0 {
		p.Warnings = append(p.Warnings, "没有在 mods 目录中找到 .jar 文件；如果这是单独的 mods 文件夹，请使用“Mod 清理”模式。")
	}
	return p, nil
}

func isZipLike(path string) bool {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".zip", ".mrpack":
		return true
	default:
		return false
	}
}

func descendSingleWrapper(root string) string {
	current := root
	for depth := 0; depth < 4; depth++ {
		if hasPackMarker(current) {
			return current
		}
		entries, err := os.ReadDir(current)
		if err != nil {
			return current
		}
		var dirs []os.DirEntry
		for _, e := range entries {
			if e.IsDir() && !strings.HasPrefix(e.Name(), "__MACOSX") && e.Name() != ".git" {
				dirs = append(dirs, e)
			}
		}
		if len(dirs) != 1 {
			return current
		}
		current = filepath.Join(current, dirs[0].Name())
	}
	return current
}

func hasPackMarker(dir string) bool {
	for _, name := range []string{"manifest.json", "modrinth.index.json", "mmc-pack.json", "instance.cfg", "mods", "config", "options.txt", ".minecraft"} {
		if _, err := os.Stat(filepath.Join(dir, name)); err == nil {
			return true
		}
	}
	return false
}

func (p *Pack) addTree(root, prefix string) error {
	if _, err := os.Stat(root); err != nil {
		return nil
	}
	return filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if shouldSkipArchivePath(rel) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		key := strings.TrimPrefix(prefix+rel, "/")
		p.putEntry(&FileEntry{Rel: key, Abs: path, Mode: info.Mode(), Size: info.Size()})
		return nil
	})
}

func (p *Pack) addLayer(root, prefix string, skipTop map[string]bool) error {
	if _, err := os.Stat(root); err != nil {
		return nil
	}
	return filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, path)
		if err != nil {
			return err
		}
		if rel == "." {
			return nil
		}
		relSlash := filepath.ToSlash(rel)
		top := strings.SplitN(relSlash, "/", 2)[0]
		if skipTop[top] && !strings.Contains(relSlash, "/") {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if shouldSkipArchivePath(relSlash) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if d.IsDir() {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		key := strings.TrimPrefix(prefix+relSlash, "/")
		p.putEntry(&FileEntry{Rel: key, Abs: path, Mode: info.Mode(), Size: info.Size()})
		return nil
	})
}

func pathKeyEqual(a, b string) bool {
	if runtime.GOOS == "windows" {
		return strings.EqualFold(a, b)
	}
	return a == b
}

func pathLookupKey(rel string) string {
	if runtime.GOOS == "windows" {
		return strings.ToLower(rel)
	}
	return rel
}

func (p *Pack) putEntry(entry *FileEntry) {
	if entry == nil {
		return
	}
	for key := range p.Entries {
		if pathKeyEqual(key, entry.Rel) {
			delete(p.Entries, key)
			break
		}
	}
	p.Entries[entry.Rel] = entry
}

type curseForgeManifest struct {
	Minecraft struct {
		Version    string `json:"version"`
		ModLoaders []struct {
			ID      string `json:"id"`
			Primary bool   `json:"primary"`
		} `json:"modLoaders"`
	} `json:"minecraft"`
	Name    string `json:"name"`
	Version string `json:"version"`
}

func (p *Pack) loadCurseForge(root string, opts ScanOptions) error {
	data, err := os.ReadFile(filepath.Join(root, "manifest.json"))
	if err == nil {
		var manifest curseForgeManifest
		if err := json.Unmarshal(data, &manifest); err == nil {
			p.MinecraftVersion = manifest.Minecraft.Version
			for _, loader := range manifest.Minecraft.ModLoaders {
				if loader.Primary || p.Loader == "" {
					if name, version, ok := parseLoaderID(loader.ID); ok {
						p.Loader, p.LoaderVersion = name, version
					}
				}
			}
		} else {
			p.Warnings = append(p.Warnings, "manifest.json 解析失败，已按目录结构继续")
		}
	}
	skip := map[string]bool{
		"manifest.json": true, "modlist.html": true,
		"overrides": true, "client-overrides": true, "server-overrides": true,
	}
	if err := p.addLayer(root, "", skip); err != nil {
		return err
	}
	overrides := filepath.Join(root, "overrides")
	if _, err := os.Stat(overrides); err == nil {
		if err := p.addLayer(overrides, "", nil); err != nil {
			return err
		}
	} else {
		p.Warnings = append(p.Warnings, "CurseForge 包中没有 overrides 目录")
	}
	if _, err := os.Stat(filepath.Join(root, "server-overrides")); err == nil {
		if err := p.addLayer(filepath.Join(root, "server-overrides"), "", nil); err != nil {
			return err
		}
	}
	return nil
}

func parseLoaderID(id string) (string, string, bool) {
	lower := strings.ToLower(strings.TrimSpace(id))
	prefixes := []struct {
		prefix string
		name   string
	}{
		{"neoforge-", "NeoForge"},
		{"forge-", "Forge"},
		{"fabric-", "Fabric"},
		{"quilt-", "Quilt"},
	}
	for _, item := range prefixes {
		if strings.HasPrefix(lower, item.prefix) {
			return item.name, strings.TrimSpace(id[len(item.prefix):]), true
		}
	}
	return "", "", false
}

func (p *Pack) readMultiMCMetadata(root string) {
	data, err := os.ReadFile(filepath.Join(root, "mmc-pack.json"))
	if err != nil {
		return
	}
	var mmc struct {
		Components []struct {
			UID     string `json:"uid"`
			Version string `json:"version"`
		} `json:"components"`
	}
	if json.Unmarshal(data, &mmc) != nil {
		return
	}
	for _, c := range mmc.Components {
		switch strings.ToLower(c.UID) {
		case "net.minecraft":
			p.MinecraftVersion = c.Version
		case "net.minecraftforge":
			p.Loader, p.LoaderVersion = "Forge", c.Version
		case "net.neoforged":
			p.Loader, p.LoaderVersion = "NeoForge", c.Version
		case "net.fabricmc.fabric-loader":
			p.Loader, p.LoaderVersion = "Fabric", c.Version
		case "org.quiltmc.quilt-loader":
			p.Loader, p.LoaderVersion = "Quilt", c.Version
		}
	}
}

func (p *Pack) inferLoaderFromMods() {
	if p.Loader != "" {
		return
	}
	counts := make(map[string]int)
	for _, m := range p.Mods {
		if m.Loader != "" {
			counts[m.Loader]++
		}
	}
	best := ""
	bestCount := 0
	for name, count := range counts {
		if count > bestCount {
			best, bestCount = name, count
		}
	}
	if best != "" {
		p.Loader = best
	}
}

func (p *Pack) readGenericMetadata() {
	// Some generic packs keep a version.json or a single loader metadata file.
	if p.MinecraftVersion == "" {
		if data, err := os.ReadFile(filepath.Join(p.Root, "version.json")); err == nil {
			var v struct {
				ID string `json:"id"`
			}
			if json.Unmarshal(data, &v) == nil {
				p.MinecraftVersion = v.ID
			}
		}
	}
}

// EntryList returns entries sorted by path for deterministic output.
func (p *Pack) EntryList() []*FileEntry {
	list := make([]*FileEntry, 0, len(p.Entries))
	for _, e := range p.Entries {
		list = append(list, e)
	}
	sort.Slice(list, func(i, j int) bool { return list[i].Rel < list[j].Rel })
	return list
}
