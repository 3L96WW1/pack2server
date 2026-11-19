//go:build windows
// +build windows

package main

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/lxn/walk"
	d "github.com/lxn/walk/declarative"
)

func (a *app) openSettings() {
	s := a.settings
	var dlg *walk.Dialog
	var outEdit, memMin, memMax, portEdit, javaEdit, proxyEdit *walk.LineEdit
	var autoOpen, confirmOverwrite, useModrinth, autoDownload, continueWithoutCore *walk.CheckBox
	var themeCombo, javaMajor *walk.ComboBox
	var javaStatus *walk.Label
	var saveBtn, cancelBtn *walk.PushButton
	var downloadBtn, detectBtn *walk.PushButton
	themes := []string{"跟随系统", "浅色", "深色"}
	themeIndex := 0
	switch s.Theme {
	case "light":
		themeIndex = 1
	case "dark":
		themeIndex = 2
	}
	javaMajorIndex := 0
	if s.JavaPath != "" && strings.Contains(strings.ToLower(s.JavaPath), "21") {
		javaMajorIndex = 1
	}
	javaPathInitial := s.JavaPath
	if javaPathInitial == "" {
		javaPathInitial = detectJavaPath("")
	}
	if err := (d.Dialog{
		AssignTo:      &dlg,
		Title:         "Pack2Server 设置",
		Size:          d.Size{Width: 760, Height: 560},
		MinSize:       d.Size{Width: 680, Height: 500},
		DefaultButton: &saveBtn,
		CancelButton:  &cancelBtn,
		Layout:        d.VBox{Margins: d.Margins{Left: 12, Top: 10, Right: 12, Bottom: 10}, Spacing: 8},
		Children: []d.Widget{
			d.TabWidget{
				StretchFactor: 1,
				Pages: []d.TabPage{
					{
						Title:  "常规",
						Layout: d.VBox{Margins: d.Margins{Left: 12, Top: 10, Right: 12, Bottom: 8}, Spacing: 8},
						Children: []d.Widget{
							d.GroupBox{
								Title:  "默认输出",
								Layout: d.VBox{Margins: d.Margins{Left: 10, Top: 8, Right: 10, Bottom: 8}, Spacing: 6},
								Children: []d.Widget{
									row(
										d.Label{Text: "输出位置", MinSize: d.Size{Width: 68}},
										d.LineEdit{AssignTo: &outEdit, Text: s.DefaultOutput, CueBanner: "留空使用桌面/Pack2Server", StretchFactor: 1},
										d.PushButton{Text: "浏览...", MinSize: d.Size{Width: 78}, OnClicked: func() {
											fd := &walk.FileDialog{Title: "选择默认输出目录"}
											if ok, err := fd.ShowBrowseFolder(dlg); err == nil && ok {
												_ = outEdit.SetText(fd.FilePath)
											}
										}},
									),
									row(
										d.Label{Text: "默认内存", MinSize: d.Size{Width: 68}},
										d.LineEdit{AssignTo: &memMin, Text: s.DefaultMemoryMin, MinSize: d.Size{Width: 82}},
										d.Label{Text: "至", MinSize: d.Size{Width: 20}},
										d.LineEdit{AssignTo: &memMax, Text: s.DefaultMemoryMax, MinSize: d.Size{Width: 82}},
										d.Label{Text: "格式：512M / 4G / 8G", TextColor: uiHintColor},
										d.Label{Text: "默认端口", MinSize: d.Size{Width: 68}},
										d.LineEdit{AssignTo: &portEdit, Text: strconv.Itoa(s.DefaultPort), MinSize: d.Size{Width: 80}},
									),
								},
							},
							d.GroupBox{
								Title:  "网络",
								Layout: d.VBox{Margins: d.Margins{Left: 10, Top: 8, Right: 10, Bottom: 8}, Spacing: 6},
								Children: []d.Widget{
									row(
										d.Label{Text: "HTTP 代理", MinSize: d.Size{Width: 68}},
										d.LineEdit{AssignTo: &proxyEdit, Text: s.HTTPProxy, CueBanner: "可选，例如 http://127.0.0.1:7890", StretchFactor: 1},
									),
									d.Label{Text: "用于下载 NeoForge/Fabric 安装器和 Java；没有代理请留空。", TextColor: uiHintColor, EllipsisMode: d.EllipsisEnd},
								},
							},
							d.GroupBox{
								Title:  "行为",
								Layout: d.VBox{Margins: d.Margins{Left: 10, Top: 8, Right: 10, Bottom: 8}, Spacing: 6},
								Children: []d.Widget{
									d.CheckBox{AssignTo: &autoOpen, Text: "生成完成后自动打开输出位置", Checked: s.AutoOpenOutput},
									d.CheckBox{AssignTo: &confirmOverwrite, Text: "覆盖已有输出前询问确认", Checked: s.ConfirmOverwrite},
									d.CheckBox{AssignTo: &useModrinth, Text: "默认使用 Modrinth 指纹联网识别", Checked: s.UseModrinth},
									d.CheckBox{AssignTo: &autoDownload, Text: "默认自动下载服务端核心安装器", Checked: s.DefaultAutoDownload},
									d.CheckBox{AssignTo: &continueWithoutCore, Text: "核心安装失败时仍生成无核心包", Checked: s.ContinueWithoutCore},
								},
							},
						},
					},
					{
						Title:  "Java",
						Layout: d.VBox{Margins: d.Margins{Left: 12, Top: 10, Right: 12, Bottom: 8}, Spacing: 8},
						Children: []d.Widget{
							d.GroupBox{
								Title:  "Java 运行环境",
								Layout: d.VBox{Margins: d.Margins{Left: 10, Top: 8, Right: 10, Bottom: 8}, Spacing: 6},
								Children: []d.Widget{
									row(
										d.Label{Text: "Java 路径", MinSize: d.Size{Width: 68}},
										d.LineEdit{AssignTo: &javaEdit, Text: javaPathInitial, CueBanner: "留空使用 PATH；也可以浏览 java.exe", StretchFactor: 1},
										d.PushButton{Text: "浏览...", MinSize: d.Size{Width: 74}, OnClicked: func() {
											fd := &walk.FileDialog{Title: "选择 java.exe", Filter: "java.exe|java.exe|所有文件 (*.*)|*.*"}
											if ok, err := fd.ShowOpen(dlg); err == nil && ok {
												_ = javaEdit.SetText(fd.FilePath)
											}
										}},
									),
									row(
										d.Label{AssignTo: &javaStatus, Text: "正在检测 Java...", TextColor: uiHintColor, StretchFactor: 1, EllipsisMode: d.EllipsisEnd},
										d.PushButton{AssignTo: &detectBtn, Text: "自动检测", MinSize: d.Size{Width: 84}, OnClicked: func() {
											path := detectJavaPath(javaEdit.Text())
											if path == "" {
												_ = javaStatus.SetText("未检测到 Java，请手动选择或下载 JRE。")
												return
											}
											_ = javaEdit.SetText(path)
											_ = javaStatus.SetText("已检测到：" + path)
										}},
									),
									row(
										d.Label{Text: "下载版本", MinSize: d.Size{Width: 68}},
										d.ComboBox{AssignTo: &javaMajor, Model: []string{"Java 17（推荐 1.18-1.20）", "Java 21（推荐 1.21+）"}, CurrentIndex: javaMajorIndex, MinSize: d.Size{Width: 260}},
										d.PushButton{AssignTo: &downloadBtn, Text: "自动下载 JRE", MinSize: d.Size{Width: 112}, OnClicked: func() {
											major := 17
											if javaMajor != nil && javaMajor.CurrentIndex() == 1 {
												major = 21
											}
											downloadBtn.SetEnabled(false)
											detectBtn.SetEnabled(false)
											_ = javaStatus.SetText("正在准备下载 Java...")
											a.safeGo(func() {
												path, err := downloadJavaJRE(major, func(msg string) {
													a.mw.Synchronize(func() { _ = javaStatus.SetText(msg) })
												})
												a.mw.Synchronize(func() {
													downloadBtn.SetEnabled(true)
													detectBtn.SetEnabled(true)
													if err != nil {
														_ = javaStatus.SetText("下载失败：" + err.Error())
														walk.MsgBox(dlg, "Java 下载失败", err.Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
														return
													}
													_ = javaEdit.SetText(path)
													_ = javaStatus.SetText("Java 已就绪：" + path)
													walk.MsgBox(dlg, "Java 下载完成", "已下载并解压到：\n"+path, walk.MsgBoxOK|walk.MsgBoxIconInformation)
												})
											})
										}},
									),
									d.Label{Text: "自动下载使用 Eclipse Temurin 官方 JRE ZIP，保存到用户配置目录。需要网络连接和约 50 MB 磁盘空间。", TextColor: uiHintColor, EllipsisMode: d.EllipsisEnd},
								},
							},
						},
					},
					{
						Title:  "外观",
						Layout: d.VBox{Margins: d.Margins{Left: 12, Top: 10, Right: 12, Bottom: 8}, Spacing: 8},
						Children: []d.Widget{
							d.GroupBox{
								Title:  "界面主题",
								Layout: d.VBox{Margins: d.Margins{Left: 10, Top: 8, Right: 10, Bottom: 8}, Spacing: 6},
								Children: []d.Widget{
									row(d.Label{Text: "主题", MinSize: d.Size{Width: 68}}, d.ComboBox{AssignTo: &themeCombo, Model: themes, CurrentIndex: themeIndex, MinSize: d.Size{Width: 180}}),
									d.Label{Text: "主题设置会保存；切换后重启 Pack2Server 生效。Windows 原生输入控件仍会遵循系统主题。", TextColor: uiHintColor, EllipsisMode: d.EllipsisEnd},
								},
							},
							d.GroupBox{
								Title:  "配置位置",
								Layout: d.VBox{Margins: d.Margins{Left: 10, Top: 8, Right: 10, Bottom: 8}, Spacing: 6},
								Children: []d.Widget{
									d.Label{Text: appSettingsPath(), TextColor: uiHintColor, EllipsisMode: d.EllipsisEnd},
									row(d.PushButton{Text: "打开配置目录", MinSize: d.Size{Width: 120}, OnClicked: func() { openPath(filepath.Dir(appSettingsPath())) }}),
								},
							},
						},
					},
				},
			},
			row(
				d.Label{Text: "设置保存在用户配置目录，不影响整合包本身。", TextColor: uiHintColor, StretchFactor: 1, EllipsisMode: d.EllipsisEnd},
				d.PushButton{AssignTo: &cancelBtn, Text: "取消", MinSize: d.Size{Width: 80}, OnClicked: func() { dlg.Cancel() }},
				d.PushButton{AssignTo: &saveBtn, Text: "保存设置", MinSize: d.Size{Width: 110}, OnClicked: func() {
					newSettings := s
					newSettings.JavaPath = strings.TrimSpace(javaEdit.Text())
					newSettings.HTTPProxy = strings.TrimSpace(proxyEdit.Text())
					newSettings.DefaultOutput = strings.TrimSpace(outEdit.Text())
					newSettings.DefaultMemoryMin = strings.TrimSpace(memMin.Text())
					newSettings.DefaultMemoryMax = strings.TrimSpace(memMax.Text())
					newSettings.DefaultPort, _ = strconv.Atoi(strings.TrimSpace(portEdit.Text()))
					newSettings.AutoOpenOutput = autoOpen.Checked()
					newSettings.ConfirmOverwrite = confirmOverwrite.Checked()
					newSettings.UseModrinth = useModrinth.Checked()
					newSettings.DefaultAutoDownload = autoDownload.Checked()
					newSettings.ContinueWithoutCore = continueWithoutCore.Checked()
					switch themeCombo.CurrentIndex() {
					case 1:
						newSettings.Theme = "light"
					case 2:
						newSettings.Theme = "dark"
					default:
						newSettings.Theme = "system"
					}
					if !settingMemoryRE.MatchString(newSettings.DefaultMemoryMin) || !settingMemoryRE.MatchString(newSettings.DefaultMemoryMax) {
						walk.MsgBox(dlg, "内存格式不正确", "请使用 512M 或 4G 这样的格式。", walk.MsgBoxOK|walk.MsgBoxIconWarning)
						return
					}
					if newSettings.DefaultPort < 1 || newSettings.DefaultPort > 65535 {
						walk.MsgBox(dlg, "端口不正确", "端口必须在 1-65535 之间。", walk.MsgBoxOK|walk.MsgBoxIconWarning)
						return
					}
					if err := saveAppSettings(newSettings); err != nil {
						walk.MsgBox(dlg, "保存失败", err.Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
						return
					}
					themeChanged := newSettings.Theme != a.settings.Theme
					a.settings = newSettings
					applyProxySetting(newSettings.HTTPProxy)
					if newSettings.DefaultOutput != "" {
						a.defaultOutputDir = newSettings.DefaultOutput
					}
					if a.packOnline != nil {
						a.packOnline.SetChecked(newSettings.UseModrinth)
					}
					dlg.Accept()
					if themeChanged {
						applyThemeDefaults(newSettings.Theme)
						if brush, err := walk.NewSolidColorBrush(uiPageBackground); err == nil {
							a.mw.SetBackground(brush)
						}
						applyThemeToContent(a.tabs)
						walk.MsgBox(a.mw, "主题已应用", "内容和主要控件已切换主题；部分 Windows 原生控件会在重启后完全生效。", walk.MsgBoxOK|walk.MsgBoxIconInformation)
					}
				}},
			),
		},
	}).Create(a.mw); err != nil {
		walk.MsgBox(a.mw, "打开设置失败", err.Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
		return
	}
	if javaPathInitial != "" {
		_ = javaStatus.SetText("当前 Java：" + javaPathInitial)
	} else {
		_ = javaStatus.SetText("未检测到 Java。可以手动选择 java.exe，或使用自动下载。")
	}
	_ = dlg.Run()
}

func openPath(path string) {
	if path == "" {
		return
	}
	_ = filepath.Clean(path)
	_, _ = os.StartProcess("explorer.exe", []string{"explorer.exe", path}, &os.ProcAttr{})
}

func settingsSummary(s appSettings) string {
	return fmt.Sprintf("Java: %s · 主题: %s", fallbackText(s.JavaPath), s.Theme)
}

func openExternalURL(url string) {
	if url == "" {
		return
	}
	_ = exec.Command("rundll32", "url.dll,FileProtocolHandler", url).Start()
}
