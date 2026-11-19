package main

import (
	"archive/zip"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
)

func main() {
	out := "../samples"
	if len(os.Args) > 1 {
		out = os.Args[1]
	}
	if err := os.MkdirAll(out, 0o755); err != nil {
		panic(err)
	}
	clientJar := jar(map[string]string{
		"fabric.mod.json": `{"id":"example_client","name":"Example Client Mod","version":"1.0.0","environment":"client"}`,
	})
	serverJar := jar(map[string]string{
		"fabric.mod.json": `{"id":"example_server","name":"Example Server Mod","version":"1.0.0","environment":"server"}`,
	})
	sodiumJar := jar(map[string]string{
		"META-INF/MANIFEST.MF": "Manifest-Version: 1.0\nImplementation-Title: Sodium\nImplementation-Version: 0.5.8\n",
	})
	mysteryJar := jar(map[string]string{
		"data/example.txt": "This jar has no side metadata.\n",
	})
	files := map[string][]byte{
		"manifest.json":                     []byte(`{"minecraft":{"version":"1.20.1","modLoaders":[{"id":"forge-47.2.0","primary":true}]},"name":"Pack2Server Demo","version":"1.0.0"}`),
		"overrides/mods/example-client.jar": clientJar,
		"overrides/mods/example-server.jar": serverJar,
		"overrides/mods/sodium-demo.jar":    sodiumJar,
		"overrides/mods/mystery-demo.jar":   mysteryJar,
		"overrides/config/demo.toml":        []byte("enabled=true\n"),
		"overrides/shaderpacks/demo.txt":    []byte("client-only shader placeholder\n"),
		"overrides/options.txt":             []byte("fov:0.5\n"),
	}
	if err := writeZip(filepath.Join(out, "DemoClientPack.zip"), files); err != nil {
		panic(err)
	}
	modFiles := map[string][]byte{
		"mods/example-client.jar": clientJar,
		"mods/example-server.jar": serverJar,
		"mods/sodium-demo.jar":    sodiumJar,
		"mods/mystery-demo.jar":   mysteryJar,
	}
	if err := writeZip(filepath.Join(out, "DemoMods.zip"), modFiles); err != nil {
		panic(err)
	}
	fmt.Println("samples written to", out)
}

func jar(files map[string]string) []byte {
	var b bytes.Buffer
	zw := zip.NewWriter(&b)
	for name, content := range files {
		w, _ := zw.Create(name)
		_, _ = w.Write([]byte(content))
	}
	_ = zw.Close()
	return b.Bytes()
}

func writeZip(path string, files map[string][]byte) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	f, err := os.Create(path)
	if err != nil {
		return err
	}
	zw := zip.NewWriter(f)
	for name, data := range files {
		w, err := zw.Create(name)
		if err != nil {
			return err
		}
		if _, err := w.Write(data); err != nil {
			return err
		}
	}
	if err := zw.Close(); err != nil {
		return err
	}
	return f.Close()
}
