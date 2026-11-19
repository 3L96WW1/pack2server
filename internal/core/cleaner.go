package core

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// Clean copies all mods except the excluded ones into a mods folder or zip.
func (s *ModsSession) Clean(opts CleanOptions) (*CleanResult, error) {
	pkg, err := BuildPackageName(opts.Name, opts.Version, opts.AddVersion)
	if err != nil {
		return nil, err
	}
	if opts.Format != FormatZip && opts.Format != FormatFolder {
		return nil, errors.New("未知输出格式")
	}
	target, err := OutputTarget(opts.OutputDir, pkg, opts.Format)
	if err != nil {
		return nil, err
	}
	for _, input := range s.Inputs {
		if err := CheckInputOutputSeparation(input, target); err != nil {
			return nil, err
		}
	}
	if err := EnsureOutputDir(opts.OutputDir); err != nil {
		return nil, err
	}

	exclude := make(map[string]bool, len(opts.Exclude))
	for key, selected := range opts.Exclude {
		if selected {
			exclude[key] = true
		}
	}
	warnings := append([]string(nil), s.Warnings...)
	var removed []*Mod
	var kept []*Mod
	for _, m := range s.Mods {
		if !exclude[m.Key] {
			kept = append(kept, m)
			continue
		}
		if m.ServerRequired {
			warnings = append(warnings, fmt.Sprintf("%s 标记为服务端必需，已保留", m.FileName))
			kept = append(kept, m)
			continue
		}
		removed = append(removed, m)
	}
	if len(kept) == 0 {
		return nil, errors.New("所有 Mod 都被剔除了，没有可输出内容")
	}
	warnings = append(warnings, checkRemovedDependencies(removed, kept)...)

	if err := ensureDiskSpace(opts.OutputDir, estimateModsBytes(kept)); err != nil {
		return nil, err
	}
	stage, commit, cleanup, err := PrepareTarget(target, opts.Format, opts.Overwrite)
	if err != nil {
		return nil, err
	}
	defer cleanup()

	used := make(map[string]bool)
	var items []ZipItem
	for i, m := range kept {
		if opts.Progress != nil {
			opts.Progress(Progress{Stage: "复制 Mod", Done: i + 1, Total: len(kept), Message: m.FileName})
		}
		name := uniqueJarName(m.FileName, used)
		if name != m.FileName {
			warnings = append(warnings, fmt.Sprintf("输出文件名冲突，%s 已重命名为 %s", m.FileName, name))
		}
		if opts.Format == FormatFolder {
			if err := copyFile(filepath.Join(stage, name), m.AbsPath, 0o644); err != nil {
				return nil, fmt.Errorf("复制 %s 失败: %w", m.FileName, err)
			}
		} else {
			items = append(items, ZipItem{Rel: "mods/" + name, Abs: m.AbsPath, Mode: 0o644})
		}
	}
	if opts.Format == FormatZip {
		if err := WriteZip(stage, items, opts.Progress); err != nil {
			return nil, err
		}
	}
	if err := commit(); err != nil {
		return nil, err
	}
	return &CleanResult{
		OutputPath:  target,
		PackageName: pkg,
		Format:      opts.Format,
		Removed:     removed,
		Kept:        len(kept),
		Warnings:    warnings,
		FinishedAt:  time.Now(),
	}, nil
}

func uniqueJarName(name string, used map[string]bool) string {
	name = sanitizeFileName(name)
	ext := filepath.Ext(name)
	base := strings.TrimSuffix(name, ext)
	if ext == "" {
		ext = ".jar"
	}
	candidate := name
	for i := 2; used[strings.ToLower(candidate)]; i++ {
		candidate = fmt.Sprintf("%s-%d%s", base, i, ext)
	}
	used[strings.ToLower(candidate)] = true
	return candidate
}

func sanitizeFileName(name string) string {
	name = filepath.Base(strings.TrimSpace(name))
	if name == "" || name == "." || name == ".." {
		return "mod.jar"
	}
	var b strings.Builder
	for _, r := range name {
		if r < 32 || r == 127 || strings.ContainsRune(`<>:"/\|?*`, r) {
			b.WriteRune('_')
		} else {
			b.WriteRune(r)
		}
	}
	out := strings.TrimRight(strings.TrimSpace(b.String()), ". ")
	if out == "" {
		return "mod.jar"
	}
	if !strings.EqualFold(filepath.Ext(out), ".jar") {
		out += ".jar"
	}
	if isReservedWindowsName(out) {
		out = "_" + out
	}
	if len(out) > 240 {
		ext := filepath.Ext(out)
		base := []rune(strings.TrimSuffix(out, ext))
		if len(base) > 220 {
			base = base[:220]
		}
		out = string(base) + ext
	}
	return out
}

// OutputTargetExists reports whether the computed output exists.
func OutputTargetExists(outputDir, pkg string, format OutputFormat) bool {
	target, err := OutputTarget(outputDir, pkg, format)
	if err != nil {
		return false
	}
	_, err = os.Lstat(target)
	return err == nil
}
