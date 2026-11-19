//go:build windows
// +build windows

package main

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

type appSettings struct {
	JavaPath            string `json:"java_path"`
	Theme               string `json:"theme"`
	DefaultOutput       string `json:"default_output"`
	DefaultMemoryMin    string `json:"default_memory_min"`
	DefaultMemoryMax    string `json:"default_memory_max"`
	DefaultPort         int    `json:"default_port"`
	AutoOpenOutput      bool   `json:"auto_open_output"`
	ConfirmOverwrite    bool   `json:"confirm_overwrite"`
	UseModrinth         bool   `json:"use_modrinth"`
	DefaultAutoDownload bool   `json:"default_auto_download"`
	HTTPProxy           string `json:"http_proxy"`
	ContinueWithoutCore bool   `json:"continue_without_core"`
}

var settingMemoryRE = regexp.MustCompile(`(?i)^[1-9][0-9]*[MG]$`)

func defaultAppSettings() appSettings {
	return appSettings{
		Theme:               "system",
		DefaultMemoryMin:    "4G",
		DefaultMemoryMax:    "4G",
		DefaultPort:         25565,
		AutoOpenOutput:      true,
		ConfirmOverwrite:    true,
		UseModrinth:         true,
		DefaultAutoDownload: true,
		ContinueWithoutCore: true,
	}
}

func appSettingsPath() string {
	dir, err := os.UserConfigDir()
	if err != nil || dir == "" {
		dir, _ = os.UserHomeDir()
	}
	return filepath.Join(dir, "Pack2Server", "settings.json")
}

func loadAppSettings() appSettings {
	settings := defaultAppSettings()
	data, err := os.ReadFile(appSettingsPath())
	if err != nil {
		return settings
	}
	_ = json.Unmarshal(data, &settings)
	settings.normalize()
	return settings
}

func (s *appSettings) normalize() {
	if s.Theme != "light" && s.Theme != "dark" {
		s.Theme = "system"
	}
	if !settingMemoryRE.MatchString(strings.TrimSpace(s.DefaultMemoryMin)) {
		s.DefaultMemoryMin = "4G"
	}
	if !settingMemoryRE.MatchString(strings.TrimSpace(s.DefaultMemoryMax)) {
		s.DefaultMemoryMax = "4G"
	}
	if s.DefaultPort < 1 || s.DefaultPort > 65535 {
		s.DefaultPort = 25565
	}
	s.JavaPath = strings.TrimSpace(s.JavaPath)
	s.HTTPProxy = strings.TrimSpace(s.HTTPProxy)
	s.DefaultOutput = strings.TrimSpace(s.DefaultOutput)
}

func saveAppSettings(s appSettings) error {
	s.normalize()
	path := appSettingsPath()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(path, append(data, '\n'), 0o644)
}

func applyProxySetting(proxy string) {
	proxy = strings.TrimSpace(proxy)
	if proxy == "" {
		_ = os.Unsetenv("HTTP_PROXY")
		_ = os.Unsetenv("HTTPS_PROXY")
		return
	}
	_ = os.Setenv("HTTP_PROXY", proxy)
	_ = os.Setenv("HTTPS_PROXY", proxy)
}
