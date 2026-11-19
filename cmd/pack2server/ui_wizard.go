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

	installCore  *walk.CheckBox
	autoDownload *walk.CheckBox
	loader       *walk.ComboBox
	loaderVer    *walk.LineEdit
	mcVer        *walk.LineEdit
	installer    *walk.LineEdit
	javaPath     *walk.LineEdit

	memMin       *walk.LineEdit
	memMax       *walk.LineEdit
	port         *walk.LineEdit
	motd         *walk.LineEdit
	maxPlayers   *walk.LineEdit
	viewDistance *walk.LineEdit
	simDistance  *walk.LineEdit
	levelName    *walk.LineEdit
	difficulty   *walk.ComboBox
	gamemode     *walk.ComboBox

	onlineMode   *walk.CheckBox
	allowFlight  *walk.CheckBox
	whiteList    *walk.CheckBox
	pvp          *walk.CheckBox
	commandBlock *walk.CheckBox
	properties   map[string]string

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
	for key, value := range settings.Properties {
		properties[key] = value
	}
	w := &serverWizard{app: a, pack: a.pack, settings: &settings, properties: properties}
	loaders := []string{"Forge", "NeoForge", "Fabric", "Quilt", "不安装"}
	loaderIndex := 4
	for i, name := range loaders {
		if strings.EqualFold(name, a.pack.Loader) {
			loaderIndex = i
			break
		}
	}
	install := loaderIndex != 4
	var dlg *walk.Dialog
	var startBtn, cancelBtn *walk.PushButton
	err := d.Dialog{
		AssignTo:      &dlg,
		Title:         "下一步：配置服务端",
		Size:          d.Size{Width: 820, Height: 760},
		MinSize:       d.Size{Width: 720, Height: 640},
		DefaultButton: &startBtn,
		CancelButton:  &cancelBtn,
		Layout:        d.VBox{Margins: d.Margins{Left: 14, Top: 12, Right: 14, Bottom: 10}, Spacing: 8},
		Children: []d.Widget{
			d.GroupBox{
				Title:  "1  服务端核心",
				Layout: d.VBox{Margins: d.Margins{Left: 10, Top: 8, Right: 10, Bottom: 8}, Spacing: 6},
				Children: []d.Widget{
					row(
						d.CheckBox{AssignTo: &w.installCore, Text: "安装服务端核心（需要 Java）", Checked: install, OnCheckedChanged: func() { w.updateCoreEnabled() }},
						d.CheckBox{AssignTo: &w.autoDownload, Text: "自动下载官方安装器", Checked: true},
					),
					row(
						d.Label{Text: "加载器", MinSize: d.Size{Width: 68}},
						d.ComboBox{AssignTo: &w.loader, Model: loaders, CurrentIndex: loaderIndex, MinSize: d.Size{Width: 130}},
						d.Label{Text: "Minecraft 版本", MinSize: d.Size{Width: 100}},
						d.LineEdit{AssignTo: &w.mcVer, Text: a.pack.MinecraftVersion, MinSize: d.Size{Width: 100}},
						d.Label{Text: "加载器版本", MinSize: d.Size{Width: 92}},
						d.LineEdit{AssignTo: &w.loaderVer, Text: a.pack.LoaderVersion, MinSize: d.Size{Width: 120}},
					),
					row(
						d.Label{Text: "安装器", MinSize: d.Size{Width: 68}},
						d.LineEdit{AssignTo: &w.installer, CueBanner: "留空则自动下载官方安装器", StretchFactor: 1},
						d.PushButton{Text: "浏览...", MinSize: d.Size{Width: 74}, OnClicked: w.chooseInstaller},
						d.Label{Text: "Java", MinSize: d.Size{Width: 46}},
						d.LineEdit{AssignTo: &w.javaPath, CueBanner: "留空使用 PATH 中的 java", MinSize: d.Size{Width: 180}},
						d.PushButton{Text: "浏览...", MinSize: d.Size{Width: 74}, OnClicked: w.chooseJava},
					),
					d.Label{Text: "自动安装会调用 java -jar 安装器，需要能访问加载器官网；手动修改版本时会有二次确认。", TextColor: walk.RGB(92, 104, 100), EllipsisMode: d.EllipsisEnd},
				},
			},
			d.GroupBox{
				Title:  "2  内存配置",
				Layout: d.VBox{Margins: d.Margins{Left: 10, Top: 8, Right: 10, Bottom: 8}, Spacing: 6},
				Children: []d.Widget{
					row(
						d.Label{Text: "最小内存", MinSize: d.Size{Width: 68}},
						d.LineEdit{AssignTo: &w.memMin, Text: "4G", MinSize: d.Size{Width: 90}},
						d.Label{Text: "最大内存", MinSize: d.Size{Width: 68}},
						d.LineEdit{AssignTo: &w.memMax, Text: "4G", MinSize: d.Size{Width: 90}},
						d.Label{Text: "格式示例：512M / 4G / 8G；不要超过宿主机可用内存。", TextColor: walk.RGB(92, 104, 100), StretchFactor: 1, EllipsisMode: d.EllipsisEnd},
					),
				},
			},
			d.GroupBox{
				Title:  "3  服务器配置与规则",
				Layout: d.VBox{Margins: d.Margins{Left: 10, Top: 8, Right: 10, Bottom: 8}, Spacing: 6},
				Children: []d.Widget{
					row(
						d.Label{Text: "端口", MinSize: d.Size{Width: 68}},
						d.LineEdit{AssignTo: &w.port, Text: fmt.Sprint(settings.Port), MinSize: d.Size{Width: 80}},
						d.Label{Text: "最大玩家", MinSize: d.Size{Width: 68}},
						d.LineEdit{AssignTo: &w.maxPlayers, Text: fmt.Sprint(settings.MaxPlayers), MinSize: d.Size{Width: 70}},
						d.Label{Text: "视距", MinSize: d.Size{Width: 46}},
						d.LineEdit{AssignTo: &w.viewDistance, Text: fmt.Sprint(settings.ViewDistance), MinSize: d.Size{Width: 55}},
						d.Label{Text: "模拟距离", MinSize: d.Size{Width: 68}},
						d.LineEdit{AssignTo: &w.simDistance, Text: fmt.Sprint(settings.SimulationDistance), MinSize: d.Size{Width: 55}},
					),
					row(
						d.Label{Text: "服务器描述", MinSize: d.Size{Width: 68}},
						d.LineEdit{AssignTo: &w.motd, Text: settings.MOTD, StretchFactor: 1},
					),
					row(
						d.Label{Text: "世界名称", MinSize: d.Size{Width: 68}},
						d.LineEdit{AssignTo: &w.levelName, Text: settings.LevelName, MinSize: d.Size{Width: 160}},
						d.Label{Text: "难度", MinSize: d.Size{Width: 46}},
						d.ComboBox{AssignTo: &w.difficulty, Model: []string{"peaceful", "easy", "normal", "hard"}, CurrentIndex: difficultyIndex(settings.Difficulty), MinSize: d.Size{Width: 110}},
						d.Label{Text: "游戏模式", MinSize: d.Size{Width: 68}},
						d.ComboBox{AssignTo: &w.gamemode, Model: []string{"survival", "creative", "adventure", "spectator"}, CurrentIndex: gamemodeIndex(settings.Gamemode), MinSize: d.Size{Width: 110}},
					),
					row(
						d.CheckBox{AssignTo: &w.onlineMode, Text: "正版验证 online-mode", Checked: settings.OnlineMode},
						d.CheckBox{AssignTo: &w.allowFlight, Text: "允许飞行 allow-flight", Checked: settings.AllowFlight},
						d.CheckBox{AssignTo: &w.whiteList, Text: "白名单 white-list", Checked: settings.WhiteList},
						d.CheckBox{AssignTo: &w.pvp, Text: "PVP", Checked: settings.PVP},
						d.CheckBox{AssignTo: &w.commandBlock, Text: "命令方块", Checked: settings.CommandBlocks},
					),
					row(
						d.PushButton{Text: "编辑全部 server.properties...", MinSize: d.Size{Width: 210}, OnClicked: w.openProperties},
						d.Label{Text: "上面是快捷设置；点击这里可编辑完整键值表，包括 RCON、资源包、网络、性能等全部属性。", TextColor: walk.RGB(92, 104, 100), StretchFactor: 1, EllipsisMode: d.EllipsisEnd},
					),
				},
			},
			row(
				d.Label{Text: "生成后会写入 server.properties 和 user_jvm_args.txt。", TextColor: walk.RGB(92, 104, 100), StretchFactor: 1, EllipsisMode: d.EllipsisEnd},
				d.PushButton{AssignTo: &cancelBtn, Text: "取消", MinSize: d.Size{Width: 82}, OnClicked: func() { dlg.Cancel() }},
				d.PushButton{AssignTo: &startBtn, Text: "开始生成", MinSize: d.Size{Width: 110}, OnClicked: func() { w.submit(dlg) }},
			),
		},
	}.Create(a.mw)
	if err != nil {
		walk.MsgBox(a.mw, "打开向导失败", err.Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
		return
	}
	w.updateCoreEnabled()
	if dlg.Run() != walk.DlgCmdOK || !w.accepted {
		return
	}
	a.startConvertPackWith(w.settings, w.coreOpts)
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

func (w *serverWizard) openProperties() {
	w.properties = w.currentProperties()
	values, ok := w.app.openPropertyEditor(w.properties)
	if !ok {
		return
	}
	w.properties = values
	w.syncBasicFields()
}

func (w *serverWizard) currentProperties() map[string]string {
	values := core.DefaultServerPropertyValues()
	for key, value := range w.properties {
		values[key] = value
	}
	set := func(key, value string) { values[key] = strings.TrimSpace(value) }
	set("server-port", w.port.Text())
	set("motd", w.motd.Text())
	set("max-players", w.maxPlayers.Text())
	set("online-mode", boolText(w.onlineMode.Checked()))
	set("allow-flight", boolText(w.allowFlight.Checked()))
	set("white-list", boolText(w.whiteList.Checked()))
	set("pvp", boolText(w.pvp.Checked()))
	set("enable-command-block", boolText(w.commandBlock.Checked()))
	set("difficulty", difficultyValue(w.difficulty.CurrentIndex()))
	set("view-distance", w.viewDistance.Text())
	set("simulation-distance", w.simDistance.Text())
	set("level-name", w.levelName.Text())
	set("gamemode", gamemodeValue(w.gamemode.CurrentIndex()))
	return values
}

func (w *serverWizard) syncBasicFields() {
	if w.port == nil {
		return
	}
	if v, ok := w.properties["server-port"]; ok {
		_ = w.port.SetText(v)
	}
	if v, ok := w.properties["motd"]; ok {
		_ = w.motd.SetText(v)
	}
	if v, ok := w.properties["max-players"]; ok {
		_ = w.maxPlayers.SetText(v)
	}
	if v, ok := w.properties["view-distance"]; ok {
		_ = w.viewDistance.SetText(v)
	}
	if v, ok := w.properties["simulation-distance"]; ok {
		_ = w.simDistance.SetText(v)
	}
	if v, ok := w.properties["level-name"]; ok {
		_ = w.levelName.SetText(v)
	}
	if v, ok := w.properties["online-mode"]; ok {
		w.onlineMode.SetChecked(boolValue(v))
	}
	if v, ok := w.properties["allow-flight"]; ok {
		w.allowFlight.SetChecked(boolValue(v))
	}
	if v, ok := w.properties["white-list"]; ok {
		w.whiteList.SetChecked(boolValue(v))
	}
	if v, ok := w.properties["pvp"]; ok {
		w.pvp.SetChecked(boolValue(v))
	}
	if v, ok := w.properties["enable-command-block"]; ok {
		w.commandBlock.SetChecked(boolValue(v))
	}
	if v, ok := w.properties["difficulty"]; ok {
		_ = w.difficulty.SetCurrentIndex(difficultyIndex(v))
	}
	if v, ok := w.properties["gamemode"]; ok {
		_ = w.gamemode.SetCurrentIndex(gamemodeIndex(v))
	}
}

func boolText(value bool) string {
	if value {
		return "true"
	}
	return "false"
}

func (w *serverWizard) submit(dlg *walk.Dialog) {
	w.settings = &core.ServerSettings{
		MemoryMin:          strings.TrimSpace(w.memMin.Text()),
		MemoryMax:          strings.TrimSpace(w.memMax.Text()),
		Port:               parseIntOrZero(w.port.Text()),
		MOTD:               strings.TrimSpace(w.motd.Text()),
		MaxPlayers:         parseIntOrZero(w.maxPlayers.Text()),
		OnlineMode:         w.onlineMode.Checked(),
		AllowFlight:        w.allowFlight.Checked(),
		WhiteList:          w.whiteList.Checked(),
		PVP:                w.pvp.Checked(),
		CommandBlocks:      w.commandBlock.Checked(),
		Difficulty:         difficultyValue(w.difficulty.CurrentIndex()),
		ViewDistance:       parseIntOrZero(w.viewDistance.Text()),
		SimulationDistance: parseIntOrZero(w.simDistance.Text()),
		LevelName:          strings.TrimSpace(w.levelName.Text()),
		Gamemode:           gamemodeValue(w.gamemode.CurrentIndex()),
	}
	w.settings.Properties = w.currentProperties()
	if err := w.settings.Validate(); err != nil {
		walk.MsgBox(w.app.mw, "设置不正确", err.Error(), walk.MsgBoxOK|walk.MsgBoxIconWarning)
		return
	}
	if w.installCore.Checked() {
		loader := ""
		if w.loader.CurrentIndex() >= 0 {
			loader = []string{"Forge", "NeoForge", "Fabric", "Quilt", "不安装"}[w.loader.CurrentIndex()]
		}
		if loader == "" || loader == "不安装" {
			walk.MsgBox(w.app.mw, "核心未选择", "已勾选安装核心，但加载器是“不安装”。", walk.MsgBoxOK|walk.MsgBoxIconWarning)
			return
		}
		loaderVersion := strings.TrimSpace(w.loaderVer.Text())
		mcVersion := strings.TrimSpace(w.mcVer.Text())
		if !strings.EqualFold(loader, w.pack.Loader) || loaderVersion != w.pack.LoaderVersion || mcVersion != w.pack.MinecraftVersion {
			if walk.MsgBox(w.app.mw, "确认手动选择",
				fmt.Sprintf("检测到你的整合包是：\n%s %s / Minecraft %s\n\n你手动选择的是：\n%s %s / Minecraft %s\n\n版本不匹配可能导致服务端启动失败，确认继续吗？", w.pack.Loader, w.pack.LoaderVersion, w.pack.MinecraftVersion, loader, loaderVersion, mcVersion),
				walk.MsgBoxYesNo|walk.MsgBoxIconWarning) != walk.DlgCmdYes {
				return
			}
		}
		installer := strings.TrimSpace(w.installer.Text())
		if !w.autoDownload.Checked() && installer == "" {
			walk.MsgBox(w.app.mw, "缺少安装器", "已关闭自动下载，请选择服务端安装器，或重新勾选自动下载。", walk.MsgBoxOK|walk.MsgBoxIconWarning)
			return
		}
		w.coreOpts = &core.CoreInstallOptions{
			Install:          true,
			AutoDownload:     w.autoDownload.Checked(),
			Loader:           loader,
			LoaderVersion:    loaderVersion,
			MinecraftVersion: mcVersion,
			InstallerPath:    installer,
			JavaPath:         strings.TrimSpace(w.javaPath.Text()),
		}
	} else {
		w.coreOpts = nil
	}
	w.accepted = true
	dlg.Accept()
}

func (w *serverWizard) chooseInstaller() {
	dlg := &walk.FileDialog{Title: "选择服务端核心安装器", Filter: "Java 安装器 (*.jar)|*.jar|所有文件 (*.*)|*.*"}
	ok, err := dlg.ShowOpen(w.app.mw)
	if err != nil {
		walk.MsgBox(w.app.mw, "选择失败", err.Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
		return
	}
	if ok {
		_ = w.installer.SetText(dlg.FilePath)
	}
}

func (w *serverWizard) chooseJava() {
	dlg := &walk.FileDialog{Title: "选择 java.exe", Filter: "java.exe|java.exe|所有文件 (*.*)|*.*"}
	ok, err := dlg.ShowOpen(w.app.mw)
	if err != nil {
		walk.MsgBox(w.app.mw, "选择失败", err.Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
		return
	}
	if ok {
		_ = w.javaPath.SetText(dlg.FilePath)
	}
}

func difficultyIndex(value string) int {
	for i, item := range []string{"peaceful", "easy", "normal", "hard"} {
		if strings.EqualFold(item, value) {
			return i
		}
	}
	return 2
}

func gamemodeIndex(value string) int {
	for i, item := range []string{"survival", "creative", "adventure", "spectator"} {
		if strings.EqualFold(item, value) {
			return i
		}
	}
	return 0
}

func difficultyValue(index int) string {
	values := []string{"peaceful", "easy", "normal", "hard"}
	if index < 0 || index >= len(values) {
		return "normal"
	}
	return values[index]
}

func gamemodeValue(index int) string {
	values := []string{"survival", "creative", "adventure", "spectator"}
	if index < 0 || index >= len(values) {
		return "survival"
	}
	return values[index]
}

func parseIntOrZero(text string) int {
	n, _ := strconv.Atoi(strings.TrimSpace(text))
	return n
}
