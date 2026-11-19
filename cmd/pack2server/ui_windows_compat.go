//go:build windows
// +build windows

package main

import (
	"fmt"
	"os"
	"path/filepath"

	"golang.org/x/sys/windows"
)

var uiFontFamily = "Microsoft YaHei UI"

// chooseUIFont selects a font that exists on both client Windows and English
// Windows Server installations. Windows font linking still handles CJK glyphs
// when the UI font itself is a Latin font.
func chooseUIFont() string {
	windir := os.Getenv("WINDIR")
	if windir == "" {
		windir = `C:\Windows`
	}
	candidates := []struct {
		file string
		name string
	}{
		{"msyh.ttc", "Microsoft YaHei UI"},
		{"msyh.ttf", "Microsoft YaHei"},
		{"simsun.ttc", "SimSun"},
		{"segoeui.ttf", "Segoe UI"},
	}
	for _, candidate := range candidates {
		if _, err := os.Stat(filepath.Join(windir, "Fonts", candidate.file)); err == nil {
			return candidate.name
		}
	}
	return "Segoe UI"
}

func windowsOSDescription() string {
	major, minor, build := windows.RtlGetNtVersionNumbers()
	version := windows.RtlGetVersion()
	edition := "Windows"
	if version.ProductType == 3 {
		edition = "Windows Server"
	} else if build >= 22000 {
		edition = "Windows 11"
	} else {
		edition = "Windows 10"
	}
	return fmt.Sprintf("%s %d.%d build %d", edition, major, minor, build)
}

// checkWindowsVersion is a diagnostic, not a hard block. Pack2Server targets
// Windows 10/11 and Windows Server 2022/2025 Desktop Experience.
func checkWindowsVersion() error {
	major, _, build := windows.RtlGetNtVersionNumbers()
	if major < 10 || (major == 10 && build < 17763) {
		return fmt.Errorf("当前系统版本不受支持：%s。需要 Windows 10/11 或 Windows Server 2022/2025 Desktop Experience", windowsOSDescription())
	}
	return nil
}
