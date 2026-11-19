//go:build windows
// +build windows

package main

import (
	_ "embed"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"runtime/debug"
	"time"

	"github.com/lxn/walk"
	d "github.com/lxn/walk/declarative"
	"github.com/lxn/win"

	"pack2server/internal/core"
)

//go:embed app.ico
var appIconData []byte

type app struct {
	mw       *walk.MainWindow
	tabs     *walk.TabWidget
	status   *walk.Label
	progress *walk.ProgressBar
	openBtn  *walk.PushButton

	packPath       *walk.LineEdit
	packSummary    *walk.Label
	packSelected   *walk.Label
	packSearch     *walk.LineEdit
	packTable      *walk.TableView
	packFilter     *walk.ComboBox
	packOut        *walk.LineEdit
	packName       *walk.LineEdit
	packVersion    *walk.LineEdit
	packAddVersion *walk.CheckBox
	packFormat     *walk.ComboBox
	packPreview    *walk.Label
	packClean      *walk.CheckBox
	packScripts    *walk.CheckBox
	packServerCfg  *walk.CheckBox
	packOnline     *walk.CheckBox
	packScanBtn    *walk.PushButton
	packFolderBtn  *walk.PushButton
	packConvertBtn *walk.PushButton
	packModel      *modTableModel
	pack           *core.Pack

	modPaths      *walk.TextEdit
	modSummary    *walk.Label
	modSelected   *walk.Label
	modSearch     *walk.LineEdit
	modTable      *walk.TableView
	modFilter     *walk.ComboBox
	modOut        *walk.LineEdit
	modName       *walk.LineEdit
	modVersion    *walk.LineEdit
	modAddVersion *walk.CheckBox
	modFormat     *walk.ComboBox
	modPreview    *walk.Label
	modOnline     *walk.CheckBox
	modScanBtn    *walk.PushButton
	modFolderBtn  *walk.PushButton
	modFileBtn    *walk.PushButton
	modConvertBtn *walk.PushButton
	modModel      *modTableModel
	mods          *core.ModsSession
	modInputs     []string

	busy         bool
	lastOutput   string
	lastProgress time.Time
	iconTempPath string
}

func main() {
	setupLogging()
	a := &app{}
	defer func() {
		if a.pack != nil {
			_ = a.pack.Close()
		}
		if a.mods != nil {
			_ = a.mods.Close()
		}
		if a.iconTempPath != "" {
			_ = os.Remove(a.iconTempPath)
		}
		if r := recover(); r != nil {
			log.Printf("panic: %v", r)
			walk.MsgBox(nil, "Pack2Server 发生错误", fmt.Sprint(r), walk.MsgBoxOK|walk.MsgBoxIconError)
		}
	}()
	if err := a.run(); err != nil {
		log.Printf("startup error: %v", err)
		walk.MsgBox(nil, "Pack2Server 启动失败", err.Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
	}
}

func setupLogging() {
	dir, err := os.UserCacheDir()
	if err != nil {
		return
	}
	dir = filepath.Join(dir, "Pack2Server")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return
	}
	f, err := os.OpenFile(filepath.Join(dir, "pack2server.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return
	}
	log.SetOutput(f)
	log.SetFlags(log.Ldate | log.Ltime | log.Lmicroseconds)
	log.Printf("Pack2Server %s starting", core.Version)
}

func row(children ...d.Widget) d.Composite {
	return d.Composite{Layout: d.HBox{Spacing: 8, MarginsZero: true}, Children: children}
}

func (a *app) run() error {
	a.packModel = newModTableModel()
	a.packModel.onChange = a.updatePackSelection
	a.modModel = newModTableModel()
	a.modModel.onChange = a.updateModSelection

	uiFontFamily = chooseUIFont()
	log.Printf("OS: %s, UI font: %s", windowsOSDescription(), uiFontFamily)
	if err := checkWindowsVersion(); err != nil {
		log.Printf("compatibility warning: %v", err)
	}

	outputDir := defaultOutputDir()
	var mw *walk.MainWindow
	err := d.MainWindow{
		AssignTo:    &mw,
		Title:       "Pack2Server · Minecraft 客户端整合包转服务端",
		Size:        d.Size{Width: 1160, Height: 880},
		MinSize:     d.Size{Width: 980, Height: 740},
		Font:        d.Font{Family: uiFontFamily, PointSize: 9},
		Layout:      d.VBox{MarginsZero: true, SpacingZero: true},
		OnDropFiles: a.onDropFiles,
		Children: []d.Widget{
			d.Composite{
				MinSize:    d.Size{Height: 64},
				Background: d.SolidColorBrush{Color: walk.RGB(20, 48, 44)},
				Layout:     d.HBox{Margins: d.Margins{Left: 22, Top: 12, Right: 22, Bottom: 12}, Spacing: 12},
				Children: []d.Widget{
					d.Label{
						Text:      "Pack2Server",
						Font:      d.Font{Family: "Segoe UI", PointSize: 20, Bold: true},
						TextColor: walk.RGB(244, 250, 247),
					},
					d.Label{
						Text:      "客户端整合包  →  服务端整合包",
						Font:      d.Font{Family: uiFontFamily, PointSize: 10},
						TextColor: walk.RGB(166, 205, 194),
					},
					d.HSpacer{},
					d.Label{
						Text:      "v" + core.Version + "  ·  Windows",
						TextColor: walk.RGB(166, 205, 194),
					},
				},
			},
			d.TabWidget{
				AssignTo:      &a.tabs,
				StretchFactor: 1,
				Pages: []d.TabPage{
					a.packPage(outputDir),
					a.modPage(outputDir),
				},
			},
			a.footer(),
		},
	}.Create()
	if err != nil {
		return err
	}
	a.mw = mw
	mw.Starting().Attach(func() {
		win.ShowWindow(mw.Handle(), win.SW_MAXIMIZE)
	})
	mw.Closing().Attach(func(canceled *bool, reason walk.CloseReason) {
		if a.busy {
			*canceled = true
			walk.MsgBox(mw, "任务进行中", "扫描或生成任务尚未完成，请等待完成后再关闭窗口。", walk.MsgBoxOK|walk.MsgBoxIconInformation)
		}
	})
	walk.App().Panicking().Attach(func(err error) {
		log.Printf("UI panic: %v\n%s", err, debug.Stack())
		a.setBusy(false, "操作失败")
		walk.MsgBox(mw, "Pack2Server 发生错误", err.Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
	})
	a.loadIcon()
	a.setDefaults()
	log.Printf("window created")
	mw.Run()
	return nil
}

func (a *app) packPage(outputDir string) d.TabPage {
	hintColor := walk.RGB(92, 104, 100)
	return d.TabPage{
		Title:  "整合包转换",
		Layout: d.VBox{Margins: d.Margins{Left: 14, Top: 12, Right: 14, Bottom: 10}, Spacing: 8},
		Children: []d.Widget{
			d.GroupBox{
				Title:  "1  选择客户端整合包",
				Layout: d.VBox{Margins: d.Margins{Left: 10, Top: 8, Right: 10, Bottom: 8}, Spacing: 6},
				Children: []d.Widget{
					row(
						d.LineEdit{
							AssignTo:      &a.packPath,
							CueBanner:     "选择整合包 ZIP / mrpack，或已解压的整合包文件夹",
							StretchFactor: 1,
							OnTextChanged: a.updatePackPreview,
						},
						d.PushButton{Text: "选择 ZIP...", MinSize: d.Size{Width: 104}, OnClicked: a.choosePackZip},
						d.PushButton{Text: "选择文件夹...", MinSize: d.Size{Width: 112}, OnClicked: a.choosePackFolder, AssignTo: &a.packFolderBtn},
						d.PushButton{
							Text:      "扫描分析",
							MinSize:   d.Size{Width: 100},
							Font:      d.Font{Family: uiFontFamily, PointSize: 9, Bold: true},
							OnClicked: a.startPackScan,
							AssignTo:  &a.packScanBtn,
						},
					),
					d.Label{
						Text:      "支持 CurseForge ZIP、普通整合包 ZIP、Modrinth .mrpack、MultiMC / Prism 实例文件夹。也可以直接把文件拖入窗口。",
						TextColor: hintColor,
					},
				},
			},
			d.GroupBox{
				Title:         "2  扫描结果（勾选要从服务端剔除的 Mod）",
				StretchFactor: 1,
				Layout:        d.VBox{Margins: d.Margins{Left: 10, Top: 8, Right: 10, Bottom: 8}, Spacing: 6},
				Children: []d.Widget{
					row(
						d.Label{AssignTo: &a.packSummary, Text: "尚未扫描", StretchFactor: 1, EllipsisMode: d.EllipsisEnd},
						d.LineEdit{AssignTo: &a.packSearch, CueBanner: "搜索 Mod...", MinSize: d.Size{Width: 150}, OnTextChanged: func() {
							if a.packSearch != nil {
								a.packModel.SetFilter(a.packSearch.Text())
							}
						}},
						d.HSpacer{},
						d.Label{AssignTo: &a.packSelected, Text: "已勾选 0 个", MinSize: d.Size{Width: 94}},
						d.PushButton{Text: "仅自动判定", MinSize: d.Size{Width: 100}, OnClicked: func() { a.packModel.SelectAuto() }},
						d.PushButton{Text: "全选可移除", MinSize: d.Size{Width: 100}, OnClicked: func() { a.packModel.SelectAllRemovable() }},
						d.PushButton{Text: "全不选", MinSize: d.Size{Width: 76}, OnClicked: func() { a.packModel.Clear() }},
					),
					row(
						d.Label{Text: "保留分类：", MinSize: d.Size{Width: 70}},
						d.PushButton{Text: "确认保留", MinSize: d.Size{Width: 92}, OnClicked: func() { a.confirmKeepSelected(a.packModel, a.packTable, true) }},
						d.PushButton{Text: "取消保留", MinSize: d.Size{Width: 92}, OnClicked: func() { a.confirmKeepSelected(a.packModel, a.packTable, false) }},
						d.Label{Text: "选中行后标记；已确认保留的 Mod 会被锁定，不参与剔除", TextColor: walk.RGB(92, 104, 100), StretchFactor: 1, EllipsisMode: d.EllipsisEnd},
						d.Label{Text: "筛选", MinSize: d.Size{Width: 42}},
						d.ComboBox{AssignTo: &a.packFilter, Model: []string{"全部", "自动剔除", "已确认保留", "未知", "仅客户端"}, CurrentIndex: 0, MinSize: d.Size{Width: 110}, OnCurrentIndexChanged: func() {
							if a.packModel != nil && a.packFilter != nil {
								a.packModel.SetStatusFilter(statusFilterValue(a.packFilter.CurrentIndex()))
							}
						}},
					),
					d.TableView{
						AssignTo:            &a.packTable,
						Model:               a.packModel,
						CheckBoxes:          true,
						MultiSelection:      true,
						AlternatingRowBG:    true,
						ColumnsOrderable:    false,
						ColumnsSizable:      true,
						LastColumnStretched: true,
						CustomRowHeight:     26,
						MinSize:             d.Size{Height: 230},
						StretchFactor:       1,
						Columns: []d.TableViewColumn{
							{Title: "Mod 文件", Width: 280},
							{Title: "状态", Width: 118},
							{Title: "名称 / Mod ID", Width: 190},
							{Title: "判定依据", Width: 390},
							{Title: "版本 / 加载器", Width: 130},
						},
						StyleCell: func(style *walk.CellStyle) { a.styleModCell(a.packModel, style) },
					},
					d.Label{
						Text:      "自动判定依据：Fabric / Quilt 元数据、mcmod.info、Modrinth 项目端侧和内置规则。服务端必需 Mod 已锁定，不会被剔除。",
						TextColor: hintColor,
					},
				},
			},
			d.GroupBox{
				Title:  "3  输出设置",
				Layout: d.VBox{Margins: d.Margins{Left: 10, Top: 8, Right: 10, Bottom: 8}, Spacing: 6},
				Children: []d.Widget{
					row(
						d.Label{Text: "输出位置", MinSize: d.Size{Width: 62}},
						d.LineEdit{AssignTo: &a.packOut, Text: outputDir, StretchFactor: 1, OnTextChanged: a.updatePackPreview},
						d.PushButton{Text: "浏览...", MinSize: d.Size{Width: 82}, OnClicked: func() { a.chooseOutputDir(a.packOut) }},
					),
					row(
						d.Label{Text: "包名", MinSize: d.Size{Width: 62}},
						d.LineEdit{AssignTo: &a.packName, Text: "ServerFiles", MinSize: d.Size{Width: 180}, MaxLength: 100, OnTextChanged: a.updatePackPreview},
						d.CheckBox{
							AssignTo:         &a.packAddVersion,
							Text:             "添加版本号",
							OnCheckedChanged: func() { a.toggleVersion(a.packAddVersion, a.packVersion); a.updatePackPreview() },
						},
						d.LineEdit{AssignTo: &a.packVersion, Text: "1.0.0", MinSize: d.Size{Width: 96}, MaxLength: 40, OnTextChanged: a.updatePackPreview},
						d.Label{AssignTo: &a.packPreview, Text: "输出：ServerFiles.zip", StretchFactor: 1, TextColor: hintColor, EllipsisMode: d.EllipsisEnd},
					),
					row(
						d.Label{Text: "格式", MinSize: d.Size{Width: 62}},
						d.ComboBox{AssignTo: &a.packFormat, Model: []string{"ZIP 压缩包（推荐）", "文件夹"}, CurrentIndex: 0, MinSize: d.Size{Width: 190}, OnCurrentIndexChanged: a.updatePackPreview},
						d.CheckBox{AssignTo: &a.packClean, Text: "清理光影 / 材质 / 日志 / 截图等客户端资源", Checked: true},
						d.CheckBox{AssignTo: &a.packScripts, Text: "生成 Windows / Linux 启动脚本", Checked: true},
						d.CheckBox{AssignTo: &a.packServerCfg, Text: "生成 server.properties / eula / 内存参数", Checked: true},
					),
					row(
						d.CheckBox{AssignTo: &a.packOnline, Text: "使用 Modrinth 指纹联网识别（推荐）", Checked: true},
						d.Label{Text: "关闭后仅使用本地元数据与内置规则；Modrinth .mrpack 仍必须联网下载文件。", TextColor: hintColor, StretchFactor: 1, EllipsisMode: d.EllipsisEnd},
					),
				},
			},
			row(
				d.Label{Text: "首次启动前请备份；自动识别不可能覆盖所有 Mod。", TextColor: hintColor, StretchFactor: 1, EllipsisMode: d.EllipsisEnd},
				d.PushButton{
					AssignTo:  &a.packConvertBtn,
					Text:      "下一步：配置服务端",
					MinSize:   d.Size{Width: 168, Height: 34},
					Font:      d.Font{Family: uiFontFamily, PointSize: 10, Bold: true},
					OnClicked: a.startConvertPack,
				},
			),
		},
	}
}

func (a *app) modPage(outputDir string) d.TabPage {
	hintColor := walk.RGB(92, 104, 100)
	return d.TabPage{
		Title:  "Mod 清理",
		Layout: d.VBox{Margins: d.Margins{Left: 14, Top: 12, Right: 14, Bottom: 10}, Spacing: 8},
		Children: []d.Widget{
			d.GroupBox{
				Title:  "1  选择 Mods 文件夹或 Mod 压缩包",
				Layout: d.VBox{Margins: d.Margins{Left: 10, Top: 8, Right: 10, Bottom: 8}, Spacing: 6},
				Children: []d.Widget{
					d.TextEdit{
						AssignTo: &a.modPaths,
						ReadOnly: true,
						VScroll:  true,
						MinSize:  d.Size{Height: 48},
						Text:     "尚未选择。支持 Mods 文件夹、包含 .jar 的 ZIP 压缩包，或直接选择单个 .jar。",
					},
					row(
						d.PushButton{Text: "选择 Mods 文件夹", MinSize: d.Size{Width: 132}, OnClicked: a.chooseModsFolder, AssignTo: &a.modFolderBtn},
						d.PushButton{Text: "选择 ZIP / JAR...", MinSize: d.Size{Width: 132}, OnClicked: a.chooseModFiles, AssignTo: &a.modFileBtn},
						d.PushButton{
							Text:      "扫描分析",
							MinSize:   d.Size{Width: 100},
							Font:      d.Font{Family: uiFontFamily, PointSize: 9, Bold: true},
							OnClicked: a.startModsScan,
							AssignTo:  &a.modScanBtn,
						},
						d.Label{Text: "ZIP 会自动解压并找出其中的 .jar；多个文件可用文件选择框一次加入。", TextColor: hintColor, StretchFactor: 1, EllipsisMode: d.EllipsisEnd},
					),
				},
			},
			d.GroupBox{
				Title:         "2  扫描结果（勾选要剔除的 Mod）",
				StretchFactor: 1,
				Layout:        d.VBox{Margins: d.Margins{Left: 10, Top: 8, Right: 10, Bottom: 8}, Spacing: 6},
				Children: []d.Widget{
					row(
						d.Label{AssignTo: &a.modSummary, Text: "尚未扫描", StretchFactor: 1, EllipsisMode: d.EllipsisEnd},
						d.LineEdit{AssignTo: &a.modSearch, CueBanner: "搜索 Mod...", MinSize: d.Size{Width: 150}, OnTextChanged: func() {
							if a.modSearch != nil {
								a.modModel.SetFilter(a.modSearch.Text())
							}
						}},
						d.HSpacer{},
						d.Label{AssignTo: &a.modSelected, Text: "已勾选 0 个", MinSize: d.Size{Width: 94}},
						d.PushButton{Text: "仅自动判定", MinSize: d.Size{Width: 100}, OnClicked: func() { a.modModel.SelectAuto() }},
						d.PushButton{Text: "全选可移除", MinSize: d.Size{Width: 100}, OnClicked: func() { a.modModel.SelectAllRemovable() }},
						d.PushButton{Text: "全不选", MinSize: d.Size{Width: 76}, OnClicked: func() { a.modModel.Clear() }},
					),
					row(
						d.Label{Text: "保留分类：", MinSize: d.Size{Width: 70}},
						d.PushButton{Text: "确认保留", MinSize: d.Size{Width: 92}, OnClicked: func() { a.confirmKeepSelected(a.modModel, a.modTable, true) }},
						d.PushButton{Text: "取消保留", MinSize: d.Size{Width: 92}, OnClicked: func() { a.confirmKeepSelected(a.modModel, a.modTable, false) }},
						d.Label{Text: "选中行后标记；已确认保留的 Mod 会被锁定，不参与剔除", TextColor: walk.RGB(92, 104, 100), StretchFactor: 1, EllipsisMode: d.EllipsisEnd},
						d.Label{Text: "筛选", MinSize: d.Size{Width: 42}},
						d.ComboBox{AssignTo: &a.modFilter, Model: []string{"全部", "自动剔除", "已确认保留", "未知", "仅客户端"}, CurrentIndex: 0, MinSize: d.Size{Width: 110}, OnCurrentIndexChanged: func() {
							if a.modModel != nil && a.modFilter != nil {
								a.modModel.SetStatusFilter(statusFilterValue(a.modFilter.CurrentIndex()))
							}
						}},
					),
					d.TableView{
						AssignTo:            &a.modTable,
						Model:               a.modModel,
						CheckBoxes:          true,
						MultiSelection:      true,
						AlternatingRowBG:    true,
						ColumnsOrderable:    false,
						ColumnsSizable:      true,
						LastColumnStretched: true,
						CustomRowHeight:     26,
						MinSize:             d.Size{Height: 250},
						StretchFactor:       1,
						Columns: []d.TableViewColumn{
							{Title: "Mod 文件", Width: 300},
							{Title: "状态", Width: 118},
							{Title: "名称 / Mod ID", Width: 200},
							{Title: "判定依据", Width: 390},
							{Title: "版本 / 加载器", Width: 130},
						},
						StyleCell: func(style *walk.CellStyle) { a.styleModCell(a.modModel, style) },
					},
					d.Label{
						Text:      "这里处理的是独立 Mod 集合，不会修改源文件夹。输出文件夹会直接包含保留下来的 .jar；输出 ZIP 内部会带 mods/ 目录。",
						TextColor: hintColor,
					},
				},
			},
			d.GroupBox{
				Title:  "3  输出设置",
				Layout: d.VBox{Margins: d.Margins{Left: 10, Top: 8, Right: 10, Bottom: 8}, Spacing: 6},
				Children: []d.Widget{
					row(
						d.Label{Text: "输出位置", MinSize: d.Size{Width: 62}},
						d.LineEdit{AssignTo: &a.modOut, Text: outputDir, StretchFactor: 1, OnTextChanged: a.updateModPreview},
						d.PushButton{Text: "浏览...", MinSize: d.Size{Width: 82}, OnClicked: func() { a.chooseOutputDir(a.modOut) }},
					),
					row(
						d.Label{Text: "输出名", MinSize: d.Size{Width: 62}},
						d.LineEdit{AssignTo: &a.modName, Text: "Mods", MinSize: d.Size{Width: 180}, MaxLength: 100, OnTextChanged: a.updateModPreview},
						d.CheckBox{
							AssignTo:         &a.modAddVersion,
							Text:             "添加版本号",
							OnCheckedChanged: func() { a.toggleVersion(a.modAddVersion, a.modVersion); a.updateModPreview() },
						},
						d.LineEdit{AssignTo: &a.modVersion, Text: "1.0.0", MinSize: d.Size{Width: 96}, MaxLength: 40, OnTextChanged: a.updateModPreview},
						d.Label{AssignTo: &a.modPreview, Text: "输出：Mods 文件夹", StretchFactor: 1, TextColor: hintColor, EllipsisMode: d.EllipsisEnd},
					),
					row(
						d.Label{Text: "格式", MinSize: d.Size{Width: 62}},
						d.ComboBox{AssignTo: &a.modFormat, Model: []string{"文件夹（直接得到 mods 文件夹）", "ZIP（内部包含 mods/）"}, CurrentIndex: 0, MinSize: d.Size{Width: 250}, OnCurrentIndexChanged: a.updateModPreview},
						d.CheckBox{AssignTo: &a.modOnline, Text: "使用 Modrinth 指纹联网识别（推荐）", Checked: true},
						d.Label{Text: "联网只发送 Mod 的 SHA1 指纹，不发送文件内容。", TextColor: hintColor, StretchFactor: 1, EllipsisMode: d.EllipsisEnd},
					),
				},
			},
			row(
				d.Label{Text: "服务端必需 Mod 会被锁定保留；输出前请确认勾选项。", TextColor: hintColor, StretchFactor: 1, EllipsisMode: d.EllipsisEnd},
				d.PushButton{
					AssignTo:  &a.modConvertBtn,
					Text:      "输出清理后的 Mods",
					MinSize:   d.Size{Width: 168, Height: 34},
					Font:      d.Font{Family: uiFontFamily, PointSize: 10, Bold: true},
					OnClicked: a.startCleanMods,
				},
			),
		},
	}
}

func (a *app) footer() d.Widget {
	return d.Composite{
		MinSize: d.Size{Height: 40},
		Layout:  d.HBox{Margins: d.Margins{Left: 14, Top: 6, Right: 14, Bottom: 6}, Spacing: 10},
		Children: []d.Widget{
			d.Label{AssignTo: &a.status, Text: "就绪", StretchFactor: 1, EllipsisMode: d.EllipsisEnd},
			d.HSpacer{},
			d.ProgressBar{AssignTo: &a.progress, MinValue: 0, MaxValue: 100, Value: 0, MinSize: d.Size{Width: 220, Height: 12}},
			d.PushButton{AssignTo: &a.openBtn, Text: "打开输出位置", MinSize: d.Size{Width: 112}, OnClicked: a.openOutput},
		},
	}
}

func (a *app) setDefaults() {
	a.packVersion.SetEnabled(false)
	a.modVersion.SetEnabled(false)
	a.packConvertBtn.SetEnabled(false)
	a.modConvertBtn.SetEnabled(false)
	a.openBtn.SetEnabled(false)
	a.updatePackPreview()
	a.updateModPreview()
}

func (a *app) loadIcon() {
	path := filepath.Join(os.TempDir(), fmt.Sprintf("Pack2Server-%d.ico", time.Now().UnixNano()))
	if err := os.WriteFile(path, appIconData, 0o644); err != nil {
		return
	}
	a.iconTempPath = path
	if icon, err := walk.NewIconFromFile(path); err == nil {
		_ = a.mw.SetIcon(icon)
	}
}
