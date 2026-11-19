package main

import (
	"archive/zip"
	"crypto/sha256"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"
)

const version = "1.1.0"

func main() {
	root, err := os.Getwd()
	if err != nil {
		panic(err)
	}
	if filepath.Base(root) != "pack2server" {
		// Allow running via `go run` from the module root only.
		root, err = filepath.Abs(".")
		if err != nil {
			panic(err)
		}
	}
	exePath := filepath.Join(root, "dist", "Pack2Server.exe")
	if _, err := os.Stat(exePath); err != nil {
		panic("dist/Pack2Server.exe not found; build the Windows GUI first")
	}
	outDir := filepath.Join(root, "release")
	if err := os.MkdirAll(outDir, 0o755); err != nil {
		panic(err)
	}
	outPath := filepath.Join(outDir, fmt.Sprintf("Pack2Server-Windows-x64-v%s.zip", version))
	f, err := os.Create(outPath)
	if err != nil {
		panic(err)
	}
	zw := zip.NewWriter(f)
	addFile(zw, exePath, "Pack2Server.exe")
	addFile(zw, filepath.Join(root, "release", "使用说明.txt"), "使用说明.txt")
	addFile(zw, filepath.Join(root, "README.md"), "README.md")
	addFile(zw, filepath.Join(root, "LICENSE"), "LICENSE")
	addFile(zw, filepath.Join(root, "samples", "DemoClientPack.zip"), "samples/DemoClientPack.zip")
	addFile(zw, filepath.Join(root, "samples", "DemoMods.zip"), "samples/DemoMods.zip")
	buildInfo := fmt.Sprintf("Pack2Server %s\nBuilt: %s\nWindows x64 portable build\n", version, time.Now().Format("2006-01-02 15:04:05"))
	addBytes(zw, []byte(buildInfo), "BUILD-INFO.txt")
	if err := zw.Close(); err != nil {
		panic(err)
	}
	if err := f.Close(); err != nil {
		panic(err)
	}
	sum, size, err := sha256File(outPath)
	if err != nil {
		panic(err)
	}
	fmt.Printf("Release: %s\nSize: %.1f MB\nSHA256: %s\n", outPath, float64(size)/(1024*1024), sum)
}

func addFile(zw *zip.Writer, path, name string) {
	f, err := os.Open(path)
	if err != nil {
		panic(err)
	}
	defer f.Close()
	info, err := f.Stat()
	if err != nil {
		panic(err)
	}
	h, err := zip.FileInfoHeader(info)
	if err != nil {
		panic(err)
	}
	h.Name = name
	h.Method = zip.Deflate
	if filepath.Ext(path) == ".exe" || filepath.Ext(path) == ".zip" {
		h.Method = zip.Store
	}
	h.SetMode(info.Mode())
	w, err := zw.CreateHeader(h)
	if err != nil {
		panic(err)
	}
	if _, err := io.Copy(w, f); err != nil {
		panic(err)
	}
}

func addBytes(zw *zip.Writer, data []byte, name string) {
	w, err := zw.Create(name)
	if err != nil {
		panic(err)
	}
	if _, err := w.Write(data); err != nil {
		panic(err)
	}
}

func sha256File(path string) (string, int64, error) {
	f, err := os.Open(path)
	if err != nil {
		return "", 0, err
	}
	defer f.Close()
	h := sha256.New()
	n, err := io.Copy(h, f)
	if err != nil {
		return "", 0, err
	}
	return fmt.Sprintf("%x", h.Sum(nil)), n, nil
}
