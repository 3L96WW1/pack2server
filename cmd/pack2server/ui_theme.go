//go:build windows
// +build windows

package main

import (
	"github.com/lxn/walk"
	"github.com/lxn/win"
	"golang.org/x/sys/windows"
)

var (
	uiTheme          = "system"
	uiHeaderBG       = walk.RGB(20, 48, 44)
	uiHeaderText     = walk.RGB(244, 250, 247)
	uiHeaderSubtext  = walk.RGB(166, 205, 194)
	uiHintColor      = walk.RGB(92, 104, 100)
	uiPageBackground = walk.RGB(245, 247, 246)
	uiCardBackground = walk.RGB(255, 255, 255)
	uiTextColor      = walk.RGB(32, 36, 35)
)

func applyThemeDefaults(theme string) {
	uiTheme = theme
	switch theme {
	case "dark":
		uiHeaderBG = walk.RGB(18, 25, 27)
		uiHeaderText = walk.RGB(240, 248, 245)
		uiHeaderSubtext = walk.RGB(160, 194, 184)
		uiHintColor = walk.RGB(174, 191, 186)
		uiPageBackground = walk.RGB(32, 38, 40)
		uiCardBackground = walk.RGB(40, 47, 49)
		uiTextColor = walk.RGB(235, 241, 238)
	case "light":
		uiHeaderBG = walk.RGB(20, 48, 44)
		uiHeaderText = walk.RGB(244, 250, 247)
		uiHeaderSubtext = walk.RGB(166, 205, 194)
		uiHintColor = walk.RGB(92, 104, 100)
		uiPageBackground = walk.RGB(245, 247, 246)
		uiCardBackground = walk.RGB(255, 255, 255)
		uiTextColor = walk.RGB(32, 36, 35)
	default:
		applyThemeDefaults("light")
	}
}

func applyThemeToContent(root walk.Widget) {
	if root == nil {
		return
	}
	cardBrush, err := walk.NewSolidColorBrush(uiCardBackground)
	if err != nil {
		return
	}
	text := uiTextColor
	dark := uiTheme == "dark"
	setExplorerTheme := func(hwnd win.HWND) {
		if hwnd == 0 {
			return
		}
		if dark {
			theme, _ := windows.UTF16PtrFromString("DarkMode_Explorer")
			_ = win.SetWindowTheme(hwnd, theme, nil)
		}
	}
	var visit func(w walk.Widget)
	visit = func(w walk.Widget) {
		switch x := w.(type) {
		case *walk.GroupBox:
			x.SetBackground(cardBrush)
			setExplorerTheme(x.Handle())
		case *walk.Composite:
			x.SetBackground(cardBrush)
			setExplorerTheme(x.Handle())
		case *walk.TabPage:
			x.SetBackground(cardBrush)
			setExplorerTheme(x.Handle())
		case *walk.TabWidget:
			x.SetBackground(cardBrush)
			setExplorerTheme(x.Handle())
		case *walk.Label:
			x.SetTextColor(text)
		case *walk.LineEdit:
			x.SetBackground(cardBrush)
			x.SetTextColor(text)
		case *walk.TextEdit:
			x.SetBackground(cardBrush)
			x.SetTextColor(text)
		case *walk.ComboBox:
			x.SetBackground(cardBrush)
			setExplorerTheme(x.Handle())
		case *walk.CheckBox:
			x.SetBackground(cardBrush)
			setExplorerTheme(x.Handle())
		case *walk.TableView:
			x.SetBackground(cardBrush)
			setExplorerTheme(x.Handle())
		}
		if c, ok := w.(walk.Container); ok {
			for i := 0; i < c.Children().Len(); i++ {
				visit(c.Children().At(i))
			}
		}
	}
	visit(root)
}
