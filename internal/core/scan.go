package core

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
)

func (p *Pack) scanPackMods(opts ScanOptions) {
	entries := p.EntryList()
	modEntries := make([]*FileEntry, 0)
	for _, entry := range entries {
		if isPackModPath(entry.Rel) {
			modEntries = append(modEntries, entry)
		}
	}
	if opts.Progress != nil {
		opts.Progress(Progress{Stage: "分析 Mod", Done: 0, Total: len(modEntries), Message: fmt.Sprintf("发现 %d 个 Mod", len(modEntries))})
	}
	for i, entry := range modEntries {
		m := buildModFromEntry(entry, entry.Rel)
		if opts.Progress != nil && (i == 0 || i%5 == 0 || i == len(modEntries)-1) {
			opts.Progress(Progress{Stage: "分析 Mod", Done: i + 1, Total: len(modEntries), Message: entry.Rel})
		}
		p.Mods = append(p.Mods, m)
	}

	if opts.Online && p.Kind != KindModrinth && len(p.Mods) > 0 {
		warnings := enrichWithModrinth(p.Mods, opts.Progress)
		p.Warnings = append(p.Warnings, warnings...)
	}
	finalizeMods(p.Mods)
	sort.SliceStable(p.Mods, func(i, j int) bool {
		return strings.ToLower(p.Mods[i].RelPath) < strings.ToLower(p.Mods[j].RelPath)
	})
	p.Warnings = append(p.Warnings, markDuplicateMods(p.Mods)...)
}

func isPackModPath(rel string) bool {
	lower := strings.ToLower(strings.ReplaceAll(rel, "\\", "/"))
	if !strings.HasSuffix(lower, ".jar") {
		return false
	}
	return strings.HasPrefix(lower, "mods/")
}

func buildModFromEntry(entry *FileEntry, key string) *Mod {
	m := &Mod{
		Key:       key,
		RelPath:   entry.Rel,
		AbsPath:   entry.Abs,
		FileName:  filepath.Base(entry.Rel),
		Side:      SideUnknown,
		Removable: true,
		Size:      entry.Size,
	}
	info, err := inspectModJar(entry.Abs)
	if err != nil {
		m.Reason = "无法读取 Mod 元数据，默认保留（" + err.Error() + "）"
		m.Evidence = "本地扫描"
		return m
	}
	m.Name = firstNonEmpty(info.Name, strings.TrimSuffix(m.FileName, filepath.Ext(m.FileName)))
	m.ModID = info.ModID
	m.Version = info.Version
	m.Loader = info.Loader
	m.Dependencies = append([]string(nil), info.Dependencies...)
	m.Side = info.Side
	m.Reason = info.Reason
	m.Evidence = info.Evidence
	if m.Evidence == "" {
		m.Evidence = "本地扫描"
	}

	if m.Side == SideUnknown {
		if rule := matchKnownClient(m); rule != nil {
			m.Side = SideClient
			m.Risky = rule.Risky
			if m.Name == "" || strings.EqualFold(m.Name, strings.TrimSuffix(m.FileName, filepath.Ext(m.FileName))) {
				m.Name = rule.Name
			}
			m.Reason = "内置客户端 Mod 规则：" + rule.Name + "（服务端不需要）"
			m.Evidence = "内置规则"
		}
	} else if m.Side == SideClient {
		if rule := matchKnownClient(m); rule != nil && rule.Risky {
			m.Risky = true
		}
	}
	if m.Reason == "" {
		switch m.Side {
		case SideClient:
			m.Reason = "仅客户端 Mod"
		case SideServer:
			m.Reason = "服务端必需 Mod"
		case SideBoth:
			m.Reason = "双端兼容 Mod"
		default:
			m.Reason = "未发现端侧声明，默认保留（可手动勾选）"
		}
	}
	return m
}

func finalizeMods(mods []*Mod) {
	for _, m := range mods {
		switch m.Side {
		case SideServer:
			m.ServerRequired = true
			m.Removable = false
			m.AutoRemove = false
		case SideClient:
			m.Removable = true
			m.AutoRemove = true
		case SideBoth:
			m.Removable = true
			m.AutoRemove = false
			m.ServerRequired = false
		default:
			m.Removable = true
			m.AutoRemove = false
			m.ServerRequired = false
		}
	}
}

// ModsFromDirectory opens a standalone mods folder (or a zip of mods) for the
// cleaner mode.
func OpenMods(input string, opts ScanOptions) (*ModsSession, error) {
	session, err := openModsInputs([]string{input}, opts)
	if err != nil {
		return nil, err
	}
	return session, nil
}

// OpenModsInputs opens several folders, zip archives, or jar files as one mod
// collection. Duplicate file names are preserved in the source but resolved to
// unique names when written.
func OpenModsInputs(inputs []string, opts ScanOptions) (*ModsSession, error) {
	return openModsInputs(inputs, opts)
}

func openModsInputs(inputs []string, opts ScanOptions) (*ModsSession, error) {
	if len(inputs) == 0 {
		return nil, fmt.Errorf("请选择 Mods 文件夹、ZIP 或 JAR 文件")
	}
	session := &ModsSession{Inputs: inputs}
	tempRoot := ""
	fail := func(err error) (*ModsSession, error) {
		if tempRoot != "" {
			_ = removeTempDir(tempRoot)
		}
		return nil, err
	}
	archiveIndex := 0
	for _, input := range inputs {
		input = strings.TrimSpace(input)
		if input == "" {
			continue
		}
		abs, err := filepath.Abs(input)
		if err != nil {
			return fail(err)
		}
		st, err := os.Stat(abs)
		if err != nil {
			return fail(fmt.Errorf("无法读取 %s: %w", input, err))
		}
		if st.IsDir() {
			session.Roots = append(session.Roots, abs)
			jars, err := findJars(abs)
			if err != nil {
				return fail(err)
			}
			for _, jar := range jars {
				rel, _ := filepath.Rel(abs, jar)
				relSlash := filepath.ToSlash(rel)
				session.Mods = append(session.Mods, buildModFromEntry(
					&FileEntry{Rel: relSlash, Abs: jar, Mode: st.Mode(), Size: fileSize(jar)},
					abs+"!"+relSlash,
				))
			}
			continue
		}
		switch strings.ToLower(filepath.Ext(abs)) {
		case ".jar":
			session.Roots = append(session.Roots, abs)
			session.Mods = append(session.Mods, buildModFromEntry(
				&FileEntry{Rel: filepath.Base(abs), Abs: abs, Size: fileSize(abs)},
				abs,
			))
		case ".zip", ".mrpack":
			if tempRoot == "" {
				tempRoot, err = newWorkDir("pack2server-mods-*")
				if err != nil {
					return fail(err)
				}
				session.tempDir = tempRoot
			}
			archiveIndex++
			dest := filepath.Join(tempRoot, fmt.Sprintf("archive-%d", archiveIndex))
			if _, err := ExtractZip(abs, dest, opts.Progress); err != nil {
				return fail(err)
			}
			jars, err := findJars(dest)
			if err != nil {
				return fail(err)
			}
			if len(jars) == 0 {
				return fail(fmt.Errorf("%s 中没有找到 .jar Mod 文件", filepath.Base(abs)))
			}
			for _, jar := range jars {
				rel, _ := filepath.Rel(dest, jar)
				relSlash := filepath.ToSlash(rel)
				session.Mods = append(session.Mods, buildModFromEntry(
					&FileEntry{Rel: relSlash, Abs: jar, Size: fileSize(jar)},
					fmt.Sprintf("%s!%s", abs, relSlash),
				))
			}
		default:
			return fail(fmt.Errorf("不支持的文件格式: %s（支持文件夹、ZIP、JAR）", filepath.Base(abs)))
		}
	}
	if len(session.Mods) == 0 {
		return fail(fmt.Errorf("没有找到 .jar Mod 文件"))
	}
	if opts.Online {
		session.Warnings = append(session.Warnings, enrichWithModrinth(session.Mods, opts.Progress)...)
	}
	finalizeMods(session.Mods)
	sort.SliceStable(session.Mods, func(i, j int) bool {
		return strings.ToLower(session.Mods[i].FileName) < strings.ToLower(session.Mods[j].FileName)
	})
	session.Warnings = append(session.Warnings, markDuplicateMods(session.Mods)...)
	if opts.Progress != nil {
		opts.Progress(Progress{Stage: "分析 Mod", Done: len(session.Mods), Total: len(session.Mods), Message: "完成"})
	}
	return session, nil
}

func findJars(root string) ([]string, error) {
	var jars []string
	err := filepath.WalkDir(root, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			if path != root {
				name := strings.ToLower(d.Name())
				if name == "__macosx" || name == ".git" {
					return filepath.SkipDir
				}
			}
			return nil
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		if strings.EqualFold(filepath.Ext(path), ".jar") {
			jars = append(jars, path)
		}
		return nil
	})
	return jars, err
}

// KeptMods returns mods not present in exclude.
func KeptMods(mods []*Mod, exclude map[string]bool) []*Mod {
	kept := make([]*Mod, 0, len(mods))
	for _, m := range mods {
		if !exclude[m.Key] {
			kept = append(kept, m)
		}
	}
	return kept
}

func markDuplicateMods(mods []*Mod) []string {
	groups := make(map[string][]*Mod)
	for _, m := range mods {
		id := strings.ToLower(strings.TrimSpace(m.ModID))
		if id == "" {
			continue
		}
		groups[id] = append(groups[id], m)
	}
	var warnings []string
	for id, group := range groups {
		if len(group) < 2 {
			continue
		}
		for _, m := range group {
			m.Conflict = "重复 Mod ID: " + id
		}
		warnings = append(warnings, fmt.Sprintf("检测到重复 Mod ID %s（%d 个文件），请确认是否保留多个版本", id, len(group)))
	}
	sort.Strings(warnings)
	return warnings
}

func fileSize(path string) int64 {
	if info, err := os.Stat(path); err == nil {
		return info.Size()
	}
	return 0
}
