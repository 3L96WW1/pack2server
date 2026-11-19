# Pack2Server

**Minecraft 客户端整合包 → 服务端整合包工具**

Pack2Server 是一个 Windows 原生桌面工具，用来把客户端整合包快速整理成可部署的服务端整合包，并提供独立的 Mod 清理模式。它只处理整合包文件，不修改源整合包。

当前版本：**1.4.4（Windows x64）**

---

## 两个模式

### 模式一：整合包转换

1. 选择客户端整合包（`.zip` / `.mrpack`）或已解压的整合包文件夹。
2. 点击「扫描分析」。工具会读取 `mods` 目录中的每个 jar，识别端侧：
   - Fabric / Quilt 的 `fabric.mod.json`、`quilt.mod.json`
   - Forge 旧版 `mcmod.info`
   - Modrinth 项目端侧数据（联网可选）
   - 内置的常见客户端 Mod 规则
3. 在表格中复核勾选项。**服务端必需 Mod 会被锁定，无法误删。**
4. 设置输出位置、包名（默认 `ServerFiles`），可选添加版本号（例如 `ServerFiles-1.0.0`）。
5. 点「下一步：配置服务端」，可选择自动下载并安装匹配的 Forge/NeoForge/Fabric 核心，配置内存、端口、描述、飞行、白名单等。
6. 选择输出 ZIP 或文件夹，点「开始生成」。

生成内容：

- 保留下来的 `mods/`、`config/` 以及其他服务端需要的文件
- 可选的 `server.properties`、`eula.txt`、`user_jvm_args.txt`
- Windows `start-server.bat` 与 Linux `start-server.sh`
- `Pack2Server-服务端说明.txt`（安装服务端核心的步骤）
- `Pack2Server-report.txt`（每个 Mod 的保留/剔除依据）

默认会清理 `shaderpacks/`、`resourcepacks/`、`screenshots/`、`saves/`、`logs/`、`crash-reports/`、`options.txt`、`servers.dat` 等客户端资源，可在界面关闭。

> Pack2Server 不内置 Minecraft 服务端核心。Forge / NeoForge / Fabric / Quilt 的服务端安装器需要按说明下载安装；这是 Minecraft 服务端本身的授权与版本管理要求。

### 模式二：Mod 清理

1. 选择 Mods 文件夹、包含 `.jar` 的 ZIP，或一次选择多个 ZIP / JAR。
2. ZIP 会自动解压并扫描其中的 `.jar`。
3. 工具标出可剔除的客户端 Mod，也可以在表格中手动勾选未知项。
4. 选择输出：
   - **文件夹**：直接得到包含 `.jar` 的 mods 文件夹（默认名 `Mods`）
   - **ZIP**：得到内部带 `mods/` 目录的压缩包

服务端必需 Mod 同样锁定，不会被剔除。输出不会修改源目录。

---

## 支持的输入

| 输入 | 说明 |
|---|---|
| CurseForge 整合包 ZIP | 读取 `manifest.json`，自动展开 `overrides/` |
| 普通整合包 ZIP | 自动寻找 `mods/`、`config/` |
| Modrinth `.mrpack` | 读取 `modrinth.index.json`，联网下载服务端需要的文件；跳过 `server=unsupported` 的 Mod |
| MultiMC / Prism 实例文件夹 | 读取 `.minecraft/` 与 `mmc-pack.json` |
| 已解压的实例文件夹 | 同上 |
| Mods 文件夹 / ZIP / JAR | 模式二使用 |

不支持 `.rar` / `.7z`；请先解压为文件夹或 ZIP。

---

## 识别准确性与安全边界

Pack2Server 的目标是减少手工工作，而不是替代启动测试。自动识别结果基于 jar 元数据、Modrinth 项目端侧和内置规则，**不能保证 100% 覆盖所有 Mod**。

- 明确标记为客户端且可安全移除的 Mod 会默认勾选。
- 服务端必需 / 双端 / 未知 Mod 默认保留。
- 未知 Mod 可以手动勾选；生成后请查看 `Pack2Server-report.txt`。
- 首次启动前请备份世界与整合包。
- 如果服务端仍然报错，查看 `logs/latest.log` 和 `crash-reports/`，把报错 Mod 在界面中手动勾选后重新生成。

联网识别只发送 Mod 文件的 **SHA1 指纹** 到 Modrinth API，不发送 Mod 文件内容。可在界面关闭。

### 1.4.4 优化

- Mod 表格支持搜索过滤；
- 检测重复 Mod ID 并标红提示；
- 解析 Fabric/Forge 依赖，剔除后提示依赖缺失；
- 转换前检查磁盘可用空间，避免写入中途失败；
- 覆盖输出时保留旧版本备份；
- 大型临时文件优先放到用户缓存目录，避免塞满 Linux 的 /tmp；
- Windows 启动脚本兼容 Java 8 读取 `user_jvm_args.txt`；
- 源包已有 `server.properties` 时检查 `online-mode=false`、RCON 等风险配置；
- 自动清理 PCL、HMCL、BakaXL 等客户端启动器目录；
- 新增服务端配置向导：核心选择/自动安装、内存、端口、描述、飞行、白名单、PVP、视距、难度等；
- 自动下载 Forge、NeoForge、Fabric 官方安装器并安装服务端核心（需要 Java）；
- 新增“已确认保留”分类：扫描到确定服务端必需的 Mod 自动标记并锁定，不参与剔除；
- 完整 server.properties 键值编辑器：所有已知属性可视化修改，布尔值和固定选项使用选择框，支持默认/已修改状态提示；
- 转换流程改为多页向导：第 2 页服务端配置，第 3 页概览与输出；输出位置移到第 3 页；
- 设置中心：Java 自动检测/手动选择/自动下载 Temurin 17/21、浅色/深色主题、默认输出/内存/端口等；
- MOTD 默认改为原版 `A Minecraft Server`，支持 16 种 Minecraft 颜色预设；
- 设置中心新增 HTTP 代理，解决 NeoForge/Fabric 下载超时；自动下载失败时可打开官方下载页并手动选择安装器；
- 核心安装失败时默认仍可生成无核心服务端包，并在报告/提示中记录原因；
- 服务端核心页增加 HTTP 代理提示和「网络设置」快捷入口；
- 深色主题改为内容区、卡片、表格、输入框同步换色，并在保存设置后即时应用。


---

## Windows 使用

系统要求：Windows 10 / 11 x64，或 Windows Server 2022 / 2025 的 Desktop Experience 版本。Server Core 不支持。

1. 解压发布包。
2. 双击 `Pack2Server.exe`。
3. 按界面操作。

程序为绿色版，不需要安装 Python、Java 或 .NET。首次运行可能出现 Windows SmartScreen 提示（因为程序未做代码签名），选择「更多信息 → 仍要运行」即可。

日志位置：`%LOCALAPPDATA%\Pack2Server\pack2server.log`

---

## 从源码构建

需要 Go 1.24+。

```powershell
# Windows GUI（在 Windows 上执行；需要 Go 1.24+）
# 资源文件已提交；如修改图标/清单/版本号，先执行：
# goversioninfo -64 -icon cmd\pack2server\app.ico -manifest cmd\pack2server\app.manifest -o cmd\pack2server\rsrc_windows_amd64.syso cmd\pack2server\versioninfo.json
go build -trimpath -ldflags "-s -w -H windowsgui" -o dist/Pack2Server.exe ./cmd/pack2server

# 跨平台命令行版
go build -trimpath -o dist/pack2server-cli ./cmd/pack2server-cli

# Linux / macOS 可用的命令行版
GOOS=linux GOARCH=amd64 CGO_ENABLED=0 go build -trimpath -o dist/pack2server-cli-linux-amd64 ./cmd/pack2server-cli
```

Windows 的清单、图标与版本资源已提交为 `cmd/pack2server/rsrc_windows_amd64.syso`。如果需要重新生成，可使用 `goversioninfo` 或 `rsrc`，参数见 `scripts/build-windows.ps1`。

```bash
go test ./...
```

---

## Linux 适配

核心转换逻辑位于 `internal/core`，不依赖 Windows API；Linux 已可使用跨平台 CLI（`cmd/pack2server-cli`），生成的整合包同时包含 `start-server.sh`。后续可将 `cmd/pack2server` 的界面替换为 Linux 原生 GUI 或 Web UI，而无需改动转换核心。

---

## 常见问题

**为什么服务端启动提示缺少 Forge/Fabric？**  
客户端整合包通常只带 Mod，不带服务端核心。按 `Pack2Server-服务端说明.txt` 下载对应版本的安装器，在服务端目录执行安装，然后运行 `start-server.bat`。

**为什么某个客户端 Mod 没被自动勾选？**  
它可能没有端侧元数据，或没有被 Modrinth 收录。表格中会显示「未知 · 请确认」，请手动勾选。

**ZIP 输出里为什么没有外层文件夹？**  
ZIP 是直接解压到服务端目录的结构，包名体现在 ZIP 文件名上。需要外层文件夹时请选择「文件夹」输出。

**会删除源整合包里的文件吗？**  
不会。转换和清理都只读取源文件，输出到新位置。

---

## License

MIT
