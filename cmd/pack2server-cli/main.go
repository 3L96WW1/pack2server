package main

import (
	"flag"
	"fmt"
	"os"
	"sort"
	"strings"
	"time"

	"pack2server/internal/core"
)

func main() {
	if len(os.Args) < 2 {
		usage()
		os.Exit(2)
	}
	switch os.Args[1] {
	case "scan":
		runScan(os.Args[2:])
	case "convert":
		runConvert(os.Args[2:])
	case "clean":
		runClean(os.Args[2:])
	case "version", "-v", "--version":
		fmt.Println("Pack2Server", core.Version)
	case "help", "-h", "--help":
		usage()
	default:
		fmt.Fprintf(os.Stderr, "未知命令: %s\n\n", os.Args[1])
		usage()
		os.Exit(2)
	}
}

func usage() {
	fmt.Print(`Pack2Server - Minecraft 客户端整合包转服务端工具（命令行版）

用法:
  pack2server-cli scan <整合包.zip|文件夹> [--offline]
  pack2server-cli convert <整合包.zip|文件夹> --out <输出目录> [选项]
  pack2server-cli clean <Mods文件夹|ZIP|JAR> --out <输出目录> [选项]

convert 选项:
  --name      包名（默认 ServerFiles）
  --version   版本号；填写后自动追加为 ServerFiles-1.0.0
  --format    zip（默认）或 folder
  --offline   不查询 Modrinth
  --overwrite 覆盖已有输出
  --all      自动勾选所有可移除 Mod（默认只勾选自动判定的客户端 Mod）

clean 选项:
  --name      输出名（默认 Mods）
  --version   版本号（可选）
  --format    folder（默认）或 zip
  --offline   不查询 Modrinth
  --overwrite 覆盖已有输出

示例:
  pack2server-cli convert ./ClientPack.zip --out ./output --name ServerFiles --version 1.0.0
  pack2server-cli clean ./mods --out ./output --format zip --name Mods
`)
}

func runScan(args []string) {
	fs := flag.NewFlagSet("scan", flag.ExitOnError)
	offline := fs.Bool("offline", false, "不查询 Modrinth")
	fs.Parse(normalizeFlagArgs(args, map[string]bool{"out": true, "name": true, "version": true, "format": true}))
	if fs.NArg() < 1 {
		fmt.Fprintln(os.Stderr, "请指定整合包路径")
		os.Exit(2)
	}
	start := time.Now()
	p, err := core.OpenPack(fs.Arg(0), core.ScanOptions{Online: !*offline, Progress: cliProgress})
	if err != nil {
		fatal(err)
	}
	defer p.Close()
	printPack(p)
	fmt.Printf("扫描用时 %s\n", time.Since(start).Round(time.Millisecond))
}

func runConvert(args []string) {
	fs := flag.NewFlagSet("convert", flag.ExitOnError)
	out := fs.String("out", "", "输出目录")
	name := fs.String("name", "ServerFiles", "输出包名")
	version := fs.String("version", "", "版本号")
	format := fs.String("format", "zip", "zip 或 folder")
	offline := fs.Bool("offline", false, "不查询 Modrinth")
	overwrite := fs.Bool("overwrite", false, "覆盖已有输出")
	all := fs.Bool("all", false, "勾选所有可移除 Mod")
	fs.Parse(normalizeFlagArgs(args, map[string]bool{"out": true, "name": true, "version": true, "format": true}))
	if fs.NArg() < 1 {
		fmt.Fprintln(os.Stderr, "请指定整合包路径")
		os.Exit(2)
	}
	if *out == "" {
		fmt.Fprintln(os.Stderr, "请使用 --out 指定输出目录")
		os.Exit(2)
	}
	outputFormat, err := parseFormat(*format)
	if err != nil {
		fatal(err)
	}
	p, err := core.OpenPack(fs.Arg(0), core.ScanOptions{Online: !*offline, Progress: cliProgress})
	if err != nil {
		fatal(err)
	}
	defer p.Close()
	printPack(p)
	exclude := make(map[string]bool)
	for _, m := range p.Mods {
		if *all && m.Removable {
			exclude[m.Key] = true
		} else if m.AutoRemove && m.Removable {
			exclude[m.Key] = true
		}
	}
	result, err := p.Convert(core.ConvertOptions{
		OutputDir:             *out,
		Name:                  *name,
		Version:               *version,
		AddVersion:            strings.TrimSpace(*version) != "",
		Format:                outputFormat,
		Exclude:               exclude,
		RemoveClientResources: true,
		GenerateScripts:       true,
		GenerateServerConfig:  true,
		Overwrite:             *overwrite,
		Progress:              cliProgress,
	})
	if err != nil {
		fatal(err)
	}
	fmt.Printf("\n完成: %s\nMod: 保留 %d，剔除 %d；文件 %d 个\n", result.OutputPath, result.ModsKept, len(result.ModsRemoved), result.FilesWritten)
	printWarnings(result.Warnings)
}

func runClean(args []string) {
	fs := flag.NewFlagSet("clean", flag.ExitOnError)
	out := fs.String("out", "", "输出目录")
	name := fs.String("name", "Mods", "输出名")
	version := fs.String("version", "", "版本号")
	format := fs.String("format", "folder", "folder 或 zip")
	offline := fs.Bool("offline", false, "不查询 Modrinth")
	overwrite := fs.Bool("overwrite", false, "覆盖已有输出")
	all := fs.Bool("all", false, "勾选所有可移除 Mod")
	fs.Parse(normalizeFlagArgs(args, map[string]bool{"out": true, "name": true, "version": true, "format": true}))
	if fs.NArg() < 1 {
		fmt.Fprintln(os.Stderr, "请指定 Mods 文件夹、ZIP 或 JAR")
		os.Exit(2)
	}
	if *out == "" {
		fmt.Fprintln(os.Stderr, "请使用 --out 指定输出目录")
		os.Exit(2)
	}
	outputFormat, err := parseFormat(*format)
	if err != nil {
		fatal(err)
	}
	inputs := []string{fs.Arg(0)}
	session, err := core.OpenModsInputs(inputs, core.ScanOptions{Online: !*offline, Progress: cliProgress})
	if err != nil {
		fatal(err)
	}
	defer session.Close()
	printMods(session.Mods, session.Warnings)
	exclude := make(map[string]bool)
	for _, m := range session.Mods {
		if *all && m.Removable {
			exclude[m.Key] = true
		} else if m.AutoRemove && m.Removable {
			exclude[m.Key] = true
		}
	}
	result, err := session.Clean(core.CleanOptions{
		OutputDir:  *out,
		Name:       *name,
		Version:    *version,
		AddVersion: strings.TrimSpace(*version) != "",
		Format:     outputFormat,
		Exclude:    exclude,
		Overwrite:  *overwrite,
		Progress:   cliProgress,
	})
	if err != nil {
		fatal(err)
	}
	fmt.Printf("\n完成: %s\n保留 %d 个 Mod，剔除 %d 个\n", result.OutputPath, result.Kept, len(result.Removed))
	printWarnings(result.Warnings)
}

func parseFormat(value string) (core.OutputFormat, error) {
	switch strings.ToLower(strings.TrimSpace(value)) {
	case "zip":
		return core.FormatZip, nil
	case "folder", "dir", "directory":
		return core.FormatFolder, nil
	default:
		return "", fmt.Errorf("未知格式 %q，使用 zip 或 folder", value)
	}
}

func printPack(p *core.Pack) {
	fmt.Printf("整合包: %s\n类型: %s\nMinecraft: %s\n加载器: %s %s\n\n",
		p.Input, p.Kind, fallback(p.MinecraftVersion), fallback(p.Loader), p.LoaderVersion)
	printMods(p.Mods, p.Warnings)
}

func printMods(mods []*core.Mod, warnings []string) {
	sort.SliceStable(mods, func(i, j int) bool { return strings.ToLower(mods[i].FileName) < strings.ToLower(mods[j].FileName) })
	client, server, both, unknown := 0, 0, 0, 0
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
	}
	fmt.Printf("Mod 总数: %d  |  仅客户端: %d  服务端必需: %d  双端: %d  未知: %d\n\n", len(mods), client, server, both, unknown)
	statuses := map[core.Side]string{
		core.SideClient: "仅客户端", core.SideServer: "服务端必需", core.SideBoth: "双端", core.SideUnknown: "未知",
	}
	for _, m := range mods {
		fmt.Printf("[%-8s] %-55s %s\n", statuses[m.Side], truncate(m.FileName, 55), truncate(m.Reason, 70))
	}
	printWarnings(warnings)
}

func printWarnings(warnings []string) {
	if len(warnings) == 0 {
		return
	}
	fmt.Println("\n警告:")
	for _, warning := range warnings {
		fmt.Println("-", warning)
	}
}

func fallback(s string) string {
	if strings.TrimSpace(s) == "" {
		return "未知"
	}
	return s
}

func truncate(s string, n int) string {
	r := []rune(s)
	if len(r) <= n {
		return s
	}
	return string(r[:n-1]) + "…"
}

func cliProgress(p core.Progress) {
	if p.Total <= 0 {
		return
	}
	// Avoid flooding test logs; print at most about ten updates per stage.
	if p.Done != p.Total && p.Done%max(1, p.Total/10) != 0 {
		return
	}
	fmt.Fprintf(os.Stderr, "\r[%s] %d/%d %s", p.Stage, p.Done, p.Total, truncate(p.Message, 50))
	if p.Done >= p.Total {
		fmt.Fprintln(os.Stderr)
	}
}

func max(a, b int) int {
	if a > b {
		return a
	}
	return b
}

func fatal(err error) {
	fmt.Fprintln(os.Stderr, "错误:", err)
	os.Exit(1)
}

// normalizeFlagArgs allows flags after the positional input for a friendlier
// command line, which the standard flag package does not permit natively.
func normalizeFlagArgs(args []string, valueFlags map[string]bool) []string {
	var flags, positional []string
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if strings.HasPrefix(arg, "-") && arg != "-" {
			flags = append(flags, arg)
			if !strings.Contains(arg, "=") {
				name := strings.TrimLeft(arg, "-")
				if valueFlags[name] && i+1 < len(args) {
					i++
					flags = append(flags, args[i])
				}
			}
			continue
		}
		positional = append(positional, arg)
	}
	return append(flags, positional...)
}
