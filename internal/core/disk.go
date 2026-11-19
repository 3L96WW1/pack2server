package core

import (
	"fmt"
	"strings"
)

const diskSafetyReserve int64 = 256 << 20

func ensureDiskSpace(path string, required int64) error {
	free, err := freeDiskSpace(path)
	if err != nil {
		return nil // Disk checking is best-effort; do not block a valid conversion.
	}
	if required < 0 {
		required = 0
	}
	if required > free-diskSafetyReserve {
		return fmt.Errorf("磁盘可用空间不足：预计需要 %s，当前可用 %s（已预留 256 MiB）", formatBytes(required), formatBytes(free))
	}
	return nil
}

func formatBytes(n int64) string {
	if n < 0 {
		return "未知"
	}
	units := []string{"B", "KiB", "MiB", "GiB", "TiB"}
	value := float64(n)
	for _, unit := range units {
		if value < 1024 || unit == "TiB" {
			return fmt.Sprintf("%.1f %s", value, unit)
		}
		value /= 1024
	}
	return ""
}

func estimatedPackBytes(entries []*FileEntry, format OutputFormat) int64 {
	var total int64
	for _, e := range entries {
		if e != nil && e.Size > 0 {
			total += e.Size
		}
	}
	// ZIP input is extracted, copied into a build directory, then repacked.
	// Keep a conservative estimate but avoid absurd values for heavily
	// compressed packs.
	if format == FormatFolder {
		return total*2 + 64<<20
	}
	return total*3 + 128<<20
}

func estimateModsBytes(mods []*Mod) int64 {
	var total int64
	for _, m := range mods {
		if m != nil && m.Size > 0 {
			total += m.Size
		}
	}
	return total*2 + 64<<20
}

func humanList(items []string, max int) string {
	if len(items) <= max {
		return strings.Join(items, "、")
	}
	return strings.Join(items[:max], "、") + fmt.Sprintf(" 等 %d 项", len(items))
}
