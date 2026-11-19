//go:build !windows
// +build !windows

package main

import (
	"fmt"
	"os"
)

func main() {
	fmt.Fprintln(os.Stderr, "Pack2Server 的图形界面当前仅提供 Windows 版。")
	fmt.Fprintln(os.Stderr, "Linux/macOS 可先使用跨平台命令行版：go run ./cmd/pack2server-cli --help 或构建 pack2server-cli。")
	os.Exit(1)
}
