//go:build windows
// +build windows

package main

import (
	"fmt"
	"strings"

	"github.com/lxn/walk"

	"pack2server/internal/core"
)

type modRow struct {
	Mod     *core.Mod
	Checked bool
}

type modTableModel struct {
	walk.TableModelBase
	all          []*modRow
	rows         []*modRow
	filter       string
	statusFilter string
	onChange     func()
}

func newModTableModel() *modTableModel {
	return &modTableModel{}
}

func (m *modTableModel) RowCount() int {
	return len(m.rows)
}

func (m *modTableModel) Value(row, col int) interface{} {
	if row < 0 || row >= len(m.rows) {
		return ""
	}
	mod := m.rows[row].Mod
	switch col {
	case 0:
		return mod.FileName
	case 1:
		return modStatusText(mod)
	case 2:
		if mod.Name == "" {
			return mod.ModID
		}
		if mod.ModID == "" {
			return mod.Name
		}
		return mod.Name + "  [" + mod.ModID + "]"
	case 3:
		if mod.Conflict != "" {
			return mod.Conflict + "；" + mod.Reason
		}
		return mod.Reason
	case 4:
		parts := make([]string, 0, 2)
		if mod.Version != "" {
			parts = append(parts, "v"+strings.TrimPrefix(mod.Version, "v"))
		}
		if mod.Loader != "" {
			parts = append(parts, mod.Loader)
		}
		return strings.Join(parts, " · ")
	default:
		return ""
	}
}

func (m *modTableModel) Checked(row int) bool {
	if row < 0 || row >= len(m.rows) {
		return false
	}
	return m.rows[row].Checked
}

func (m *modTableModel) SetChecked(row int, checked bool) error {
	if row < 0 || row >= len(m.rows) {
		return nil
	}
	if m.rows[row].Mod.ServerRequired || m.rows[row].Mod.KeepConfirmed {
		return nil
	}
	m.rows[row].Checked = checked
	if m.onChange != nil {
		m.onChange()
	}
	return nil
}

func (m *modTableModel) Reset(mods []*core.Mod) {
	m.all = make([]*modRow, 0, len(mods))
	for _, mod := range mods {
		checked := mod.AutoRemove && mod.Removable
		m.all = append(m.all, &modRow{Mod: mod, Checked: checked})
	}
	m.applyFilter()
}

func (m *modTableModel) SetFilter(text string) {
	m.filter = strings.ToLower(strings.TrimSpace(text))
	m.applyFilter()
}

func (m *modTableModel) SetStatusFilter(filter string) {
	m.statusFilter = filter
	m.applyFilter()
}

func modMatchesStatus(mod *core.Mod, filter string) bool {
	switch filter {
	case "auto":
		return mod.AutoRemove && mod.Removable && !mod.KeepConfirmed
	case "confirmed":
		return mod.KeepConfirmed
	case "unknown":
		return mod.Side == core.SideUnknown
	case "client":
		return mod.Side == core.SideClient
	default:
		return true
	}
}

func (m *modTableModel) applyFilter() {
	if m.filter == "" && m.statusFilter == "" {
		m.rows = append([]*modRow(nil), m.all...)
	} else {
		m.rows = m.rows[:0]
		for _, row := range m.all {
			mod := row.Mod
			if !modMatchesStatus(mod, m.statusFilter) {
				continue
			}
			haystack := strings.ToLower(strings.Join([]string{mod.FileName, mod.Name, mod.ModID, mod.Reason, mod.Conflict}, " "))
			if strings.Contains(haystack, m.filter) {
				m.rows = append(m.rows, row)
			}
		}
	}
	m.PublishRowsReset()
	if m.onChange != nil {
		m.onChange()
	}
}

func (m *modTableModel) ConfirmKeep(indexes []int) {
	for _, index := range indexes {
		if index >= 0 && index < len(m.rows) {
			m.rows[index].Mod.KeepConfirmed = true
			m.rows[index].Checked = false
		}
	}
	m.PublishRowsReset()
	if m.onChange != nil {
		m.onChange()
	}
}

func (m *modTableModel) UnconfirmKeep(indexes []int) {
	for _, index := range indexes {
		if index >= 0 && index < len(m.rows) {
			m.rows[index].Mod.KeepConfirmed = false
		}
	}
	m.PublishRowsReset()
	if m.onChange != nil {
		m.onChange()
	}
}

func (m *modTableModel) SelectAuto() {
	for _, row := range m.all {
		row.Checked = !row.Mod.KeepConfirmed && row.Mod.AutoRemove && row.Mod.Removable
	}
	m.PublishRowsReset()
	if m.onChange != nil {
		m.onChange()
	}
}

func (m *modTableModel) SelectAllRemovable() {
	for _, row := range m.all {
		row.Checked = !row.Mod.KeepConfirmed && row.Mod.Removable
	}
	m.PublishRowsReset()
	if m.onChange != nil {
		m.onChange()
	}
}

func (m *modTableModel) Clear() {
	for _, row := range m.all {
		row.Checked = false
	}
	m.PublishRowsReset()
	if m.onChange != nil {
		m.onChange()
	}
}

func (m *modTableModel) SelectedCount() int {
	count := 0
	for _, row := range m.all {
		if row.Checked {
			count++
		}
	}
	return count
}

func (m *modTableModel) ExcludeMap() map[string]bool {
	out := make(map[string]bool)
	for _, row := range m.all {
		if row.Checked {
			out[row.Mod.Key] = true
		}
	}
	return out
}

func (m *modTableModel) Counts() (client, server, both, unknown, auto int) {
	for _, row := range m.all {
		switch row.Mod.Side {
		case core.SideClient:
			client++
		case core.SideServer:
			server++
		case core.SideBoth:
			both++
		default:
			unknown++
		}
		if row.Mod.AutoRemove && row.Mod.Removable {
			auto++
		}
	}
	return
}

func modStatusText(mod *core.Mod) string {
	if mod.KeepConfirmed {
		return "已确认保留"
	}
	if mod.Conflict != "" {
		return "冲突 · 请确认"
	}
	switch mod.Side {
	case core.SideClient:
		if mod.Risky {
			return "仅客户端 · 高风险"
		}
		return "仅客户端"
	case core.SideServer:
		return "服务端必需 · 锁定"
	case core.SideBoth:
		return "双端兼容"
	default:
		return "未知 · 请确认"
	}
}

func modSummary(mods []*core.Mod) string {
	client, server, both, unknown, auto, confirmed := 0, 0, 0, 0, 0, 0
	for _, m := range mods {
		switch m.Side {
		case core.SideClient:
			client++
		case core.SideServer:
			server++
		case core.SideBoth:
			both++
		default:
			unknown++
		}
		if m.AutoRemove && m.Removable {
			auto++
		}
		if m.KeepConfirmed {
			confirmed++
		}
	}
	return fmt.Sprintf("共 %d 个 Mod · 自动剔除 %d · 已确认保留 %d · 仅客户端 %d · 服务端必需 %d · 双端 %d · 未知 %d",
		len(mods), auto, confirmed, client, server, both, unknown)
}

func statusFilterValue(index int) string {
	switch index {
	case 1:
		return "auto"
	case 2:
		return "confirmed"
	case 3:
		return "unknown"
	case 4:
		return "client"
	default:
		return ""
	}
}
