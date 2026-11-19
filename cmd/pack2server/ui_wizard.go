//go:build windows
// +build windows

package main

import (
	"fmt"
	"strconv"
	"strings"

	"github.com/lxn/walk"
	d "github.com/lxn/walk/declarative"

	"pack2server/internal/core"
)

type serverWizard struct {
	app  *app
	pack *core.Pack

	dlg  *walk.Dialog
	tabs *walk.TabWidget

	installCore  *walk.CheckBox
	autoDownload *walk.CheckBox
	loader       *walk.ComboBox
	loaderVer    *walk.LineEdit
	mcVer        *walk.LineEdit
	installer    *walk.LineEdit
	javaPath     *walk.LineEdit

	memMin      *walk.LineEdit
	memMax      *walk.LineEdit
	memMinState *walk.Label
	memMaxState *walk.Label

	propModel  *propertyTableModel
	propTable  *walk.TableView
	propValue  *walk.LineEdit
	propChoice *walk.ComboBox
	propState  *walk.Label
	motdColor  *walk.ComboBox

	summary  *walk.Label
	settings *core.ServerSettings
	coreOpts *core.CoreInstallOptions
	accepted bool
}

func (a *app) openServerWizard() {
	if a.busy {
		return
	}
	if a.pack == nil {
		walk.MsgBox(a.mw, "尚未扫描", "请先选择整合包并点击“扫描分析”。", walk.MsgBoxOK|walk.MsgBoxIconInformation)
		return
	}
	settings := a.pack.ExistingServerSettings()
	properties := core.DefaultServerPropertyValues()
	if _, exists := settings.Properties["server-port"]; !exists && a.settings.DefaultPort > 0 {
		properties["server-port"] = strconv.Itoa(a.settings.DefaultPort)
	}
	for key, value := range settings.Properties {
		properties[key] = value
	}
	model := &propertyTableModel{}
	model.Reset(properties)
	loaders := []string{"Forge", "NeoForge", "Fabric", "Quilt", "不安装"}
	loaderIndex := 4
	for i, name := range loaders {
		if strings.EqualFold(name, a.pack.Loader) {
			loaderIndex = i
			break
		}
	}
	install := loaderIndex != 4
	if a.defaultOutputDir == "" {
		a.defaultOutputDir = defaultOutputDir()
	}
	w := &serverWizard{app: a, pack: a.pack, propModel: model, settings: &settings}
	var dlg *walk.Dialog
	var nextBtn, backBtn, startBtn, cancelBtn *walk.PushButton

	pageConfig := d.TabPage{
		Title:  "2  服务端配置",
		Layout: d.VBox{Margins: d.Margins{Left: 14, Top: 12, Right: 14, Bottom: 10}, Spacing: 8},
		Children: []d.Widget{
			d.GroupBox{
				Title:  "内存配置",
				Layout: d.VBox{Margins: d.Margins{Left: 10, Top: 8, Right: 10, Bottom: 8}, Spacing: 6},
				Children: []d.Widget{
					row(
						d.Label{Text: "最小内存", MinSize: d.Size{Width: 68}},
						d.LineEdit{AssignTo: &w.memMin, Text: a.settings.DefaultMemoryMin, MinSize: d.Size{Width: 100}, OnTextChanged: func() { w.updateMemoryState() }},
						d.Label{AssignTo: &w.memMinState, Text: "默认", MinSize: d.Size{Width: 46}, TextColor: uiHintColor},
						d.Label{Text: "最大内存", MinSize: d.Size{Width: 68}},
						d.LineEdit{AssignTo: &w.memMax, Text: a.settings.DefaultMemoryMax, MinSize: d.Size{Width: 100}, OnTextChanged: func() { w.updateMemoryState() }},
						d.Label{AssignTo: &w.memMaxState, Text: "默认", MinSize: d.Size{Width: 46}, TextColor: uiHintColor},
						d.Label{Text: "格式：512M / 4G / 8G；不要超过宿主机可用内存。", TextColor: uiHintColor, StretchFactor: 1, EllipsisMode: d.EllipsisEnd},
					),
				},
			},
			d.GroupBox{
				Title:  "服务端核心",
				Layout: d.VBox{Margins: d.Margins{Left: 10, Top: 8, Right: 10, Bottom: 8}, Spacing: 6},
				Children: []d.Widget{
					row(
						d.CheckBox{AssignTo: &w.installCore, Text: "安装服务端核心（需要 Java）", Checked: install, OnCheckedChanged: func() { w.updateCoreEnabled() }},
						d.CheckBox{AssignTo: &w.autoDownload, Text: "自动下载官方安装器", Checked: a.settings.DefaultAutoDownload},
						d.Label{Text: "自动安装需要 Java 17/21 和网络连接。", TextColor: uiHintColor, StretchFactor: 1, EllipsisMode: d.EllipsisEnd},
					),
					row(
						d.Label{Text: "加载器", MinSize: d.Size{Width: 68}},
						d.ComboBox{AssignTo: &w.loader, Model: loaders, CurrentIndex: loaderIndex, MinSize: d.Size{Width: 130}},
						d.Label{Text: "Minecraft 版本", MinSize: d.Size{Width: 100}},
						d.LineEdit{AssignTo: &w.mcVer, Text: a.pack.MinecraftVersion, MinSize: d.Size{Width: 95}},
						d.Label{Text: "加载器版本", MinSize: d.Size{Width: 92}},
						d.LineEdit{AssignTo: &w.loaderVer, Text: a.pack.LoaderVersion, MinSize: d.Size{Width: 115}},
					),
					row(
						d.Label{Text: "安装器", MinSize: d.Size{Width: 68}},
						d.LineEdit{AssignTo: &w.installer, CueBanner: "留空则自动下载官方安装器", StretchFactor: 1},
						d.PushButton{Text: "浏览...", MinSize: d.Size{Width: 74}, OnClicked: w.chooseInstaller},
						d.PushButton{Text: "下载页", MinSize: d.Size{Width: 74}, OnClicked: w.openInstallerPage},
						d.Label{Text: "Java", MinSize: d.Size{Width: 42}},
						d.LineEdit{AssignTo: &w.javaPath, Text: a.settings.JavaPath, CueBanner: "留空使用 PATH 中的 java", MinSize: d.Size{Width: 170}},
						d.PushButton{Text: "浏览...", MinSize: d.Size{Width: 74}, OnClicked: w.chooseJava},
					),
					row(
						d.Label{Text: "下载超时：点「网络设置」填写 HTTP 代理，或点「下载页」手动下载后在「安装器」中选择本地文件。", TextColor: uiHintColor, StretchFactor: 1, EllipsisMode: d.EllipsisEnd},
						d.PushButton{Text: "网络设置", MinSize: d.Size{Width: 90}, OnClicked: a.openSettings},
					),
				},
			},
			d.GroupBox{
				Title:  "服务器配置与规则",
				Layout: d.VBox{Margins: d.Margins{Left: 10, Top: 8, Right: 10, Bottom: 8}, Spacing: 6},
				Children: []d.Widget{
					d.TableView{
						AssignTo:            &w.propTable,
						Model:               w.propModel,
						AlternatingRowBG:    true,
						ColumnsOrderable:    false,
						ColumnsSizable:      true,
						LastColumnStretched: true,
						CustomRowHeight:     24,
						MinSize:             d.Size{Height: 260},
						StretchFactor:       1,
						Columns: []d.TableViewColumn{
							{Title: "属性", Width: 210},
							{Title: "当前值", Width: 170},
							{Title: "类型", Width: 65},
							{Title: "状态", Width: 70},
							{Title: "说明", Width: 420},
						},
						OnCurrentIndexChanged: func() { w.loadProperty() },
					},
					row(
						d.Label{Text: "当前值", MinSize: d.Size{Width: 56}},
						d.LineEdit{AssignTo: &w.propValue, StretchFactor: 1},
						d.ComboBox{AssignTo: &w.propChoice, MinSize: d.Size{Width: 180}},
						d.PushButton{Text: "应用值", MinSize: d.Size{Width: 84}, OnClicked: func() { w.applyProperty(false) }},
						d.PushButton{Text: "恢复默认", MinSize: d.Size{Width: 88}, OnClicked: func() { w.resetProperty() }},
						d.PushButton{Text: "新增自定义键", MinSize: d.Size{Width: 112}, OnClicked: func() { a.addCustomProperty(dlg, w.propModel) }},
					),
					row(
						d.Label{Text: "MOTD 颜色", MinSize: d.Size{Width: 70}},
						d.ComboBox{AssignTo: &w.motdColor, Model: motdColorNames(), MinSize: d.Size{Width: 130}},
						d.PushButton{Text: "应用颜色", MinSize: d.Size{Width: 88}, OnClicked: func() { w.applyMOTDColor() }},
						d.Label{Text: "选中 motd 属性后使用；会给描述加上 Minecraft 颜色代码。", TextColor: uiHintColor, StretchFactor: 1, EllipsisMode: d.EllipsisEnd},
					),
					d.Label{AssignTo: &w.propState, Text: "选择上方属性后修改；布尔值和固定选项使用下拉选择，端口、描述等自定义值使用输入框。", TextColor: uiHintColor, StretchFactor: 1, EllipsisMode: d.EllipsisEnd},
				},
			},
			row(
				d.Label{Text: "内存和配置会写入 user_jvm_args.txt 与 server.properties。", TextColor: uiHintColor, StretchFactor: 1, EllipsisMode: d.EllipsisEnd},
				d.PushButton{AssignTo: &nextBtn, Text: "下一步：概览与输出", MinSize: d.Size{Width: 190}, OnClicked: func() {
					if !w.applyProperty(false) {
						return
					}
					w.tabs.SetCurrentIndex(1)
				}},
			),
		},
	}

	pageOutput := d.TabPage{
		Title:  "3  概览与输出",
		Layout: d.VBox{Margins: d.Margins{Left: 14, Top: 12, Right: 14, Bottom: 10}, Spacing: 8},
		Children: []d.Widget{
			d.GroupBox{
				Title:  "概览",
				Layout: d.VBox{Margins: d.Margins{Left: 10, Top: 8, Right: 10, Bottom: 8}, Spacing: 6},
				Children: []d.Widget{
					d.Label{AssignTo: &w.summary, Text: "正在准备概览...", MinSize: d.Size{Height: 85}},
				},
			},
			d.GroupBox{
				Title:  "输出设置",
				Layout: d.VBox{Margins: d.Margins{Left: 10, Top: 8, Right: 10, Bottom: 8}, Spacing: 6},
				Children: []d.Widget{
					row(
						d.Label{Text: "输出位置", MinSize: d.Size{Width: 62}},
						d.LineEdit{AssignTo: &a.packOut, Text: a.defaultOutputDir, StretchFactor: 1, OnTextChanged: a.updatePackPreview},
						d.PushButton{Text: "浏览...", MinSize: d.Size{Width: 82}, OnClicked: func() { a.chooseOutputDir(a.packOut) }},
					),
					row(
						d.Label{Text: "包名", MinSize: d.Size{Width: 62}},
						d.LineEdit{AssignTo: &a.packName, Text: "ServerFiles", MinSize: d.Size{Width: 180}, MaxLength: 100, OnTextChanged: a.updatePackPreview},
						d.CheckBox{AssignTo: &a.packAddVersion, Text: "添加版本号", OnCheckedChanged: func() { a.toggleVersion(a.packAddVersion, a.packVersion); a.updatePackPreview() }},
						d.LineEdit{AssignTo: &a.packVersion, Text: "1.0.0", MinSize: d.Size{Width: 96}, MaxLength: 40, OnTextChanged: a.updatePackPreview},
						d.Label{AssignTo: &a.packPreview, Text: "输出：ServerFiles.zip", StretchFactor: 1, TextColor: uiHintColor, EllipsisMode: d.EllipsisEnd},
					),
					row(
						d.Label{Text: "格式", MinSize: d.Size{Width: 62}},
						d.ComboBox{AssignTo: &a.packFormat, Model: []string{"ZIP 压缩包（推荐）", "文件夹"}, CurrentIndex: 0, MinSize: d.Size{Width: 190}, OnCurrentIndexChanged: a.updatePackPreview},
						d.CheckBox{AssignTo: &a.packClean, Text: "清理客户端资源", Checked: true},
						d.CheckBox{AssignTo: &a.packScripts, Text: "生成启动脚本", Checked: true},
						d.CheckBox{AssignTo: &a.packServerCfg, Text: "生成 server.properties / eula / 内存参数", Checked: true},
					),
				},
			},
			row(
				d.Label{Text: "首次启动前请备份；自动识别不可能覆盖所有 Mod。", TextColor: uiHintColor, StretchFactor: 1, EllipsisMode: d.EllipsisEnd},
				d.PushButton{AssignTo: &backBtn, Text: "上一步", MinSize: d.Size{Width: 82}, OnClicked: func() { w.tabs.SetCurrentIndex(0) }},
				d.PushButton{AssignTo: &startBtn, Text: "开始输出生成", MinSize: d.Size{Width: 150, Height: 34}, OnClicked: func() { w.finish(dlg) }},
			),
		},
	}

	if err := (d.Dialog{
		AssignTo:     &dlg,
		Title:        "Pack2Server 转换向导",
		Size:         d.Size{Width: 1000, Height: 780},
		MinSize:      d.Size{Width: 900, Height: 700},
		CancelButton: &cancelBtn,
		Layout:       d.VBox{Margins: d.Margins{Left: 10, Top: 10, Right: 10, Bottom: 8}, Spacing: 6},
		Children: []d.Widget{
			d.TabWidget{AssignTo: &w.tabs, StretchFactor: 1, Pages: []d.TabPage{pageConfig, pageOutput}},
			row(
				d.Label{Text: "步骤：选择 Mod → 服务端配置 → 概览与输出", TextColor: uiHintColor, StretchFactor: 1, EllipsisMode: d.EllipsisEnd},
				d.PushButton{AssignTo: &cancelBtn, Text: "取消", MinSize: d.Size{Width: 82}, OnClicked: func() { dlg.Cancel() }},
			),
		},
	}).Create(a.mw); err != nil {
		walk.MsgBox(a.mw, "打开转换向导失败", err.Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
		return
	}
	w.dlg = dlg
	applyThemeToContent(w.tabs)
	w.tabs.CurrentIndexChanged().Attach(func() {
		if w.tabs.CurrentIndex() == 1 {
			w.updateSummary()
		}
	})
	w.updateCoreEnabled()
	w.updateMemoryState()
	a.toggleVersion(a.packAddVersion, a.packVersion)
	if len(w.propModel.rows) > 0 {
		_ = w.propTable.SetCurrentIndex(0)
		w.loadProperty()
	}
	a.updatePackPreview()
	code := dlg.Run()
	a.clearPackWizardControls()
	if code != walk.DlgCmdOK || !w.accepted {
		return
	}
}

func (w *serverWizard) updateCoreEnabled() {
	if w.installCore == nil {
		return
	}
	enabled := w.installCore.Checked()
	if w.loader != nil {
		w.loader.SetEnabled(enabled)
	}
	if w.loaderVer != nil {
		w.loaderVer.SetEnabled(enabled)
	}
	if w.mcVer != nil {
		w.mcVer.SetEnabled(enabled)
	}
	if w.autoDownload != nil {
		w.autoDownload.SetEnabled(enabled)
	}
	if w.installer != nil {
		w.installer.SetEnabled(enabled)
	}
	if w.javaPath != nil {
		w.javaPath.SetEnabled(enabled)
	}
}

func (w *serverWizard) updateMemoryState() {
	w.setMemoryState(w.memMin, w.memMinState)
	w.setMemoryState(w.memMax, w.memMaxState)
}

func (w *serverWizard) setMemoryState(edit *walk.LineEdit, label *walk.Label) {
	if edit == nil || label == nil {
		return
	}
	if strings.TrimSpace(edit.Text()) == "4G" {
		_ = label.SetText("默认")
	} else {
		_ = label.SetText("已修改")
	}
}

func (w *serverWizard) loadProperty() {
	if w.propTable == nil || w.propValue == nil || w.propChoice == nil || w.propState == nil {
		return
	}
	idx := w.propTable.CurrentIndex()
	if idx < 0 || idx >= len(w.propModel.rows) {
		return
	}
	row := w.propModel.rows[idx]
	isChoice := row.Prop.Type == "bool" || row.Prop.Type == "enum"
	if isChoice {
		w.propValue.SetVisible(false)
		w.propChoice.SetVisible(true)
		if row.Prop.Type == "bool" {
			_ = w.propChoice.SetModel([]string{"是", "否"})
			if row.Value == "true" {
				_ = w.propChoice.SetCurrentIndex(0)
			} else {
				_ = w.propChoice.SetCurrentIndex(1)
			}
		} else {
			_ = w.propChoice.SetModel(row.Prop.Options)
			_ = w.propChoice.SetCurrentIndex(indexOf(row.Prop.Options, row.Value))
		}
	} else {
		w.propChoice.SetVisible(false)
		w.propValue.SetVisible(true)
		_ = w.propValue.SetText(row.Value)
	}
	if w.motdColor != nil {
		w.motdColor.SetEnabled(row.Prop.Key == "motd")
	}
	status := "默认"
	if row.Custom {
		status = "自定义"
	} else if row.Value != row.Prop.Default {
		status = "已修改"
	}
	_ = w.propState.SetText(fmt.Sprintf("%s：%s · %s", row.Prop.Key, status, row.Prop.Description))
}

func (w *serverWizard) applyProperty(silent bool) bool {
	if w.propTable == nil {
		return true
	}
	idx := w.propTable.CurrentIndex()
	if idx < 0 || idx >= len(w.propModel.rows) {
		return true
	}
	row := w.propModel.rows[idx]
	value := w.propValue.Text()
	if row.Prop.Type == "bool" {
		if w.propChoice.CurrentIndex() == 0 {
			value = "true"
		} else {
			value = "false"
		}
	} else if row.Prop.Type == "enum" {
		if w.propChoice.CurrentIndex() >= 0 && w.propChoice.CurrentIndex() < len(row.Prop.Options) {
			value = row.Prop.Options[w.propChoice.CurrentIndex()]
		}
	}
	if err := w.propModel.SetValue(idx, value); err != nil {
		if !silent {
			walk.MsgBox(w.dlg, "属性值不正确", err.Error(), walk.MsgBoxOK|walk.MsgBoxIconWarning)
		}
		return false
	}
	_ = w.propTable.SetCurrentIndex(idx)
	w.loadProperty()
	return true
}

func (w *serverWizard) resetProperty() {
	idx := w.propTable.CurrentIndex()
	if idx < 0 || idx >= len(w.propModel.rows) {
		return
	}
	row := w.propModel.rows[idx]
	if row.Custom {
		return
	}
	row.Value = row.Prop.Default
	w.propModel.PublishRowsReset()
	_ = w.propTable.SetCurrentIndex(idx)
	w.loadProperty()
}

func (w *serverWizard) applyMOTDColor() {
	idx := w.propTable.CurrentIndex()
	if idx < 0 || idx >= len(w.propModel.rows) || w.propModel.rows[idx].Prop.Key != "motd" {
		walk.MsgBox(w.dlg, "请选择 motd", "请先在属性表中选中 motd，再应用颜色。", walk.MsgBoxOK|walk.MsgBoxIconInformation)
		return
	}
	presets := core.MOTDColorPresets()
	code := ""
	if w.motdColor != nil && w.motdColor.CurrentIndex() >= 0 && w.motdColor.CurrentIndex() < len(presets) {
		code = presets[w.motdColor.CurrentIndex()].Code
	}
	value := core.ApplyMOTDColor(w.propModel.rows[idx].Value, code)
	if err := w.propModel.SetValue(idx, value); err != nil {
		walk.MsgBox(w.dlg, "应用颜色失败", err.Error(), walk.MsgBoxOK|walk.MsgBoxIconWarning)
		return
	}
	_ = w.propTable.SetCurrentIndex(idx)
	w.loadProperty()
}

func motdColorNames() []string {
	presets := core.MOTDColorPresets()
	out := make([]string, 0, len(presets))
	for _, preset := range presets {
		out = append(out, preset.Name+"  §"+preset.Code)
	}
	return out
}

func (w *serverWizard) updateSummary() {
	if w.summary == nil {
		return
	}
	selected := w.app.packModel.SelectedCount()
	total := len(w.pack.Mods)
	modified := w.propModel.ModifiedCount()
	coreText := "不安装（手动放置）"
	if w.installCore != nil && w.installCore.Checked() {
		coreText = fmt.Sprintf("%s %s / Minecraft %s", w.loader.Text(), w.loaderVer.Text(), w.mcVer.Text())
	}
	format := "ZIP"
	if w.app.packFormat != nil && w.app.packFormat.CurrentIndex() == 1 {
		format = "文件夹"
	}
	_ = w.summary.SetText(fmt.Sprintf(
		"Mod：共 %d 个，将剔除 %d 个，保留 %d 个\n服务端核心：%s\n内存：%s - %s\n服务器配置：%d 项已修改（共 %d 项）\n输出格式：%s",
		total, selected, total-selected, coreText, w.memMin.Text(), w.memMax.Text(), modified, len(w.propModel.rows), format,
	))
}

func (w *serverWizard) finish(dlg *walk.Dialog) {
	if !w.applyProperty(false) {
		return
	}
	if w.installCore.Checked() {
		loader := w.loader.Text()
		if loader == "" || loader == "不安装" {
			walk.MsgBox(dlg, "核心未选择", "已勾选安装核心，但加载器是“不安装”。", walk.MsgBoxOK|walk.MsgBoxIconWarning)
			return
		}
		if !w.autoDownload.Checked() && strings.TrimSpace(w.installer.Text()) == "" {
			walk.MsgBox(dlg, "缺少安装器", "已关闭自动下载，请选择服务端安装器，或重新勾选自动下载。", walk.MsgBoxOK|walk.MsgBoxIconWarning)
			return
		}
		loaderVer := strings.TrimSpace(w.loaderVer.Text())
		mcVer := strings.TrimSpace(w.mcVer.Text())
		if !strings.EqualFold(loader, w.pack.Loader) || loaderVer != w.pack.LoaderVersion || mcVer != w.pack.MinecraftVersion {
			if walk.MsgBox(dlg, "确认手动选择",
				fmt.Sprintf("检测到你的整合包是：\n%s %s / Minecraft %s\n\n你手动选择的是：\n%s %s / Minecraft %s\n\n版本不匹配可能导致服务端启动失败，确认继续吗？", w.pack.Loader, w.pack.LoaderVersion, w.pack.MinecraftVersion, loader, loaderVer, mcVer),
				walk.MsgBoxYesNo|walk.MsgBoxIconWarning) != walk.DlgCmdYes {
				return
			}
		}
		w.coreOpts = &core.CoreInstallOptions{
			Install: true, AutoDownload: w.autoDownload.Checked(),
			Loader: loader, LoaderVersion: loaderVer, MinecraftVersion: mcVer,
			InstallerPath: strings.TrimSpace(w.installer.Text()), JavaPath: strings.TrimSpace(w.javaPath.Text()),
		}
	} else {
		w.coreOpts = nil
	}
	values := w.propModel.Values()
	s := w.settings
	s.MemoryMin = strings.TrimSpace(w.memMin.Text())
	s.MemoryMax = strings.TrimSpace(w.memMax.Text())
	s.Properties = values
	s.Port = intValue(values["server-port"], s.Port)
	s.MOTD = values["motd"]
	s.MaxPlayers = intValue(values["max-players"], s.MaxPlayers)
	s.OnlineMode = boolValue(values["online-mode"])
	s.AllowFlight = boolValue(values["allow-flight"])
	s.WhiteList = boolValue(values["white-list"])
	s.PVP = boolValue(values["pvp"])
	s.CommandBlocks = boolValue(values["enable-command-block"])
	s.Difficulty = values["difficulty"]
	s.ViewDistance = intValue(values["view-distance"], s.ViewDistance)
	s.SimulationDistance = intValue(values["simulation-distance"], s.SimulationDistance)
	s.LevelName = values["level-name"]
	s.Gamemode = values["gamemode"]
	if err := s.Validate(); err != nil {
		walk.MsgBox(dlg, "配置不正确", err.Error(), walk.MsgBoxOK|walk.MsgBoxIconWarning)
		return
	}
	w.accepted = true
	w.app.startConvertPackWith(w.settings, w.coreOpts)
	dlg.Accept()
}

func indexOf(values []string, target string) int {
	for i, value := range values {
		if value == target {
			return i
		}
	}
	return 0
}

func (w *serverWizard) chooseInstaller() {
	dlg := &walk.FileDialog{Title: "选择服务端核心安装器", Filter: "Java 安装器 (*.jar)|*.jar|所有文件 (*.*)|*.*"}
	ok, err := dlg.ShowOpen(w.dlg)
	if err != nil {
		walk.MsgBox(w.dlg, "选择失败", err.Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
		return
	}
	if ok {
		_ = w.installer.SetText(dlg.FilePath)
	}
}

func (w *serverWizard) chooseJava() {
	dlg := &walk.FileDialog{Title: "选择 java.exe", Filter: "java.exe|java.exe|所有文件 (*.*)|*.*"}
	ok, err := dlg.ShowOpen(w.dlg)
	if err != nil {
		walk.MsgBox(w.dlg, "选择失败", err.Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
		return
	}
	if ok {
		_ = w.javaPath.SetText(dlg.FilePath)
	}
}

func boolText(value bool) string {
	if value {
		return "true"
	}
	return "false"
}

func (a *app) clearPackWizardControls() {
	a.packOut = nil
	a.packName = nil
	a.packVersion = nil
	a.packAddVersion = nil
	a.packFormat = nil
	a.packPreview = nil
	a.packClean = nil
	a.packScripts = nil
	a.packServerCfg = nil
}

func (w *serverWizard) openInstallerPage() {
	loader := w.loader.Text()
	url, err := core.CoreInstallerURL(loader, strings.TrimSpace(w.mcVer.Text()), strings.TrimSpace(w.loaderVer.Text()))
	if err != nil {
		walk.MsgBox(w.dlg, "无法生成下载地址", err.Error(), walk.MsgBoxOK|walk.MsgBoxIconWarning)
		return
	}
	openExternalURL(url)
}
