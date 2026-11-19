package core

import (
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
)

var memorySettingRE = regexp.MustCompile(`(?i)^[1-9][0-9]*[MG]$`)

// Validate checks values that would otherwise produce a broken server.properties
// or invalid Java arguments.
func (s ServerSettings) Validate() error {
	if !memorySettingRE.MatchString(strings.TrimSpace(s.MemoryMin)) {
		return fmt.Errorf("最小内存格式应为 512M 或 4G")
	}
	if !memorySettingRE.MatchString(strings.TrimSpace(s.MemoryMax)) {
		return fmt.Errorf("最大内存格式应为 512M 或 4G")
	}
	if s.Port < 1 || s.Port > 65535 {
		return fmt.Errorf("服务器端口必须在 1-65535 之间")
	}
	if strings.TrimSpace(s.MOTD) == "" {
		return fmt.Errorf("服务器描述不能为空")
	}
	if strings.ContainsAny(s.MOTD, "\r\n") || len([]rune(s.MOTD)) > 100 {
		return fmt.Errorf("服务器描述不能超过 100 个字符，且不能包含换行")
	}
	if s.MaxPlayers < 1 || s.MaxPlayers > 1000 {
		return fmt.Errorf("最大玩家数必须在 1-1000 之间")
	}
	if s.ViewDistance < 2 || s.ViewDistance > 32 {
		return fmt.Errorf("视距必须在 2-32 之间")
	}
	if s.SimulationDistance < 2 || s.SimulationDistance > 32 {
		return fmt.Errorf("模拟距离必须在 2-32 之间")
	}
	switch strings.ToLower(s.Difficulty) {
	case "peaceful", "easy", "normal", "hard":
	default:
		return fmt.Errorf("难度必须是 peaceful/easy/normal/hard")
	}
	switch strings.ToLower(s.Gamemode) {
	case "survival", "creative", "adventure", "spectator":
	default:
		return fmt.Errorf("游戏模式必须是 survival/creative/adventure/spectator")
	}
	if strings.TrimSpace(s.LevelName) == "" || strings.ContainsAny(s.LevelName, `/\`) || strings.Contains(s.LevelName, "..") {
		return fmt.Errorf("世界名称不能为空，且不能包含斜杠或 ..")
	}
	return nil
}

// BuildServerProperties merges settings into an existing server.properties.
// Unknown keys and comments are preserved.
func BuildServerProperties(existing []byte, s ServerSettings) []byte {
	desired := map[string]string{}
	for key, value := range s.Properties {
		if strings.TrimSpace(key) != "" {
			desired[strings.TrimSpace(key)] = strings.TrimSpace(value)
		}
	}
	for key, value := range map[string]string{
		"server-port":          fmt.Sprintf("%d", s.Port),
		"motd":                 s.MOTD,
		"max-players":          fmt.Sprintf("%d", s.MaxPlayers),
		"online-mode":          boolString(s.OnlineMode),
		"allow-flight":         boolString(s.AllowFlight),
		"white-list":           boolString(s.WhiteList),
		"pvp":                  boolString(s.PVP),
		"enable-command-block": boolString(s.CommandBlocks),
		"difficulty":           strings.ToLower(s.Difficulty),
		"view-distance":        fmt.Sprintf("%d", s.ViewDistance),
		"simulation-distance":  fmt.Sprintf("%d", s.SimulationDistance),
		"level-name":           s.LevelName,
		"gamemode":             strings.ToLower(s.Gamemode),
	} {
		desired[key] = value
	}
	seen := make(map[string]bool)
	lines := strings.Split(strings.ReplaceAll(string(existing), "\r\n", "\n"), "\n")
	out := make([]string, 0, len(lines)+len(desired))
	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" || strings.HasPrefix(trimmed, "#") {
			out = append(out, line)
			continue
		}
		key, _, ok := strings.Cut(trimmed, "=")
		key = strings.TrimSpace(key)
		if !ok {
			out = append(out, line)
			continue
		}
		if value, exists := desired[key]; exists {
			out = append(out, key+"="+value)
			seen[key] = true
		} else {
			out = append(out, line)
		}
	}
	for _, key := range []string{
		"server-port", "motd", "max-players", "online-mode", "allow-flight",
		"white-list", "pvp", "enable-command-block", "difficulty",
		"view-distance", "simulation-distance", "level-name", "gamemode",
	} {
		if !seen[key] {
			out = append(out, key+"="+desired[key])
			seen[key] = true
		}
	}
	extra := make([]string, 0)
	for key := range desired {
		if !seen[key] {
			extra = append(extra, key)
		}
	}
	sort.Strings(extra)
	for _, key := range extra {
		out = append(out, key+"="+desired[key])
	}
	return []byte(strings.Join(out, "\n") + "\n")
}

func boolString(value bool) string {
	if value {
		return "true"
	}
	return "false"
}

// ExistingServerSettings reads server.properties from a pack, falling back to
// defaults for missing keys.
func (p *Pack) ExistingServerSettings() ServerSettings {
	settings := DefaultServerSettings()
	var entry *FileEntry
	for rel, e := range p.Entries {
		if strings.EqualFold(filepathBase(rel), "server.properties") {
			entry = e
			break
		}
	}
	if entry == nil {
		return settings
	}
	data, err := os.ReadFile(entry.Abs)
	if err != nil {
		return settings
	}
	values := make(map[string]string)
	for _, line := range strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		key, value, ok := strings.Cut(line, "=")
		if ok {
			values[strings.TrimSpace(key)] = strings.TrimSpace(value)
		}
	}
	settings.Properties = make(map[string]string, len(values))
	for key, value := range values {
		if err := ValidateServerProperty(key, value); err == nil {
			settings.Properties[key] = value
		}
	}
	applyString := func(key string, dst *string) {
		if value := values[key]; value != "" {
			*dst = value
		}
	}
	applyInt := func(key string, dst *int) {
		if value := values[key]; value != "" {
			var n int
			if _, err := fmt.Sscanf(value, "%d", &n); err == nil {
				*dst = n
			}
		}
	}
	applyBool := func(key string, dst *bool) {
		if value, ok := values[key]; ok {
			*dst = strings.EqualFold(value, "true")
		}
	}
	applyString("motd", &settings.MOTD)
	applyString("difficulty", &settings.Difficulty)
	applyString("level-name", &settings.LevelName)
	applyString("gamemode", &settings.Gamemode)
	applyInt("server-port", &settings.Port)
	applyInt("max-players", &settings.MaxPlayers)
	applyInt("view-distance", &settings.ViewDistance)
	applyInt("simulation-distance", &settings.SimulationDistance)
	applyBool("online-mode", &settings.OnlineMode)
	applyBool("allow-flight", &settings.AllowFlight)
	applyBool("white-list", &settings.WhiteList)
	applyBool("pvp", &settings.PVP)
	applyBool("enable-command-block", &settings.CommandBlocks)
	return settings
}

func filepathBase(rel string) string {
	rel = strings.ReplaceAll(rel, "\\", "/")
	if i := strings.LastIndexByte(rel, '/'); i >= 0 {
		return rel[i+1:]
	}
	return rel
}
