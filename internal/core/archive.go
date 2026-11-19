package core

import (
	"archive/zip"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"
	"unicode/utf8"

	"golang.org/x/text/encoding/simplifiedchinese"
)

const maxExtractedBytes int64 = 64 << 30 // 64 GiB safety limit

// ExtractZip safely extracts a zip archive into dst.
func ExtractZip(src, dst string, progress ProgressFunc) (int, error) {
	zr, err := zip.OpenReader(src)
	if err != nil {
		return 0, fmt.Errorf("打开 ZIP 失败: %w", err)
	}
	defer zr.Close()

	if err := os.MkdirAll(dst, 0o755); err != nil {
		return 0, err
	}
	var declaredBytes int64
	for _, f := range zr.File {
		if !f.FileInfo().IsDir() {
			declaredBytes += int64(f.UncompressedSize64)
		}
	}
	if declaredBytes > maxExtractedBytes {
		return 0, errors.New("ZIP 解压后体积超过 64 GiB 安全上限")
	}
	if declaredBytes > 0 {
		if err := ensureDiskSpace(dst, declaredBytes+64<<20); err != nil {
			return 0, err
		}
	}

	total := len(zr.File)
	var written int
	var totalBytes int64
	for i, f := range zr.File {
		if progress != nil && (i == 0 || i%25 == 0 || i == total-1) {
			progress(Progress{Stage: "解压整合包", Done: i + 1, Total: total, Message: f.Name})
		}
		name := decodeZipName(f.Name, f.NonUTF8)
		name = strings.ReplaceAll(name, "\\", "/")
		clean := path.Clean(name)
		if clean == "." || clean == "" || shouldSkipArchivePath(clean) {
			continue
		}
		target, err := safeJoin(dst, clean)
		if err != nil {
			return written, err
		}

		mode := f.Mode()
		if mode&os.ModeSymlink != 0 {
			continue
		}
		if f.FileInfo().IsDir() || strings.HasSuffix(name, "/") {
			if err := os.MkdirAll(target, 0o755); err != nil {
				return written, err
			}
			continue
		}

		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return written, err
		}
		n, err := extractZipFile(f, target, mode)
		if err != nil {
			_ = os.Remove(target)
			return written, fmt.Errorf("解压 %s 失败: %w", clean, err)
		}
		totalBytes += n
		if totalBytes > maxExtractedBytes {
			_ = os.Remove(target)
			return written, errors.New("ZIP 解压后体积超过 64 GiB 安全上限")
		}
		written++
	}
	if progress != nil {
		progress(Progress{Stage: "解压整合包", Done: total, Total: total, Message: "完成"})
	}
	return written, nil
}

func extractZipFile(f *zip.File, target string, mode fs.FileMode) (written int64, retErr error) {
	rc, err := f.Open()
	if err != nil {
		return 0, err
	}
	defer rc.Close()

	perm := fs.FileMode(0o644)
	if mode.Perm()&0o111 != 0 {
		perm = 0o755
	}
	out, err := os.OpenFile(target, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, perm)
	if err != nil {
		return 0, err
	}
	defer func() {
		if err := out.Close(); retErr == nil && err != nil {
			retErr = err
		}
	}()

	const maxFileBytes = int64(16 << 30)
	n, err := io.Copy(out, io.LimitReader(rc, maxFileBytes+1))
	if err != nil {
		return n, err
	}
	if n > maxFileBytes {
		return n, errors.New("单个文件超过 16 GiB 安全上限")
	}
	if f.Modified.After(time.Time{}) {
		_ = os.Chtimes(target, f.Modified, f.Modified)
	}
	return n, nil
}

func decodeZipName(name string, nonUTF8 bool) string {
	if utf8.ValidString(name) && !nonUTF8 {
		return name
	}
	if decoded, err := simplifiedchinese.GBK.NewDecoder().String(name); err == nil {
		return decoded
	}
	return name
}

func shouldSkipArchivePath(p string) bool {
	parts := strings.Split(p, "/")
	for _, part := range parts {
		switch strings.ToLower(part) {
		case "__macosx", ".ds_store", "thumbs.db", ".git", ".idea", ".vscode":
			return true
		}
	}
	return false
}

func normalizeRelPath(rel string) (string, error) {
	rel = strings.ReplaceAll(strings.TrimSpace(rel), "\\", "/")
	if rel == "" {
		return "", errors.New("空路径")
	}
	if strings.HasPrefix(rel, "/") || strings.HasPrefix(rel, "//") {
		return "", fmt.Errorf("拒绝绝对路径: %s", rel)
	}
	if len(rel) >= 2 && rel[1] == ':' {
		return "", fmt.Errorf("拒绝盘符路径: %s", rel)
	}
	for _, part := range strings.Split(rel, "/") {
		if part == ".." {
			return "", fmt.Errorf("拒绝越界路径: %s", rel)
		}
	}
	clean := path.Clean(rel)
	if clean == "." || clean == ".." || strings.HasPrefix(clean, "../") || strings.Contains(clean, "\x00") {
		return "", fmt.Errorf("拒绝越界路径: %s", rel)
	}
	for _, part := range strings.Split(clean, "/") {
		if err := validatePathComponent(part); err != nil {
			return "", fmt.Errorf("非法路径 %s: %w", rel, err)
		}
	}
	return clean, nil
}

func validatePathComponent(part string) error {
	if part == "" || part == "." || part == ".." {
		return errors.New("空路径段")
	}
	if strings.HasSuffix(part, " ") || strings.HasSuffix(part, ".") {
		return errors.New("路径段不能以空格或句点结尾")
	}
	if strings.ContainsAny(part, `<>:"/\|?*`) {
		return errors.New("路径段含 Windows 非法字符")
	}
	base := part
	if i := strings.IndexByte(base, '.'); i >= 0 {
		base = base[:i]
	}
	switch strings.ToUpper(strings.TrimSpace(base)) {
	case "CON", "PRN", "AUX", "NUL", "COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9",
		"LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
		return errors.New("路径段使用 Windows 保留设备名")
	}
	if len(part) > 255 {
		return errors.New("路径段过长")
	}
	return nil
}

func safeJoin(base, rel string) (string, error) {
	clean, err := normalizeRelPath(rel)
	if err != nil {
		return "", err
	}
	target := filepath.Join(base, filepath.FromSlash(clean))
	baseAbs, err := filepath.Abs(base)
	if err != nil {
		return "", err
	}
	targetAbs, err := filepath.Abs(target)
	if err != nil {
		return "", err
	}
	r, err := filepath.Rel(baseAbs, targetAbs)
	if err != nil {
		return "", err
	}
	if r == ".." || strings.HasPrefix(r, ".."+string(filepath.Separator)) || filepath.IsAbs(r) {
		return "", fmt.Errorf("拒绝越界路径: %s", rel)
	}
	return targetAbs, nil
}

// ZipItem is a file to place in a generated zip.
type ZipItem struct {
	Rel  string
	Abs  string
	Mode fs.FileMode
	Size int64
}

// WriteZip writes items into dst. dst must be a path that can be safely
// replaced by the caller after the function succeeds.
func WriteZip(dst string, items []ZipItem, progress ProgressFunc) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()

	zw := zip.NewWriter(f)
	total := len(items)
	for i, item := range items {
		if progress != nil && (i == 0 || i%25 == 0 || i == total-1) {
			progress(Progress{Stage: "写入压缩包", Done: i + 1, Total: total, Message: item.Rel})
		}
		rel, err := normalizeRelPath(item.Rel)
		if err != nil {
			return err
		}
		header := &zip.FileHeader{
			Name:   rel,
			Method: compressionMethod(rel),
		}
		mode := item.Mode.Perm()
		if mode == 0 {
			mode = 0o644
		}
		header.SetMode(mode)
		if info, err := os.Stat(item.Abs); err == nil {
			header.Modified = info.ModTime()
		}
		w, err := zw.CreateHeader(header)
		if err != nil {
			return err
		}
		src, err := os.Open(item.Abs)
		if err != nil {
			return fmt.Errorf("读取 %s 失败: %w", item.Rel, err)
		}
		_, copyErr := io.Copy(w, src)
		closeErr := src.Close()
		if copyErr != nil {
			return fmt.Errorf("写入 %s 失败: %w", item.Rel, copyErr)
		}
		if closeErr != nil {
			return closeErr
		}
	}
	if err := zw.Close(); err != nil {
		return err
	}
	return f.Close()
}

func compressionMethod(name string) uint16 {
	switch strings.ToLower(filepath.Ext(name)) {
	case ".jar", ".zip", ".png", ".jpg", ".jpeg", ".webp", ".ogg", ".mp3", ".mp4", ".webm", ".gz", ".xz":
		return zip.Store
	default:
		return zip.Deflate
	}
}

func copyFile(dst, src string, mode fs.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()

	perm := fs.FileMode(0o644)
	if mode.Perm()&0o111 != 0 {
		perm = 0o755
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_TRUNC|os.O_WRONLY, perm)
	if err != nil {
		return err
	}
	_, copyErr := io.Copy(out, in)
	closeErr := out.Close()
	if copyErr != nil {
		return copyErr
	}
	return closeErr
}

func writeBytes(dst string, data []byte, mode fs.FileMode) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	return os.WriteFile(dst, data, mode)
}

func readZipEntryFromReaders(files []*zip.File, name string) ([]byte, bool) {
	for _, f := range files {
		if strings.EqualFold(f.Name, name) {
			if f.UncompressedSize64 > 8<<20 {
				return nil, false
			}
			rc, err := f.Open()
			if err != nil {
				return nil, false
			}
			b, err := io.ReadAll(io.LimitReader(rc, 8<<20+1))
			_ = rc.Close()
			if err != nil || len(b) > 8<<20 {
				return nil, false
			}
			return b, true
		}
	}
	return nil, false
}

func isReservedWindowsName(name string) bool {
	base := name
	if i := strings.IndexByte(base, '.'); i >= 0 {
		base = base[:i]
	}
	switch strings.ToUpper(strings.TrimSpace(base)) {
	case "CON", "PRN", "AUX", "NUL",
		"COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9",
		"LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
		return true
	}
	return false
}
