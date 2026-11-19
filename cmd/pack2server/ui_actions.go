//go:build windows
// +build windows

package main

import (
	"fmt"
	"log"
	"os"
	"os/exec"
	"path/filepath"
	"runtime/debug"
	"strings"
	"time"

	"github.com/lxn/walk"

	"pack2server/internal/core"
)

func (a *app) updatePackPreview() {
	if a.packPreview == nil || a.packName == nil || a.packVersion == nil || a.packAddVersion == nil || a.packOut == nil {
		return
	}
	pkg, err := core.BuildPackageName(a.packName.Text(), a.packVersion.Text(), a.packAddVersion.Checked())
	if err != nil {
		_ = a.packPreview.SetText("输出：" + err.Error())
		return
	}
	target := pkg
	if a.packFormat != nil && a.packFormat.CurrentIndex() == 0 {
		target += ".zip"
	}
	if out := strings.TrimSpace(a.packOut.Text()); out != "" {
		target = filepath.Join(out, target)
	}
	_ = a.packPreview.SetText("输出：" + target)
}

func (a *app) updateModPreview() {
	if a.modPreview == nil || a.modName == nil || a.modVersion == nil || a.modAddVersion == nil || a.modOut == nil {
		return
	}
	pkg, err := core.BuildPackageName(a.modName.Text(), a.modVersion.Text(), a.modAddVersion.Checked())
	if err != nil {
		_ = a.modPreview.SetText("输出：" + err.Error())
		return
	}
	target := pkg
	if a.modFormat != nil && a.modFormat.CurrentIndex() == 1 {
		target += ".zip"
	} else {
		target = target + string(filepath.Separator)
	}
	if out := strings.TrimSpace(a.modOut.Text()); out != "" {
		target = filepath.Join(out, target)
	}
	_ = a.modPreview.SetText("输出：" + target)
}

func (a *app) toggleVersion(check *walk.CheckBox, edit *walk.LineEdit) {
	if check == nil || edit == nil {
		return
	}
	edit.SetEnabled(check.Checked())
}

func (a *app) updatePackSelection() {
	if a.packSelected == nil || a.packModel == nil {
		return
	}
	_ = a.packSelected.SetText(fmt.Sprintf("已勾选 %d 个", a.packModel.SelectedCount()))
}

func (a *app) updateModSelection() {
	if a.modSelected == nil || a.modModel == nil {
		return
	}
	_ = a.modSelected.SetText(fmt.Sprintf("已勾选 %d 个", a.modModel.SelectedCount()))
}

func (a *app) safeGo(work func()) {
	go func() {
		defer func() {
			if r := recover(); r != nil {
				log.Printf("worker panic: %v\n%s", r, debug.Stack())
				if a.mw != nil {
					a.mw.Synchronize(func() {
						a.setBusy(false, "操作失败")
						walk.MsgBox(a.mw, "Pack2Server 发生错误", fmt.Sprint(r), walk.MsgBoxOK|walk.MsgBoxIconError)
					})
				}
			}
		}()
		work()
	}()
}

func (a *app) setBusy(busy bool, text string) {
	a.busy = busy
	buttons := []*walk.PushButton{
		a.packScanBtn, a.packFolderBtn, a.packConvertBtn,
		a.modScanBtn, a.modFolderBtn, a.modFileBtn, a.modConvertBtn,
	}
	for _, button := range buttons {
		if button != nil {
			button.SetEnabled(!busy)
		}
	}
	if !busy {
		if a.packConvertBtn != nil {
			a.packConvertBtn.SetEnabled(a.pack != nil)
		}
		if a.modConvertBtn != nil {
			a.modConvertBtn.SetEnabled(a.mods != nil)
		}
	}
	if a.openBtn != nil {
		a.openBtn.SetEnabled(!busy && a.lastOutput != "")
	}
	if a.progress != nil {
		_ = a.progress.SetMarqueeMode(busy)
		if !busy {
			a.progress.SetValue(0)
		}
	}
	if a.status != nil {
		_ = a.status.SetText(text)
	}
}

func (a *app) reportProgress(p core.Progress) {
	if p.Total <= 0 {
		return
	}
	now := time.Now()
	if p.Done < p.Total && now.Sub(a.lastProgress) < 80*time.Millisecond {
		return
	}
	a.lastProgress = now
	percent := p.Done * 100 / p.Total
	if percent > 100 {
		percent = 100
	}
	if a.mw == nil {
		return
	}
	a.mw.Synchronize(func() {
		if a.progress == nil || a.status == nil {
			return
		}
		_ = a.progress.SetMarqueeMode(false)
		a.progress.SetValue(percent)
		message := p.Stage
		if p.Message != "" {
			message += " · " + p.Message
		}
		_ = a.status.SetText(fmt.Sprintf("%s  (%d/%d)", message, p.Done, p.Total))
	})
}

func (a *app) startPackScan() {
	if a.busy {
		return
	}
	input := strings.TrimSpace(a.packPath.Text())
	if input == "" {
		walk.MsgBox(a.mw, "请选择整合包", "请先选择客户端整合包 ZIP / mrpack，或整合包文件夹。", walk.MsgBoxOK|walk.MsgBoxIconInformation)
		return
	}
	a.setBusy(true, "正在读取并分析整合包...")
	online := a.packOnline.Checked()
	oldPack := a.pack
	a.pack = nil
	if a.packSearch != nil {
		_ = a.packSearch.SetText("")
	}
	a.packModel.Reset(nil)
	a.packConvertBtn.SetEnabled(false)
	_ = a.packSummary.SetText("扫描中...")
	if oldPack != nil {
		_ = oldPack.Close()
	}
	a.safeGo(func() {
		p, err := core.OpenPack(input, core.ScanOptions{
			Online:   online,
			Progress: a.reportProgress,
		})
		a.mw.Synchronize(func() {
			if err != nil {
				log.Printf("scan pack failed: %v", err)
				a.setBusy(false, "扫描失败")
				_ = a.packSummary.SetText("扫描失败，请检查路径或压缩包")
				walk.MsgBox(a.mw, "扫描失败", err.Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
				return
			}
			a.pack = p
			a.packModel.Reset(p.Mods)
			a.packConvertBtn.SetEnabled(true)
			summary := fmt.Sprintf("%s · Minecraft %s · %s %s · %s", p.Kind, fallbackText(p.MinecraftVersion), fallbackText(p.Loader), p.LoaderVersion, modSummary(p.Mods))
			if len(p.Warnings) > 0 {
				summary += fmt.Sprintf(" · 警告 %d 条", len(p.Warnings))
			}
			_ = a.packSummary.SetText(summary)
			a.setBusy(false, fmt.Sprintf("扫描完成：%d 个 Mod", len(p.Mods)))
			a.updatePackPreview()
		})
	})
}

func (a *app) startModsScan() {
	if a.busy {
		return
	}
	if len(a.modInputs) == 0 {
		walk.MsgBox(a.mw, "请选择 Mod", "请选择 Mods 文件夹，或选择包含 .jar 的 ZIP / JAR 文件。", walk.MsgBoxOK|walk.MsgBoxIconInformation)
		return
	}
	inputs := append([]string(nil), a.modInputs...)
	a.setBusy(true, "正在读取并分析 Mod...")
	online := a.modOnline.Checked()
	oldSession := a.mods
	a.mods = nil
	if a.modSearch != nil {
		_ = a.modSearch.SetText("")
	}
	a.modModel.Reset(nil)
	a.modConvertBtn.SetEnabled(false)
	_ = a.modSummary.SetText("扫描中...")
	if oldSession != nil {
		_ = oldSession.Close()
	}
	a.safeGo(func() {
		session, err := core.OpenModsInputs(inputs, core.ScanOptions{
			Online:   online,
			Progress: a.reportProgress,
		})
		a.mw.Synchronize(func() {
			if err != nil {
				log.Printf("scan mods failed: %v", err)
				a.setBusy(false, "扫描失败")
				_ = a.modSummary.SetText("扫描失败，请检查路径或压缩包")
				walk.MsgBox(a.mw, "扫描失败", err.Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
				return
			}
			a.mods = session
			a.modModel.Reset(session.Mods)
			a.modConvertBtn.SetEnabled(true)
			_ = a.modSummary.SetText(modSummary(session.Mods))
			a.setBusy(false, fmt.Sprintf("扫描完成：%d 个 Mod", len(session.Mods)))
			a.updateModPreview()
		})
	})
}

func (a *app) startConvertPack() {
	a.openServerWizard()
}

func (a *app) startConvertPackWith(settings *core.ServerSettings, coreOpts *core.CoreInstallOptions) {
	if a.busy {
		return
	}
	if a.pack == nil {
		walk.MsgBox(a.mw, "尚未扫描", "请先选择整合包并点击“扫描分析”。", walk.MsgBoxOK|walk.MsgBoxIconInformation)
		return
	}
	format := core.FormatZip
	if a.packFormat.CurrentIndex() == 1 {
		format = core.FormatFolder
	}
	pkg, err := core.BuildPackageName(a.packName.Text(), a.packVersion.Text(), a.packAddVersion.Checked())
	if err != nil {
		walk.MsgBox(a.mw, "输出设置错误", err.Error(), walk.MsgBoxOK|walk.MsgBoxIconWarning)
		return
	}
	target, err := core.OutputTarget(a.packOut.Text(), pkg, format)
	if err != nil {
		walk.MsgBox(a.mw, "输出设置错误", err.Error(), walk.MsgBoxOK|walk.MsgBoxIconWarning)
		return
	}
	overwrite := false
	if _, err := os.Lstat(target); err == nil {
		if walk.MsgBox(a.mw, "覆盖输出", "目标已存在：\n"+target+"\n\n是否覆盖？", walk.MsgBoxYesNo|walk.MsgBoxIconQuestion) != walk.DlgCmdYes {
			return
		}
		overwrite = true
	}
	if a.packModel.SelectedCount() == 0 {
		if walk.MsgBox(a.mw, "没有勾选 Mod", "当前没有勾选任何 Mod，仍要生成服务端整合包吗？", walk.MsgBoxYesNo|walk.MsgBoxIconQuestion) != walk.DlgCmdYes {
			return
		}
	}
	opts := core.ConvertOptions{
		OutputDir:             a.packOut.Text(),
		Name:                  a.packName.Text(),
		Version:               a.packVersion.Text(),
		AddVersion:            a.packAddVersion.Checked(),
		Format:                format,
		Exclude:               a.packModel.ExcludeMap(),
		RemoveClientResources: a.packClean.Checked(),
		GenerateScripts:       a.packScripts.Checked(),
		GenerateServerConfig:  a.packServerCfg.Checked(),
		Settings:              settings,
		Core:                  coreOpts,
		Overwrite:             overwrite,
		Progress:              a.reportProgress,
	}
	a.setBusy(true, "正在生成服务端整合包...")
	a.safeGo(func() {
		result, err := a.pack.Convert(opts)
		a.mw.Synchronize(func() {
			if err != nil {
				log.Printf("convert failed: %v", err)
				a.setBusy(false, "生成失败")
				walk.MsgBox(a.mw, "生成失败", err.Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
				return
			}
			a.lastOutput = result.OutputPath
			a.openBtn.SetEnabled(true)
			a.setBusy(false, "服务端整合包已生成")
			walk.MsgBox(a.mw, "生成完成", a.convertMessage(result), walk.MsgBoxOK|walk.MsgBoxIconInformation)
		})
	})
}

func (a *app) startCleanMods() {
	if a.busy {
		return
	}
	if a.mods == nil {
		walk.MsgBox(a.mw, "尚未扫描", "请先选择 Mod 并点击“扫描分析”。", walk.MsgBoxOK|walk.MsgBoxIconInformation)
		return
	}
	format := core.FormatFolder
	if a.modFormat.CurrentIndex() == 1 {
		format = core.FormatZip
	}
	pkg, err := core.BuildPackageName(a.modName.Text(), a.modVersion.Text(), a.modAddVersion.Checked())
	if err != nil {
		walk.MsgBox(a.mw, "输出设置错误", err.Error(), walk.MsgBoxOK|walk.MsgBoxIconWarning)
		return
	}
	target, err := core.OutputTarget(a.modOut.Text(), pkg, format)
	if err != nil {
		walk.MsgBox(a.mw, "输出设置错误", err.Error(), walk.MsgBoxOK|walk.MsgBoxIconWarning)
		return
	}
	overwrite := false
	if _, err := os.Lstat(target); err == nil {
		if walk.MsgBox(a.mw, "覆盖输出", "目标已存在：\n"+target+"\n\n是否覆盖？", walk.MsgBoxYesNo|walk.MsgBoxIconQuestion) != walk.DlgCmdYes {
			return
		}
		overwrite = true
	}
	if a.modModel.SelectedCount() == 0 {
		if walk.MsgBox(a.mw, "没有勾选 Mod", "当前没有勾选任何 Mod，仍要复制全部 Mod 吗？", walk.MsgBoxYesNo|walk.MsgBoxIconQuestion) != walk.DlgCmdYes {
			return
		}
	}
	opts := core.CleanOptions{
		OutputDir:  a.modOut.Text(),
		Name:       a.modName.Text(),
		Version:    a.modVersion.Text(),
		AddVersion: a.modAddVersion.Checked(),
		Format:     format,
		Exclude:    a.modModel.ExcludeMap(),
		Overwrite:  overwrite,
		Progress:   a.reportProgress,
	}
	a.setBusy(true, "正在输出清理后的 Mods...")
	a.safeGo(func() {
		result, err := a.mods.Clean(opts)
		a.mw.Synchronize(func() {
			if err != nil {
				log.Printf("clean failed: %v", err)
				a.setBusy(false, "输出失败")
				walk.MsgBox(a.mw, "输出失败", err.Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
				return
			}
			a.lastOutput = result.OutputPath
			a.openBtn.SetEnabled(true)
			a.setBusy(false, "Mods 已输出")
			msg := fmt.Sprintf("输出完成：\n%s\n\n保留 %d 个 Mod，剔除 %d 个。", result.OutputPath, result.Kept, len(result.Removed))
			if len(result.Warnings) > 0 {
				msg += "\n\n警告：\n" + firstWarnings(result.Warnings, 5)
			}
			walk.MsgBox(a.mw, "输出完成", msg, walk.MsgBoxOK|walk.MsgBoxIconInformation)
		})
	})
}

func (a *app) convertMessage(result *core.ConvertResult) string {
	msg := fmt.Sprintf("服务端整合包已生成：\n%s\n\n保留 %d 个 Mod，剔除 %d 个，写入 %d 个文件。", result.OutputPath, result.ModsKept, len(result.ModsRemoved), result.FilesWritten)
	if result.CoreInstalled {
		msg += "\n\n已安装服务端核心：" + result.CoreName
	}
	if len(result.Warnings) > 0 {
		msg += "\n\n需要留意（完整内容见 Pack2Server-report.txt）：\n" + firstWarnings(result.Warnings, 5)
	}
	return msg
}

func firstWarnings(warnings []string, max int) string {
	var b strings.Builder
	for i, warning := range warnings {
		if i >= max {
			b.WriteString(fmt.Sprintf("- ... 另有 %d 条\n", len(warnings)-max))
			break
		}
		b.WriteString("- " + warning + "\n")
	}
	return strings.TrimRight(b.String(), "\n")
}

func (a *app) choosePackZip() {
	dlg := &walk.FileDialog{
		Title:          "选择客户端整合包",
		Filter:         "整合包 (*.zip;*.mrpack)|*.zip;*.mrpack|ZIP 文件 (*.zip)|*.zip|所有文件 (*.*)|*.*",
		InitialDirPath: initialDir(a.packPath.Text()),
	}
	ok, err := dlg.ShowOpen(a.mw)
	if err != nil {
		walk.MsgBox(a.mw, "选择失败", err.Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
		return
	}
	if ok {
		_ = a.packPath.SetText(dlg.FilePath)
		a.updatePackPreview()
	}
}

func (a *app) choosePackFolder() {
	dlg := &walk.FileDialog{Title: "选择已解压的整合包文件夹", InitialDirPath: initialDir(a.packPath.Text())}
	ok, err := dlg.ShowBrowseFolder(a.mw)
	if err != nil {
		walk.MsgBox(a.mw, "选择失败", err.Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
		return
	}
	if ok {
		_ = a.packPath.SetText(dlg.FilePath)
		a.updatePackPreview()
	}
}

func (a *app) chooseModsFolder() {
	dlg := &walk.FileDialog{Title: "选择 Mods 文件夹", InitialDirPath: defaultOutputDir()}
	ok, err := dlg.ShowBrowseFolder(a.mw)
	if err != nil {
		walk.MsgBox(a.mw, "选择失败", err.Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
		return
	}
	if ok {
		a.modInputs = []string{dlg.FilePath}
		_ = a.modPaths.SetText(dlg.FilePath)
	}
}

func (a *app) chooseModFiles() {
	dlg := &walk.FileDialog{
		Title:          "选择一个或多个 Mod 压缩包 / JAR",
		Filter:         "Mod 文件 (*.zip;*.jar)|*.zip;*.jar|ZIP (*.zip)|*.zip|JAR (*.jar)|*.jar|所有文件 (*.*)|*.*",
		InitialDirPath: defaultOutputDir(),
	}
	ok, err := dlg.ShowOpenMultiple(a.mw)
	if err != nil {
		walk.MsgBox(a.mw, "选择失败", err.Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
		return
	}
	if !ok {
		return
	}
	paths := append([]string(nil), dlg.FilePaths...)
	if len(paths) == 0 && dlg.FilePath != "" {
		paths = []string{dlg.FilePath}
	}
	if len(paths) == 0 {
		return
	}
	a.modInputs = paths
	a.showModInputs(paths)
}

func (a *app) chooseOutputDir(edit *walk.LineEdit) {
	current := ""
	if edit != nil {
		current = edit.Text()
	}
	dlg := &walk.FileDialog{Title: "选择输出位置", InitialDirPath: initialDir(current)}
	ok, err := dlg.ShowBrowseFolder(a.mw)
	if err != nil {
		walk.MsgBox(a.mw, "选择失败", err.Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
		return
	}
	if ok {
		_ = edit.SetText(dlg.FilePath)
		if edit == a.packOut {
			a.updatePackPreview()
		} else {
			a.updateModPreview()
		}
	}
}

func (a *app) showModInputs(paths []string) {
	if len(paths) == 1 {
		_ = a.modPaths.SetText(paths[0])
	} else {
		_ = a.modPaths.SetText(fmt.Sprintf("已选择 %d 个来源：\r\n%s", len(paths), strings.Join(paths, "\r\n")))
	}
}

func (a *app) onDropFiles(files []string) {
	if a.busy || len(files) == 0 {
		return
	}
	if a.tabs.CurrentIndex() == 0 {
		if len(files) > 1 {
			walk.MsgBox(a.mw, "一次只能转换一个整合包", "请只拖入一个整合包 ZIP 或文件夹。", walk.MsgBoxOK|walk.MsgBoxIconInformation)
			return
		}
		_ = a.packPath.SetText(files[0])
		a.startPackScan()
		return
	}
	a.modInputs = append([]string(nil), files...)
	a.showModInputs(a.modInputs)
	a.startModsScan()
}

func (a *app) openOutput() {
	if a.lastOutput == "" {
		return
	}
	st, err := os.Stat(a.lastOutput)
	if err != nil {
		walk.MsgBox(a.mw, "找不到输出", err.Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
		return
	}
	var cmd *exec.Cmd
	if st.IsDir() {
		cmd = exec.Command("explorer.exe", a.lastOutput)
	} else {
		cmd = exec.Command("explorer.exe", "/select,"+a.lastOutput)
	}
	if err := cmd.Start(); err != nil {
		walk.MsgBox(a.mw, "无法打开", err.Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
	}
}

func (a *app) styleModCell(model *modTableModel, style *walk.CellStyle) {
	row := style.Row()
	if row < 0 || row >= len(model.rows) {
		return
	}
	item := model.rows[row]
	if item.Checked {
		style.BackgroundColor = walk.RGB(233, 247, 238)
	}
	switch style.Col() {
	case 1:
		if item.Mod.Conflict != "" {
			style.TextColor = walk.RGB(190, 40, 40)
			break
		}
		switch item.Mod.Side {
		case core.SideClient:
			style.TextColor = walk.RGB(0, 122, 82)
		case core.SideServer:
			style.TextColor = walk.RGB(36, 86, 170)
		case core.SideBoth:
			style.TextColor = walk.RGB(75, 85, 82)
		default:
			style.TextColor = walk.RGB(170, 100, 0)
		}
	}
}

func fallbackText(s string) string {
	if strings.TrimSpace(s) == "" {
		return "未知"
	}
	return s
}

func defaultOutputDir() string {
	home, err := os.UserHomeDir()
	if err != nil {
		return "."
	}
	for _, name := range []string{"Desktop", "桌面", "Downloads", "下载"} {
		path := filepath.Join(home, name)
		if st, err := os.Stat(path); err == nil && st.IsDir() {
			return path
		}
	}
	return home
}

func initialDir(current string) string {
	current = strings.TrimSpace(current)
	if current != "" {
		if st, err := os.Stat(current); err == nil {
			if st.IsDir() {
				return current
			}
			return filepath.Dir(current)
		}
		if filepath.Ext(current) != "" {
			return filepath.Dir(current)
		}
	}
	return defaultOutputDir()
}

func (a *app) confirmKeepSelected(model *modTableModel, table *walk.TableView, keep bool) {
	if table == nil || model == nil {
		return
	}
	indexes := table.SelectedIndexes()
	if len(indexes) == 0 && table.CurrentIndex() >= 0 {
		indexes = []int{table.CurrentIndex()}
	}
	if len(indexes) == 0 {
		walk.MsgBox(a.mw, "未选择 Mod", "请先在表格中选中要标记的行。", walk.MsgBoxOK|walk.MsgBoxIconInformation)
		return
	}
	if keep {
		model.ConfirmKeep(indexes)
	} else {
		model.UnconfirmKeep(indexes)
	}
	a.updateModPreview()
	a.updatePackPreview()
}
