//go:build windows
// +build windows

package main

import (
	"fmt"
	"sort"
	"strconv"
	"strings"

	"github.com/lxn/walk"
	d "github.com/lxn/walk/declarative"

	"pack2server/internal/core"
)

type propertyRow struct {
	Prop   core.ServerProperty
	Value  string
	Custom bool
}

type propertyTableModel struct {
	walk.TableModelBase
	rows []*propertyRow
}

func (m *propertyTableModel) RowCount() int { return len(m.rows) }

func (m *propertyTableModel) Value(row, col int) interface{} {
	if row < 0 || row >= len(m.rows) {
		return ""
	}
	p := m.rows[row]
	switch col {
	case 0:
		return p.Prop.Key
	case 1:
		if p.Prop.Type == "bool" {
			if p.Value == "true" {
				return "是"
			}
			return "否"
		}
		return p.Value
	case 2:
		return p.Prop.Type
	case 3:
		if p.Custom {
			return "自定义"
		}
		if p.Value == p.Prop.Default {
			return "默认"
		}
		return "已修改"
	case 4:
		return p.Prop.Label + " — " + p.Prop.Description
	default:
		return ""
	}
}

func (m *propertyTableModel) Reset(values map[string]string) {
	m.rows = nil
	known := make(map[string]bool)
	for _, p := range core.KnownServerProperties() {
		value, ok := values[p.Key]
		if !ok || value == "" {
			value = p.Default
		}
		m.rows = append(m.rows, &propertyRow{Prop: p, Value: value})
		known[p.Key] = true
	}
	var custom []string
	for key := range values {
		if !known[key] {
			custom = append(custom, key)
		}
	}
	sort.Strings(custom)
	for _, key := range custom {
		m.rows = append(m.rows, &propertyRow{Prop: core.ServerProperty{Key: key, Label: "自定义", Type: "string", Description: "自定义 server.properties 键"}, Value: values[key], Custom: true})
	}
	m.PublishRowsReset()
}

func (m *propertyTableModel) SetValue(row int, value string) error {
	if row < 0 || row >= len(m.rows) {
		return fmt.Errorf("没有选中属性")
	}
	p := m.rows[row].Prop
	if err := core.ValidateServerProperty(p.Key, value); err != nil {
		return err
	}
	m.rows[row].Value = strings.TrimSpace(value)
	m.PublishRowsReset()
	return nil
}

func (m *propertyTableModel) AddCustom(key, value string) error {
	key = strings.TrimSpace(key)
	if key == "" || strings.ContainsAny(key, "= \r\n") {
		return fmt.Errorf("自定义键不能为空，且不能包含空格、等号或换行")
	}
	for _, row := range m.rows {
		if row.Prop.Key == key {
			return fmt.Errorf("键已存在: %s", key)
		}
	}
	if err := core.ValidateServerProperty(key, value); err != nil {
		return err
	}
	m.rows = append(m.rows, &propertyRow{Prop: core.ServerProperty{Key: key, Label: "自定义", Type: "string", Description: "自定义 server.properties 键"}, Value: strings.TrimSpace(value), Custom: true})
	m.PublishRowsReset()
	return nil
}

func (m *propertyTableModel) ResetDefaults() {
	known := core.KnownServerPropertyMap()
	for _, row := range m.rows {
		if p, ok := known[row.Prop.Key]; ok {
			row.Value = p.Default
		}
	}
	m.PublishRowsReset()
}

func (m *propertyTableModel) Values() map[string]string {
	out := make(map[string]string, len(m.rows))
	for _, row := range m.rows {
		out[row.Prop.Key] = row.Value
	}
	return out
}

func (a *app) openPropertyEditor(initial map[string]string) (map[string]string, bool) {
	if initial == nil {
		initial = core.DefaultServerPropertyValues()
	}
	model := &propertyTableModel{}
	model.Reset(initial)
	var dlg *walk.Dialog
	var table *walk.TableView
	var valueEdit *walk.LineEdit
	var okBtn, cancelBtn *walk.PushButton
	selected := func() int {
		if table == nil {
			return -1
		}
		return table.CurrentIndex()
	}
	loadSelected := func() {
		if valueEdit == nil {
			return
		}
		idx := selected()
		if idx >= 0 && idx < len(model.rows) {
			_ = valueEdit.SetText(model.rows[idx].Value)
		}
	}
	applyValue := func() bool {
		idx := selected()
		if idx < 0 {
			walk.MsgBox(dlg, "未选择属性", "请先在列表中选中一个属性。", walk.MsgBoxOK|walk.MsgBoxIconInformation)
			return false
		}
		if err := model.SetValue(idx, valueEdit.Text()); err != nil {
			walk.MsgBox(dlg, "值不正确", err.Error(), walk.MsgBoxOK|walk.MsgBoxIconWarning)
			return false
		}
		loadSelected()
		return true
	}
	if err := (d.Dialog{
		AssignTo:      &dlg,
		Title:         "编辑全部 server.properties",
		Size:          d.Size{Width: 940, Height: 650},
		MinSize:       d.Size{Width: 760, Height: 520},
		DefaultButton: &okBtn,
		CancelButton:  &cancelBtn,
		Layout:        d.VBox{Margins: d.Margins{Left: 12, Top: 10, Right: 12, Bottom: 10}, Spacing: 6},
		Children: []d.Widget{
			d.TableView{
				AssignTo:            &table,
				Model:               model,
				AlternatingRowBG:    true,
				ColumnsOrderable:    false,
				ColumnsSizable:      true,
				LastColumnStretched: true,
				CustomRowHeight:     24,
				MinSize:             d.Size{Height: 420},
				StretchFactor:       1,
				Columns: []d.TableViewColumn{
					{Title: "键", Width: 210},
					{Title: "值", Width: 190},
					{Title: "类型", Width: 70},
					{Title: "状态", Width: 70},
					{Title: "说明", Width: 360},
				},
				OnCurrentIndexChanged: func() { loadSelected() },
			},
			row(
				d.Label{Text: "当前值", MinSize: d.Size{Width: 56}},
				d.LineEdit{AssignTo: &valueEdit, StretchFactor: 1},
				d.PushButton{Text: "应用值", MinSize: d.Size{Width: 84}, OnClicked: func() { applyValue() }},
				d.PushButton{Text: "新增自定义键", MinSize: d.Size{Width: 112}, OnClicked: func() { a.addCustomProperty(dlg, model) }},
				d.PushButton{Text: "恢复已知默认值", MinSize: d.Size{Width: 122}, OnClicked: func() { model.ResetDefaults(); loadSelected() }},
			),
			d.Label{Text: "提示：布尔值填 true/false；枚举值见说明；未知版本的自定义键可以直接新增。编辑后点“应用值”。", TextColor: walk.RGB(92, 104, 100), EllipsisMode: d.EllipsisEnd},
			row(
				d.Label{Text: "这些值会写入最终 server.properties；同名的快捷设置以快捷项为准。", TextColor: walk.RGB(92, 104, 100), StretchFactor: 1, EllipsisMode: d.EllipsisEnd},
				d.PushButton{AssignTo: &cancelBtn, Text: "取消", MinSize: d.Size{Width: 80}, OnClicked: func() { dlg.Cancel() }},
				d.PushButton{AssignTo: &okBtn, Text: "确定", MinSize: d.Size{Width: 92}, OnClicked: func() {
					if applyValue() {
						dlg.Accept()
					}
				}},
			),
		},
	}).Create(a.mw); err != nil {
		walk.MsgBox(a.mw, "打开属性编辑器失败", err.Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
		return nil, false
	}
	if len(model.rows) > 0 {
		_ = table.SetCurrentIndex(0)
		loadSelected()
	}
	if dlg.Run() != walk.DlgCmdOK {
		return nil, false
	}
	return model.Values(), true
}

func (a *app) addCustomProperty(owner walk.Form, model *propertyTableModel) {
	var dlg *walk.Dialog
	var keyEdit, valueEdit *walk.LineEdit
	var okBtn, cancelBtn *walk.PushButton
	if err := (d.Dialog{
		AssignTo:      &dlg,
		Title:         "新增自定义 server.properties 键",
		Size:          d.Size{Width: 520, Height: 210},
		DefaultButton: &okBtn,
		CancelButton:  &cancelBtn,
		Layout:        d.VBox{Margins: d.Margins{Left: 14, Top: 12, Right: 14, Bottom: 10}, Spacing: 8},
		Children: []d.Widget{
			row(d.Label{Text: "键名", MinSize: d.Size{Width: 48}}, d.LineEdit{AssignTo: &keyEdit, StretchFactor: 1}),
			row(d.Label{Text: "值", MinSize: d.Size{Width: 48}}, d.LineEdit{AssignTo: &valueEdit, StretchFactor: 1}),
			row(
				d.Label{Text: "键名不能包含空格或等号。", TextColor: walk.RGB(92, 104, 100), StretchFactor: 1, EllipsisMode: d.EllipsisEnd},
				d.PushButton{AssignTo: &cancelBtn, Text: "取消", MinSize: d.Size{Width: 76}, OnClicked: func() { dlg.Cancel() }},
				d.PushButton{AssignTo: &okBtn, Text: "添加", MinSize: d.Size{Width: 76}, OnClicked: func() {
					if err := model.AddCustom(keyEdit.Text(), valueEdit.Text()); err != nil {
						walk.MsgBox(dlg, "新增失败", err.Error(), walk.MsgBoxOK|walk.MsgBoxIconWarning)
						return
					}
					dlg.Accept()
				}},
			),
		},
	}).Create(owner); err != nil {
		walk.MsgBox(owner, "打开窗口失败", err.Error(), walk.MsgBoxOK|walk.MsgBoxIconError)
		return
	}
	_ = dlg.Run()
}

func boolValue(text string) bool {
	return strings.EqualFold(strings.TrimSpace(text), "true")
}

func intValue(text string, fallback int) int {
	n, err := strconv.Atoi(strings.TrimSpace(text))
	if err != nil {
		return fallback
	}
	return n
}

func (m *propertyTableModel) ModifiedCount() int {
	count := 0
	for _, row := range m.rows {
		if row.Custom || row.Value != row.Prop.Default {
			count++
		}
	}
	return count
}
