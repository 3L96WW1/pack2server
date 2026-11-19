package core

import (
	"fmt"
	"strconv"
	"strings"
)

// ServerProperty describes one editable server.properties entry.
type ServerProperty struct {
	Key         string
	Label       string
	Type        string // bool, int, enum, string
	Default     string
	Options     []string
	Description string
}

// KnownServerProperties covers the common vanilla server.properties keys.
// Minecraft ignores unknown keys, and the UI also permits adding custom keys.
func KnownServerProperties() []ServerProperty {
	return []ServerProperty{
		{Key: "server-port", Label: "服务器端口", Type: "int", Default: "25565", Description: "客户端连接端口，默认 25565"},
		{Key: "server-ip", Label: "绑定 IP", Type: "string", Default: "", Description: "留空表示监听所有网卡；一般不要填写内网 IP"},
		{Key: "motd", Label: "服务器描述", Type: "string", Default: "A Minecraft Server", Description: "服务器列表显示的描述，支持颜色代码"},
		{Key: "max-players", Label: "最大玩家数", Type: "int", Default: "20", Description: "允许同时在线的最大玩家数量"},
		{Key: "online-mode", Label: "正版验证", Type: "bool", Default: "true", Description: "是否验证 Mojang 登录；离线服需设为 false"},
		{Key: "white-list", Label: "启用白名单", Type: "bool", Default: "false", Description: "只允许 whitelist.json 中的玩家进入"},
		{Key: "enforce-whitelist", Label: "强制白名单", Type: "bool", Default: "false", Description: "白名单变更后立即踢出不在名单中的玩家"},
		{Key: "pvp", Label: "允许 PVP", Type: "bool", Default: "true", Description: "玩家之间是否可以互相伤害"},
		{Key: "allow-flight", Label: "允许飞行", Type: "bool", Default: "false", Description: "生存模式下是否允许飞行；插件服常设为 true"},
		{Key: "difficulty", Label: "游戏难度", Type: "enum", Default: "normal", Options: []string{"peaceful", "easy", "normal", "hard"}, Description: "peaceful/easy/normal/hard"},
		{Key: "gamemode", Label: "默认游戏模式", Type: "enum", Default: "survival", Options: []string{"survival", "creative", "adventure", "spectator"}, Description: "新玩家默认游戏模式"},
		{Key: "force-gamemode", Label: "强制游戏模式", Type: "bool", Default: "false", Description: "玩家每次登录都重置为默认模式"},
		{Key: "level-name", Label: "世界名称", Type: "string", Default: "world", Description: "世界文件夹名称"},
		{Key: "level-seed", Label: "世界种子", Type: "string", Default: "", Description: "生成世界使用的种子，留空随机"},
		{Key: "level-type", Label: "世界类型", Type: "string", Default: "minecraft:normal", Description: "minecraft:normal / flat / large_biomes / amplified 等"},
		{Key: "generate-structures", Label: "生成结构", Type: "bool", Default: "true", Description: "是否生成村庄、要塞等结构"},
		{Key: "spawn-protection", Label: "出生点保护半径", Type: "int", Default: "16", Description: "出生点附近非 OP 不能破坏的半径"},
		{Key: "view-distance", Label: "视距", Type: "int", Default: "10", Description: "服务端发送给客户端的区块距离"},
		{Key: "simulation-distance", Label: "模拟距离", Type: "int", Default: "10", Description: "实体和方块更新的区块距离"},
		{Key: "max-world-size", Label: "最大世界边界", Type: "int", Default: "29999984", Description: "世界边界最大半径"},
		{Key: "allow-nether", Label: "允许下界", Type: "bool", Default: "true", Description: "是否允许玩家进入下界"},
		{Key: "hardcore", Label: "极限模式", Type: "bool", Default: "false", Description: "死亡后是否自动封禁玩家"},
		{Key: "enable-command-block", Label: "启用命令方块", Type: "bool", Default: "false", Description: "是否允许命令方块运行"},
		{Key: "op-permission-level", Label: "OP 权限等级", Type: "int", Default: "4", Description: "OP 默认权限等级，通常 4"},
		{Key: "function-permission-level", Label: "函数权限等级", Type: "int", Default: "2", Description: "函数命令默认权限等级"},
		{Key: "player-idle-timeout", Label: "挂机踢出时间", Type: "int", Default: "0", Description: "分钟；0 表示不踢出"},
		{Key: "pause-when-empty-seconds", Label: "空服暂停秒数", Type: "int", Default: "0", Description: "没有玩家时暂停游戏，0 表示关闭"},
		{Key: "enable-query", Label: "启用 Query", Type: "bool", Default: "false", Description: "开放 GameSpy4 查询协议"},
		{Key: "query.port", Label: "Query 端口", Type: "int", Default: "25565", Description: "Query 查询端口"},
		{Key: "enable-rcon", Label: "启用 RCON", Type: "bool", Default: "false", Description: "启用远程控制台；请设置强密码"},
		{Key: "rcon.port", Label: "RCON 端口", Type: "int", Default: "25575", Description: "RCON 监听端口"},
		{Key: "rcon.password", Label: "RCON 密码", Type: "string", Default: "", Description: "RCON 密码，启用 RCON 时必须修改"},
		{Key: "broadcast-rcon-to-ops", Label: "广播 RCON 到 OP", Type: "bool", Default: "true", Description: "RCON 命令输出是否广播给 OP"},
		{Key: "enable-status", Label: "启用状态查询", Type: "bool", Default: "true", Description: "是否响应服务器列表状态查询"},
		{Key: "hide-online-players", Label: "隐藏在线玩家", Type: "bool", Default: "false", Description: "服务器列表是否隐藏在线玩家列表"},
		{Key: "network-compression-threshold", Label: "网络压缩阈值", Type: "int", Default: "256", Description: "数据包压缩阈值，-1 禁用"},
		{Key: "prevent-proxy-connections", Label: "阻止代理连接", Type: "bool", Default: "false", Description: "是否阻止通过代理/VPN 的连接"},
		{Key: "use-native-transport", Label: "使用原生传输", Type: "bool", Default: "true", Description: "Linux 上启用原生网络传输优化"},
		{Key: "sync-chunk-writes", Label: "同步区块写入", Type: "bool", Default: "true", Description: "是否同步写入区块，关闭可提升性能但降低安全性"},
		{Key: "rate-limit", Label: "数据包速率限制", Type: "int", Default: "0", Description: "每秒最大数据包数，0 表示不限制"},
		{Key: "accepts-transfers", Label: "接受转移连接", Type: "bool", Default: "false", Description: "是否接受其他服务器转移来的玩家"},
		{Key: "resource-pack", Label: "资源包 URL", Type: "string", Default: "", Description: "服务器资源包的下载地址"},
		{Key: "resource-pack-sha1", Label: "资源包 SHA1", Type: "string", Default: "", Description: "资源包哈希，留空则不校验"},
		{Key: "resource-pack-prompt", Label: "资源包提示", Type: "string", Default: "", Description: "下载资源包时显示的提示"},
		{Key: "require-resource-pack", Label: "强制资源包", Type: "bool", Default: "false", Description: "拒绝资源包的玩家是否踢出"},
		{Key: "spawn-animals", Label: "生成动物", Type: "bool", Default: "true", Description: "是否生成被动生物"},
		{Key: "spawn-monsters", Label: "生成怪物", Type: "bool", Default: "true", Description: "是否生成敌对生物"},
		{Key: "spawn-npcs", Label: "生成 NPC", Type: "bool", Default: "true", Description: "是否生成村民等 NPC"},
		{Key: "max-tick-time", Label: "最大 tick 时间", Type: "int", Default: "60000", Description: "单 tick 超时毫秒数，-1 禁用 watchdog"},
		{Key: "max-build-height", Label: "最大建造高度", Type: "int", Default: "320", Description: "旧版本世界最大建造高度"},
		{Key: "enforce-secure-profile", Label: "强制安全签名", Type: "bool", Default: "true", Description: "是否要求玩家使用签名聊天"},
		{Key: "enable-jmx-monitoring", Label: "启用 JMX 监控", Type: "bool", Default: "false", Description: "开启 JVM JMX 监控"},
		{Key: "debug", Label: "调试模式", Type: "bool", Default: "false", Description: "输出额外调试信息，通常关闭"},
		{Key: "bug-report-link", Label: "问题报告链接", Type: "string", Default: "", Description: "客户端崩溃报告中的反馈链接"},
		{Key: "initial-enabled-packs", Label: "初始启用数据包", Type: "string", Default: "vanilla", Description: "首次生成世界时启用的数据包"},
		{Key: "initial-disabled-packs", Label: "初始禁用数据包", Type: "string", Default: "", Description: "首次生成世界时禁用的数据包"},
		{Key: "text-filtering-config", Label: "文本过滤配置", Type: "string", Default: "", Description: "聊天文本过滤服务配置"},
	}
}

// DefaultServerPropertyValues returns defaults for all known properties.
func DefaultServerPropertyValues() map[string]string {
	out := make(map[string]string)
	for _, p := range KnownServerProperties() {
		out[p.Key] = p.Default
	}
	return out
}

// KnownServerPropertyMap returns the known properties indexed by key.
func KnownServerPropertyMap() map[string]ServerProperty {
	out := make(map[string]ServerProperty)
	for _, p := range KnownServerProperties() {
		out[p.Key] = p
	}
	return out
}

func validateServerPropertyValue(p ServerProperty, value string) error {
	value = strings.TrimSpace(value)
	switch p.Type {
	case "bool":
		if value != "true" && value != "false" {
			return fmt.Errorf("%s 必须是 true 或 false", p.Key)
		}
	case "int":
		if _, err := strconv.Atoi(value); err != nil {
			return fmt.Errorf("%s 必须是整数", p.Key)
		}
	case "enum":
		valid := false
		for _, option := range p.Options {
			if value == option {
				valid = true
				break
			}
		}
		if !valid {
			return fmt.Errorf("%s 必须是 %s 之一", p.Key, strings.Join(p.Options, "/"))
		}
	}
	return nil
}

// ValidateServerProperty validates a known key, or accepts unknown custom keys.
func ValidateServerProperty(key, value string) error {
	p, ok := KnownServerPropertyMap()[key]
	if !ok {
		return nil
	}
	return validateServerPropertyValue(p, value)
}

// MOTDColorPreset is a Minecraft text color that can be applied to the MOTD.
type MOTDColorPreset struct {
	Name string
	Code string
}

func MOTDColorPresets() []MOTDColorPreset {
	return []MOTDColorPreset{
		{"默认（白色）", "f"},
		{"黑色", "0"},
		{"深蓝色", "1"},
		{"深绿色", "2"},
		{"青色", "3"},
		{"深红色", "4"},
		{"紫色", "5"},
		{"金色", "6"},
		{"灰色", "7"},
		{"深灰色", "8"},
		{"蓝色", "9"},
		{"绿色", "a"},
		{"亮青色", "b"},
		{"红色", "c"},
		{"粉色", "d"},
		{"黄色", "e"},
	}
}

// ApplyMOTDColor prefixes text with a Minecraft color code, replacing an
// existing leading color code.
func ApplyMOTDColor(text, code string) string {
	text = strings.TrimSpace(text)
	if strings.HasPrefix(text, "§") && len([]rune(text)) >= 2 {
		text = string([]rune(text)[2:])
	}
	if code == "" {
		return text
	}
	return "§" + code + text
}
