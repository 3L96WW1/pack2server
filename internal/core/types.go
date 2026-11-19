// Package core implements the platform-independent modpack conversion logic.
package core

import (
	"errors"
	"io/fs"
	"time"
)

// Version is the application version shown by the UI and CLI.
const Version = "1.4.4"

// OutputFormat controls how a generated pack is written.
type OutputFormat string

const (
	FormatZip    OutputFormat = "zip"
	FormatFolder OutputFormat = "folder"
)

// Side is the effective side of a mod according to its metadata.
type Side string

const (
	SideClient  Side = "client"
	SideServer  Side = "server"
	SideBoth    Side = "both"
	SideUnknown Side = "unknown"
)

// ErrExists is returned when the requested output already exists and
// Overwrite was not set.
var ErrExists = errors.New("输出位置已存在同名文件或文件夹")

// Progress reports long-running work to a UI or CLI.
type Progress struct {
	Stage   string
	Done    int
	Total   int
	Message string
}

// ProgressFunc receives progress updates. It may be nil.
type ProgressFunc func(Progress)

// Mod describes one mod jar discovered either in a pack or in a mods folder.
type Mod struct {
	// Key uniquely identifies this mod within its session. For pack mods it is
	// the normalized path inside the pack. For standalone mods it is an
	// absolute-ish source identifier.
	Key string
	// RelPath is the display path (pack-relative or relative to a chosen
	// folder/archive).
	RelPath string
	// AbsPath points at the jar on disk. It may be empty for a Modrinth pack
	// file that is known to be client-only and therefore never downloaded.
	AbsPath string

	FileName string
	Name     string
	ModID    string
	Version  string
	Loader   string

	Side   Side
	Reason string
	// Evidence describes where the side decision came from, e.g.
	// "fabric.mod.json", "Modrinth", "内置规则".
	Evidence string
	// AutoRemove is true when the scanner is confident the mod is not needed
	// on a dedicated server.
	AutoRemove bool
	// Removable is false for mods explicitly marked server-required.
	Removable bool
	// Risky marks mods known to make dedicated servers crash when loaded.
	Risky bool
	// ServerRequired is true for mods that declare a server-only environment.
	ServerRequired bool
	// Conflict is non-empty when the mod has a duplicate Mod ID or another
	// conflict that should be reviewed before conversion.
	Conflict string
	// Dependencies contains required Mod IDs declared by the mod metadata.
	// Built-in loader dependencies (minecraft, java, fabricloader, etc.) are
	// intentionally excluded.
	Dependencies []string

	SHA1 string
	Size int64
}

// ScanOptions controls mod inspection.
type ScanOptions struct {
	// Online enables Modrinth hash lookup. It is best-effort: failures become
	// warnings and never prevent an offline scan.
	Online   bool
	Progress ProgressFunc
}

// PackKind is the detected source format.
type PackKind string

const (
	KindGeneric    PackKind = "普通整合包"
	KindCurseForge PackKind = "CurseForge 整合包"
	KindModrinth   PackKind = "Modrinth 整合包"
	KindMultiMC    PackKind = "MultiMC / Prism 实例"
)

// FileEntry is one file in the logical output tree.
type FileEntry struct {
	Rel  string
	Abs  string
	Mode fs.FileMode
	Size int64
}

// Pack is an opened and analyzed client pack. Close must be called when the
// pack is no longer needed to release temporary extraction files.
type Pack struct {
	Input string
	Root  string
	Kind  PackKind

	MinecraftVersion string
	Loader           string
	LoaderVersion    string

	Entries map[string]*FileEntry
	Mods    []*Mod

	Warnings []string

	tempDir string
}

// Close removes temporary files created while opening the pack.
func (p *Pack) Close() error {
	if p == nil || p.tempDir == "" {
		return nil
	}
	return removeTempDir(p.tempDir)
}

// ServerSettings controls the generated server.properties and JVM memory args.
type ServerSettings struct {
	MemoryMin          string
	MemoryMax          string
	Port               int
	MOTD               string
	MaxPlayers         int
	OnlineMode         bool
	AllowFlight        bool
	WhiteList          bool
	PVP                bool
	CommandBlocks      bool
	Difficulty         string
	ViewDistance       int
	SimulationDistance int
	LevelName          string
	Gamemode           string
	// Properties contains arbitrary server.properties keys edited by the user.
	Properties map[string]string
}

// DefaultServerSettings returns safe defaults for a fresh server.
func DefaultServerSettings() ServerSettings {
	return ServerSettings{
		MemoryMin:          "4G",
		MemoryMax:          "4G",
		Port:               25565,
		MOTD:               "A Minecraft Server",
		MaxPlayers:         20,
		OnlineMode:         true,
		AllowFlight:        false,
		WhiteList:          false,
		PVP:                true,
		CommandBlocks:      true,
		Difficulty:         "normal",
		ViewDistance:       10,
		SimulationDistance: 10,
		LevelName:          "world",
		Gamemode:           "survival",
	}
}

// CoreInstallOptions controls optional automatic server-core installation.
type CoreInstallOptions struct {
	Install          bool
	AutoDownload     bool
	Loader           string
	LoaderVersion    string
	MinecraftVersion string
	InstallerPath    string
	JavaPath         string
}

type ConvertOptions struct {
	OutputDir  string
	Name       string
	Version    string
	AddVersion bool
	Format     OutputFormat

	// Exclude contains Mod.Key values to remove.
	Exclude map[string]bool

	RemoveClientResources bool
	GenerateScripts       bool
	GenerateServerConfig  bool

	// Settings controls the generated server.properties and JVM memory args.
	Settings *ServerSettings
	// Core optionally downloads and installs the matching server core.
	Core *CoreInstallOptions

	// ContinueWithoutCore keeps the generated pack when core installation fails.
	ContinueWithoutCore bool

	// Overwrite allows replacing an existing target.
	Overwrite bool
	Progress  ProgressFunc
}

// ConvertResult summarizes a conversion.
type ConvertResult struct {
	OutputPath    string
	PackageName   string
	Format        OutputFormat
	ModsRemoved   []*Mod
	ModsKept      int
	FilesWritten  int
	CoreInstalled bool
	CoreName      string
	Warnings      []string
	FinishedAt    time.Time
}

// ModsSession is an opened collection of standalone mod files.
type ModsSession struct {
	Inputs   []string
	Roots    []string
	Mods     []*Mod
	Warnings []string
	tempDir  string
}

// Close removes temporary files created while opening the session.
func (s *ModsSession) Close() error {
	if s == nil || s.tempDir == "" {
		return nil
	}
	return removeTempDir(s.tempDir)
}

// CleanOptions configures the standalone mods cleaner.
type CleanOptions struct {
	OutputDir  string
	Name       string
	Version    string
	AddVersion bool
	Format     OutputFormat
	Exclude    map[string]bool
	Overwrite  bool
	Progress   ProgressFunc
}

// CleanResult summarizes a mods cleaning operation.
type CleanResult struct {
	OutputPath  string
	PackageName string
	Format      OutputFormat
	Removed     []*Mod
	Kept        int
	Warnings    []string
	FinishedAt  time.Time
}
