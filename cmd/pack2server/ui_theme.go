//go:build windows
// +build windows

package main

import "github.com/lxn/walk"

var (
	uiTheme          = "system"
	uiHeaderBG       = walk.RGB(20, 48, 44)
	uiHeaderText     = walk.RGB(244, 250, 247)
	uiHeaderSubtext  = walk.RGB(166, 205, 194)
	uiHintColor      = walk.RGB(92, 104, 100)
	uiPageBackground = walk.RGB(245, 247, 246)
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
		uiTextColor = walk.RGB(235, 241, 238)
	case "light":
		uiHeaderBG = walk.RGB(20, 48, 44)
		uiHeaderText = walk.RGB(244, 250, 247)
		uiHeaderSubtext = walk.RGB(166, 205, 194)
		uiHintColor = walk.RGB(92, 104, 100)
		uiPageBackground = walk.RGB(245, 247, 246)
		uiTextColor = walk.RGB(32, 36, 35)
	default:
		uiHeaderBG = walk.RGB(20, 48, 44)
		uiHeaderText = walk.RGB(244, 250, 247)
		uiHeaderSubtext = walk.RGB(166, 205, 194)
		uiHintColor = walk.RGB(92, 104, 100)
		uiPageBackground = walk.RGB(245, 247, 246)
		uiTextColor = walk.RGB(32, 36, 35)
	}
}

func applyThemeToContent(root walk.Widget) {
	if uiTheme != "dark" || root == nil {
		return
	}
	dark := walk.RGB(36, 42, 44)
	text := walk.RGB(232, 240, 236)
	brush, _ := walk.NewSolidColorBrush(dark)
	if brush == nil {
		return
	}
	var walkWidget func(w walk.Widget)
	walkWidget = func(w walk.Widget) {
		switch x := w.(type) {
		case *walk.GroupBox:
			x.SetBackground(brush)
		case *walk.Composite:
			x.SetBackground(brush)
		case *walk.TabPage:
			x.SetBackground(brush)
		case *walk.Label:
			x.SetTextColor(text)
		}
		if c, ok := w.(walk.Container); ok {
			for i := 0; i < c.Children().Len(); i++ {
				walkWidget(c.Children().At(i))
			}
		}
	}
	walkWidget(root)
}
