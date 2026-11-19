package core

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"
)

// Convert builds a ready-to-use server pack from the analyzed client pack.
func (p *Pack) Convert(opts ConvertOptions) (*ConvertResult, error) {
	pkg, err := BuildPackageName(opts.Name, opts.Version, opts.AddVersion)
	if err != nil {
		return nil, err
	}
	if opts.Format != FormatZip && opts.Format != FormatFolder {
		return nil, errors.New("未知输出格式")
	}
	settings := DefaultServerSettings()
	if opts.Settings != nil {
		settings = *opts.Settings
	}
	settings.MOTD = strings.TrimSpace(settings.MOTD)
	if err := settings.Validate(); err != nil {
		return nil, fmt.Errorf("服务端设置无效: %w", err)
	}
	target, err := OutputTarget(opts.OutputDir, pkg, opts.Format)
	if err != nil {
		return nil, err
	}
	if err := CheckInputOutputSeparation(p.Input, target); err != nil {
		return nil, err
	}
	if err := EnsureOutputDir(opts.OutputDir); err != nil {
		return nil, err
	}
	if err := ensureDiskSpace(opts.OutputDir, estimatedPackBytes(p.EntryList(), opts.Format)); err != nil {
		return nil, err
	}
	if _, statErr := os.Lstat(target); statErr == nil && !opts.Overwrite {
		return nil, ErrExists
	}

	parent := filepath.Dir(target)
	buildDir, err := os.MkdirTemp(parent, ".pack2server-build-*")
	if err != nil {
		return nil, err
	}
	_ = os.Chmod(buildDir, 0o755)
	defer func() {
		if buildDir != "" {
			_ = removeTempDir(buildDir)
		}
	}()

	warnings := append([]string(nil), p.Warnings...)
	warnings = append(warnings, checkServerProperties(p.Entries)...)
	exclude := make(map[string]bool, len(opts.Exclude))
	for key, selected := range opts.Exclude {
		if selected {
			exclude[key] = true
		}
	}
	var removed []*Mod
	var kept []*Mod
	excludedRel := make(map[string]bool)
	for _, m := range p.Mods {
		if exclude[m.Key] {
			if m.ServerRequired {
				warnings = append(warnings, fmt.Sprintf("%s 标记为服务端必需，已保留", m.FileName))
				kept = append(kept, m)
				continue
			}
			removed = append(removed, m)
			if m.RelPath != "" {
				excludedRel[pathLookupKey(m.RelPath)] = true
			}
		} else {
			kept = append(kept, m)
		}
	}

	warnings = append(warnings, checkRemovedDependencies(removed, kept)...)

	entries := p.EntryList()
	var items []ZipItem
	filesWritten := 0
	for i, entry := range entries {
		if excludedRel[pathLookupKey(entry.Rel)] {
			continue
		}
		if opts.RemoveClientResources && isClientJunk(entry.Rel) {
			continue
		}
		if opts.Progress != nil && (i == 0 || i%20 == 0 || i == len(entries)-1) {
			opts.Progress(Progress{Stage: "复制服务端文件", Done: i + 1, Total: len(entries), Message: entry.Rel})
		}
		dest := filepath.Join(buildDir, filepath.FromSlash(entry.Rel))
		if err := copyFile(dest, entry.Abs, entry.Mode); err != nil {
			return nil, fmt.Errorf("复制 %s 失败: %w", entry.Rel, err)
		}
		items = append(items, ZipItem{Rel: entry.Rel, Abs: dest, Mode: entry.Mode})
		filesWritten++
	}

	generated, genWarnings := p.generatedFiles(buildDir, opts, pkg, removed, kept, warnings)
	warnings = append(warnings, genWarnings...)
	for _, g := range generated {
		items = append(items, ZipItem{Rel: g.Rel, Abs: g.Abs, Mode: g.Mode})
		filesWritten++
	}
	coreResult := &CoreInstallResult{}
	if opts.Core != nil && opts.Core.Install {
		coreResult, err = InstallServerCore(buildDir, *opts.Core, opts.Progress)
		if err != nil {
			return nil, err
		}
		if coreResult.Installed {
			warnings = append(warnings, fmt.Sprintf("已安装服务端核心: %s %s", coreResult.Loader, coreResult.Version))
			items, err = collectBuildDirItems(buildDir)
			if err != nil {
				return nil, err
			}
		}
	}
	items = dedupeZipItems(items)
	sort.Slice(items, func(i, j int) bool { return items[i].Rel < items[j].Rel })
	filesWritten = len(items)

	var artifact string
	if opts.Format == FormatFolder {
		artifact = buildDir
	} else {
		tmp, err := os.CreateTemp(parent, ".pack2server-output-*.zip.tmp")
		if err != nil {
			return nil, err
		}
		artifact = tmp.Name()
		if err := tmp.Close(); err != nil {
			_ = os.Remove(artifact)
			return nil, err
		}
		defer os.Remove(artifact)
		if err := WriteZip(artifact, items, opts.Progress); err != nil {
			return nil, err
		}
		_ = os.Chmod(artifact, 0o644)
	}
	backup, err := commitArtifact(artifact, target, opts.Overwrite)
	if err != nil {
		return nil, err
	}
	if backup != "" {
		warnings = append(warnings, "旧输出已备份到 "+backup)
	}
	if opts.Format == FormatFolder {
		buildDir = "" // ownership moved to target
	}
	return &ConvertResult{
		OutputPath:    target,
		PackageName:   pkg,
		Format:        opts.Format,
		ModsRemoved:   removed,
		ModsKept:      len(kept),
		FilesWritten:  filesWritten,
		CoreInstalled: coreResult.Installed,
		CoreName:      coreResult.Loader + " " + coreResult.Version,
		Warnings:      dedupeStrings(warnings),
		FinishedAt:    time.Now(),
	}, nil
}

func commitArtifact(artifact, target string, overwrite bool) (string, error) {
	if _, err := os.Lstat(target); err == nil {
		if !overwrite {
			return "", ErrExists
		}
	} else if !os.IsNotExist(err) {
		return "", err
	}
	parent := filepath.Dir(target)
	if _, err := os.Lstat(target); err == nil {
		backup := filepath.Join(parent, fmt.Sprintf(".pack2server-old-%s-%d", filepath.Base(target), time.Now().UnixNano()))
		if err := os.Rename(target, backup); err != nil {
			return "", fmt.Errorf("无法替换已存在的输出: %w", err)
		}
		if err := os.Rename(artifact, target); err != nil {
			_ = os.Rename(backup, target)
			return "", err
		}
		return backup, nil
	}
	return "", os.Rename(artifact, target)
}

type generatedFile struct {
	Rel  string
	Abs  string
	Mode os.FileMode
}

func (p *Pack) generatedFiles(buildDir string, opts ConvertOptions, pkg string, removed, kept []*Mod, warnings []string) ([]generatedFile, []string) {
	var files []generatedFile
	var extraWarnings []string
	settings := DefaultServerSettings()
	if opts.Settings != nil {
		settings = *opts.Settings
	}
	settings.MOTD = strings.TrimSpace(settings.MOTD)
	if err := settings.Validate(); err != nil {
		return nil, []string{"服务端设置无效: " + err.Error()}
	}
	add := func(rel string, data []byte, mode os.FileMode, overwrite bool) {
		path := filepath.Join(buildDir, filepath.FromSlash(rel))
		if !overwrite {
			if _, err := os.Stat(path); err == nil {
				return
			}
		}
		if err := writeBytes(path, data, mode); err != nil {
			extraWarnings = append(extraWarnings, fmt.Sprintf("生成 %s 失败: %v", rel, err))
			return
		}
		files = append(files, generatedFile{Rel: rel, Abs: path, Mode: mode})
	}

	if opts.GenerateServerConfig {
		var existingProperties []byte
		for rel, entry := range p.Entries {
			if strings.EqualFold(filepathBase(rel), "server.properties") {
				existingProperties, _ = os.ReadFile(entry.Abs)
				break
			}
		}
		add("server.properties", BuildServerProperties(existingProperties, settings), 0o644, true)
		add("eula.txt", []byte("# 首次启动前请阅读 https://aka.ms/MinecraftEULA 并将 eula=false 改为 eula=true\neula=false\n"), 0o644, false)
		add("user_jvm_args.txt", []byte(jvmArgs(settings)), 0o644, true)
	}
	if opts.GenerateScripts {
		add("start-server.bat", []byte(startBatScript(p.Loader)), 0o644, false)
		add("start-server.sh", []byte(startShellScript(p.Loader)), 0o755, false)
	}
	readme := buildReadme(p, pkg, removed, kept, warnings, opts)
	add("Pack2Server-服务端说明.txt", []byte(readme), 0o644, true)
	add("Pack2Server-report.txt", []byte(buildReport(p, pkg, removed, kept, warnings, opts)), 0o644, true)
	return files, extraWarnings
}

func isClientJunk(rel string) bool {
	lower := strings.ToLower(strings.ReplaceAll(rel, "\\", "/"))
	top := strings.SplitN(lower, "/", 2)[0]
	switch top {
	case "shaderpacks", "resourcepacks", "screenshots", "saves", "logs", "crash-reports",
		"backups", "downloads", ".cache", "local", "replay_recordings", "journeymap",
		"pcl", "hmcl", "bakaxl", "prismlauncher", "multimc",
		"xaero", "xaerominimap", "xaeroworldmap", "essential", "sodium", "iris",
		"oculus", "embeddium", "rubidium":
		return true
	}
	for _, prefix := range []string{"config/iris/", "config/sodium/", "config/oculus/", "config/embeddium/", "config/rubidium/", "config/entityculling/", "config/dynamiclights/"} {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	switch lower {
	case "options.txt", "optionsof.txt", "servers.dat", "servers.dat_old",
		"usercache.json", "usernamecache.json", "launcher_profiles.json",
		"launcher_accounts.json", "realms_persistence.json", ".ds_store", "thumbs.db":
		return true
	}
	return false
}

func defaultServerProperties(pkg string) string {
	return "motd=" + pkg + " Server\n" +
		"server-port=25565\n" +
		"max-players=20\n" +
		"online-mode=true\n" +
		"view-distance=10\n" +
		"simulation-distance=10\n" +
		"enable-command-block=true\n" +
		"allow-flight=false\n" +
		"white-list=false\n" +
		"level-name=world\n"
}

func buildReadme(p *Pack, pkg string, removed, kept []*Mod, warnings []string, opts ConvertOptions) string {
	var b strings.Builder
	b.WriteString("Pack2Server 服务端整合包\n")
	b.WriteString("======================\n\n")
	b.WriteString("生成时间: " + time.Now().Format("2006-01-02 15:04:05") + "\n")
	b.WriteString("源整合包: " + p.Input + "\n")
	b.WriteString("输出包名: " + pkg + "\n")
	b.WriteString("Minecraft: " + valueOrUnknown(p.MinecraftVersion) + "\n")
	b.WriteString("加载器: " + valueOrUnknown(p.Loader) + "\n")
	if p.LoaderVersion != "" {
		b.WriteString("加载器版本: " + p.LoaderVersion + "\n")
	}
	b.WriteString("\nMod 统计\n")
	b.WriteString("--------\n")
	b.WriteString(fmt.Sprintf("保留: %d 个；剔除: %d 个\n", len(kept), len(removed)))
	if len(removed) > 0 {
		b.WriteString("\n已剔除的 Mod：\n")
		for _, m := range removed {
			b.WriteString("- " + m.FileName + " (" + modReason(m) + ")\n")
		}
	}
	if len(warnings) > 0 {
		b.WriteString("\n需要留意：\n")
		for _, warning := range dedupeStrings(warnings) {
			b.WriteString("- " + warning + "\n")
		}
	}
	b.WriteString("\n启动前准备\n")
	b.WriteString("----------\n")
	b.WriteString(loaderInstructions(p))
	b.WriteString("\n启动方式\n")
	b.WriteString("--------\n")
	b.WriteString("Windows: 双击 start-server.bat\n")
	b.WriteString("Linux/macOS: chmod +x start-server.sh && ./start-server.sh\n")
	b.WriteString("首次启动会生成世界；请阅读 eula.txt 并自行确认 Minecraft EULA。\n")
	b.WriteString("默认内存为 4G，可在 user_jvm_args.txt 中修改。\n")
	b.WriteString("\n提示：自动识别不能保证 100% 准确，首次启动前请备份；若服务端仍报错，请查看 logs/latest.log 和 crash-reports。\n")
	return b.String()
}

func buildReport(p *Pack, pkg string, removed, kept []*Mod, warnings []string, opts ConvertOptions) string {
	var b strings.Builder
	b.WriteString("Pack2Server 处理报告\n")
	b.WriteString("生成时间: " + time.Now().Format("2006-01-02 15:04:05") + "\n")
	b.WriteString("源路径: " + p.Input + "\n")
	b.WriteString("整合包类型: " + string(p.Kind) + "\n")
	b.WriteString("输出包名: " + pkg + "\n")
	b.WriteString("Minecraft: " + valueOrUnknown(p.MinecraftVersion) + "\n")
	b.WriteString("加载器: " + valueOrUnknown(p.Loader) + " " + p.LoaderVersion + "\n")
	b.WriteString(fmt.Sprintf("Mod 总数: %d，保留: %d，剔除: %d\n\n", len(p.Mods), len(kept), len(removed)))
	b.WriteString("状态\t文件名\t名称\t版本\t依据\n")
	for _, m := range p.Mods {
		status := "保留"
		if containsMod(removed, m) {
			status = "剔除"
		}
		b.WriteString(strings.Join([]string{
			status,
			m.FileName,
			valueOrUnknown(m.Name),
			valueOrUnknown(m.Version),
			valueOrUnknown(modReason(m)),
		}, "\t") + "\n")
	}
	if len(warnings) > 0 {
		b.WriteString("\n警告:\n")
		for _, warning := range dedupeStrings(warnings) {
			b.WriteString("- " + warning + "\n")
		}
	}
	b.WriteString("\n说明: 自动结果仅供参考。服务端必需 Mod 不会被删除。\n")
	return b.String()
}

func containsMod(list []*Mod, target *Mod) bool {
	for _, m := range list {
		if m == target || m.Key == target.Key {
			return true
		}
	}
	return false
}

func loaderInstructions(p *Pack) string {
	switch strings.ToLower(p.Loader) {
	case "forge":
		ver := p.LoaderVersion
		if ver == "" {
			ver = "<版本>"
		}
		return fmt.Sprintf("- 下载 Forge %s-%s 安装器：https://files.minecraftforge.net/\n- 将安装器放入本目录，执行：java -jar forge-%s-%s-installer.jar --installServer\n- 安装完成后运行 start-server.bat（它会自动调用 run.bat）。\n", valueOrUnknown(p.MinecraftVersion), ver, valueOrUnknown(p.MinecraftVersion), ver)
	case "neoforge":
		return fmt.Sprintf("- 下载 NeoForge %s 安装器：https://neoforged.net/\n- 执行：java -jar neoforge-%s-installer.jar --installServer\n- 安装完成后运行 start-server.bat。\n", valueOrUnknown(p.LoaderVersion), valueOrUnknown(p.LoaderVersion))
	case "fabric":
		return fmt.Sprintf("- 下载 Fabric Server Launcher（Minecraft %s，Loader %s）：https://fabricmc.net/use/server/\n- 将 fabric-server-launch.jar 放入本目录。\n- 运行 start-server.bat 或 start-server.sh。\n", valueOrUnknown(p.MinecraftVersion), valueOrUnknown(p.LoaderVersion))
	case "quilt":
		return fmt.Sprintf("- 下载 Quilt Server Launcher（Minecraft %s，Loader %s）：https://quiltmc.org/\n- 将 quilt-server-launch.jar 放入本目录。\n- 运行启动脚本。\n", valueOrUnknown(p.MinecraftVersion), valueOrUnknown(p.LoaderVersion))
	default:
		return "- 请根据整合包使用的加载器安装对应服务端核心（Forge / NeoForge / Fabric / Quilt）。\n- 将服务端核心或启动器放入本目录后运行启动脚本。\n"
	}
}

func valueOrUnknown(s string) string {
	if strings.TrimSpace(s) == "" {
		return "未知"
	}
	return strings.TrimSpace(s)
}

func dedupeStrings(in []string) []string {
	seen := make(map[string]bool)
	out := make([]string, 0, len(in))
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s == "" || seen[s] {
			continue
		}
		seen[s] = true
		out = append(out, s)
	}
	return out
}

func modReason(m *Mod) string {
	if m == nil {
		return ""
	}
	if m.Conflict == "" {
		return m.Reason
	}
	if m.Reason == "" {
		return m.Conflict
	}
	return m.Conflict + "；" + m.Reason
}

func checkRemovedDependencies(removed, kept []*Mod) []string {
	removedByID := make(map[string]*Mod)
	for _, m := range removed {
		if id := strings.ToLower(strings.TrimSpace(m.ModID)); id != "" {
			removedByID[id] = m
		}
	}
	var warnings []string
	for _, m := range kept {
		for _, dep := range m.Dependencies {
			if removedMod, ok := removedByID[strings.ToLower(dep)]; ok {
				warnings = append(warnings, fmt.Sprintf("%s 依赖 %s，但 %s 已被选为剔除", m.FileName, dep, removedMod.FileName))
			}
		}
	}
	sort.Strings(warnings)
	return dedupeStrings(warnings)
}

func checkServerProperties(entries map[string]*FileEntry) []string {
	for rel, entry := range entries {
		if !strings.EqualFold(filepath.Base(rel), "server.properties") {
			continue
		}
		data, err := os.ReadFile(entry.Abs)
		if err != nil {
			return nil
		}
		lower := strings.ToLower(string(data))
		var warnings []string
		if strings.Contains(lower, "online-mode=false") {
			warnings = append(warnings, "源包中的 server.properties 设置了 online-mode=false，正式开服前请确认是否启用正版验证")
		}
		if strings.Contains(lower, "enable-rcon=true") {
			warnings = append(warnings, "源包中的 server.properties 启用了 RCON，请确认 RCON 密码和端口安全")
		}
		return warnings
	}
	return nil
}

func jvmArgs(s ServerSettings) string {
	return "-Xms" + strings.TrimSpace(s.MemoryMin) + "\n-Xmx" + strings.TrimSpace(s.MemoryMax) + "\n"
}

func dedupeZipItems(items []ZipItem) []ZipItem {
	byKey := make(map[string]ZipItem, len(items))
	for _, item := range items {
		byKey[pathLookupKey(item.Rel)] = item
	}
	out := make([]ZipItem, 0, len(byKey))
	for _, item := range byKey {
		out = append(out, item)
	}
	return out
}

func collectBuildDirItems(dir string) ([]ZipItem, error) {
	var items []ZipItem
	err := filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, err := filepath.Rel(dir, path)
		if err != nil {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		items = append(items, ZipItem{Rel: filepath.ToSlash(rel), Abs: path, Mode: info.Mode()})
		return nil
	})
	return items, err
}
