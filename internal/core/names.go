package core

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"
	"unicode"
)

// BuildPackageName validates and combines the user supplied name and version.
func BuildPackageName(name, version string, addVersion bool) (string, error) {
	name = strings.TrimSpace(name)
	version = strings.TrimSpace(version)
	name = strings.TrimSuffix(name, ".zip")
	name = strings.TrimSuffix(name, ".ZIP")
	if name == "" {
		return "", errors.New("包名不能为空")
	}
	if addVersion {
		if version == "" {
			return "", errors.New("已勾选添加版本号，但版本号为空")
		}
		if err := validateLeaf(version, "版本号"); err != nil {
			return "", err
		}
		name += "-" + version
	}
	if err := validateLeaf(name, "包名"); err != nil {
		return "", err
	}
	if len([]rune(name)) > 100 {
		return "", errors.New("包名不能超过 100 个字符")
	}
	return name, nil
}

func validateLeaf(value, label string) error {
	if value == "" {
		return fmt.Errorf("%s不能为空", label)
	}
	if value == "." || value == ".." {
		return fmt.Errorf("%s不合法", label)
	}
	for _, r := range value {
		if r < 32 || r == 127 || strings.ContainsRune(`<>:"/\|?*`, r) {
			return fmt.Errorf("%s含有 Windows 不允许的字符: %q", label, r)
		}
		if unicode.IsControl(r) {
			return fmt.Errorf("%s含有控制字符", label)
		}
	}
	if strings.HasSuffix(value, " ") || strings.HasSuffix(value, ".") {
		return fmt.Errorf("%s不能以空格或句点结尾", label)
	}
	base := value
	if i := strings.IndexByte(base, '.'); i >= 0 {
		base = base[:i]
	}
	switch strings.ToUpper(strings.TrimSpace(base)) {
	case "CON", "PRN", "AUX", "NUL",
		"COM1", "COM2", "COM3", "COM4", "COM5", "COM6", "COM7", "COM8", "COM9",
		"LPT1", "LPT2", "LPT3", "LPT4", "LPT5", "LPT6", "LPT7", "LPT8", "LPT9":
		return fmt.Errorf("%s使用了 Windows 保留名称: %s", label, value)
	}
	return nil
}

// OutputTarget returns the absolute target path and checks that it is a direct
// child of outputDir.
func OutputTarget(outputDir, pkg string, format OutputFormat) (string, error) {
	outputDir = strings.TrimSpace(outputDir)
	if outputDir == "" {
		return "", errors.New("请选择输出位置")
	}
	absDir, err := filepath.Abs(outputDir)
	if err != nil {
		return "", err
	}
	target := filepath.Join(absDir, pkg)
	if format == FormatZip {
		target += ".zip"
	} else if format != FormatFolder {
		return "", errors.New("未知输出格式")
	}
	parent := filepath.Dir(target)
	absParent, err := filepath.Abs(parent)
	if err != nil {
		return "", err
	}
	if !samePath(absParent, absDir) {
		return "", errors.New("输出路径越界")
	}
	return target, nil
}

// CheckInputOutputSeparation rejects writing into the source directory, which
// could make the converter read its own output.
func CheckInputOutputSeparation(input, target string) error {
	if input == "" {
		return nil
	}
	inReal, err := canonicalExistingPath(input)
	if err != nil {
		return err
	}
	tReal, err := canonicalTargetPath(target)
	if err != nil {
		return err
	}
	if samePath(inReal, tReal) {
		return errors.New("输出位置不能与输入文件/文件夹相同（包含符号链接）")
	}
	if inInfo, statErr := os.Stat(inReal); statErr == nil {
		if tInfo, targetErr := os.Stat(tReal); targetErr == nil && os.SameFile(inInfo, tInfo) {
			return errors.New("输出位置不能与输入文件是同一个文件（硬链接）")
		}
	}
	if st, err := os.Stat(inReal); err == nil && st.IsDir() {
		if isWithin(inReal, tReal) {
			return errors.New("输出位置不能位于输入整合包文件夹内部（包含符号链接）")
		}
	}
	return nil
}

// EnsureOutputDir creates the output directory after path-safety checks.
func EnsureOutputDir(outputDir string) error {
	outputDir = strings.TrimSpace(outputDir)
	if outputDir == "" {
		return errors.New("请选择输出位置")
	}
	if err := os.MkdirAll(outputDir, 0o755); err != nil {
		return fmt.Errorf("无法创建输出目录: %w", err)
	}
	return nil
}

func canonicalExistingPath(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		if os.IsNotExist(err) {
			return abs, nil
		}
		return "", err
	}
	return real, nil
}

// canonicalTargetPath resolves symlinks in the existing part of a path. This
// catches output directories that are symlinks into the source tree.
func canonicalTargetPath(path string) (string, error) {
	abs, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	if _, err := os.Lstat(abs); err == nil {
		return filepath.EvalSymlinks(abs)
	} else if !os.IsNotExist(err) {
		return "", err
	}
	parent := filepath.Dir(abs)
	realParent, err := canonicalTargetPath(parent)
	if err != nil {
		return "", err
	}
	return filepath.Join(realParent, filepath.Base(abs)), nil
}

func samePath(a, b string) bool {
	a = filepath.Clean(a)
	b = filepath.Clean(b)
	if os.PathSeparator == '\\' {
		return strings.EqualFold(a, b)
	}
	return a == b
}

func isWithin(base, target string) bool {
	r, err := filepath.Rel(base, target)
	if err != nil {
		return false
	}
	return r == "." || (r != ".." && !strings.HasPrefix(r, ".."+string(filepath.Separator)) && !filepath.IsAbs(r))
}

// PrepareTarget checks overwrite policy and returns a staging path plus a
// commit function. The staging path is on the same volume as the target.
func PrepareTarget(target string, format OutputFormat, overwrite bool) (stage string, commit func() error, cleanup func(), err error) {
	if _, statErr := os.Lstat(target); statErr == nil {
		if !overwrite {
			return "", nil, nil, ErrExists
		}
	} else if !os.IsNotExist(statErr) {
		return "", nil, nil, statErr
	}

	parent := filepath.Dir(target)
	base := filepath.Base(target)
	if format == FormatZip {
		f, createErr := os.CreateTemp(parent, ".pack2server-*.zip.tmp")
		if createErr != nil {
			return "", nil, nil, createErr
		}
		stage = f.Name()
		_ = os.Chmod(stage, 0o644)
		if closeErr := f.Close(); closeErr != nil {
			_ = os.Remove(stage)
			return "", nil, nil, closeErr
		}
	} else {
		stage, err = os.MkdirTemp(parent, ".pack2server-folder-*")
		if err != nil {
			return "", nil, nil, err
		}
		_ = os.Chmod(stage, 0o755)
	}

	cleanup = func() {
		if format == FormatZip {
			_ = os.Remove(stage)
		} else {
			_ = removeTempDir(stage)
		}
	}
	commit = func() error {
		if _, statErr := os.Lstat(target); statErr == nil {
			if !overwrite {
				return ErrExists
			}
			backup := filepath.Join(parent, fmt.Sprintf(".pack2server-old-%s-%d", base, time.Now().UnixNano()))
			if err := os.Rename(target, backup); err != nil {
				return fmt.Errorf("无法替换已存在的输出: %w", err)
			}
			if err := os.Rename(stage, target); err != nil {
				_ = os.Rename(backup, target)
				return err
			}
			_ = os.RemoveAll(backup)
			return nil
		}
		if err := os.Rename(stage, target); err != nil {
			return err
		}
		return nil
	}
	return stage, commit, cleanup, nil
}

func removeTempDir(dir string) error {
	if dir == "" {
		return nil
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return err
	}
	base := filepath.Base(abs)
	if !strings.HasPrefix(base, ".pack2server-") && !strings.HasPrefix(base, "pack2server-") {
		return fmt.Errorf("拒绝删除非临时目录: %s", abs)
	}
	return os.RemoveAll(abs)
}
