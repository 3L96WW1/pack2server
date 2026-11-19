package core

import (
	"archive/zip"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

func writeJar(t *testing.T, path string, files map[string]string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func writeZip(t *testing.T, path string, files map[string]string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatal(err)
	}
	f, err := os.Create(path)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for name, content := range files {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write([]byte(content)); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}
}

func TestInspectModJarSides(t *testing.T) {
	dir := t.TempDir()
	cases := []struct {
		name string
		data map[string]string
		side Side
	}{
		{
			name: "fabric-client.jar",
			data: map[string]string{"fabric.mod.json": `{"id":"demo","name":"Demo","version":"1.0.0","environment":"client"}`},
			side: SideClient,
		},
		{
			name: "fabric-server.jar",
			data: map[string]string{"fabric.mod.json": `{"id":"demo","name":"Demo","version":"1.0.0","environment":"server"}`},
			side: SideServer,
		},
		{
			name: "fabric-both.jar",
			data: map[string]string{"fabric.mod.json": `{"id":"demo","name":"Demo","version":"1.0.0","environment":"*"}`},
			side: SideBoth,
		},
		{
			name: "legacy-client.jar",
			data: map[string]string{"mcmod.info": `[{"modid":"legacy","name":"Legacy","version":"1.0","clientSideOnly":true}]`},
			side: SideClient,
		},
		{
			name: "forge.jar",
			data: map[string]string{"META-INF/mods.toml": `modLoader="javafml"
loaderVersion="[47,)"
[[mods]]
modId="forge_mod"
displayName="Forge Mod"
version="2.0.0"
`},
			side: SideUnknown,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			path := filepath.Join(dir, tc.name)
			writeJar(t, path, tc.data)
			got, err := inspectModJar(path)
			if err != nil {
				t.Fatal(err)
			}
			if got.Side != tc.side {
				t.Fatalf("side = %s, want %s (reason %s)", got.Side, tc.side, got.Reason)
			}
		})
	}
}

func TestBuildPackageName(t *testing.T) {
	got, err := BuildPackageName("ServerFiles", "1.0.0", true)
	if err != nil || got != "ServerFiles-1.0.0" {
		t.Fatalf("got %q, %v", got, err)
	}
	if _, err := BuildPackageName("bad/name", "", false); err == nil {
		t.Fatal("expected invalid name error")
	}
	if _, err := BuildPackageName("CON", "", false); err == nil {
		t.Fatal("expected reserved name error")
	}
	if _, err := BuildPackageName("ServerFiles", "", true); err == nil {
		t.Fatal("expected missing version error")
	}
	if got, err := BuildPackageName("ServerFiles.zip", "2.0", true); err != nil || got != "ServerFiles-2.0" {
		t.Fatalf("got %q, %v", got, err)
	}
}

func makeClientPack(t *testing.T) string {
	t.Helper()
	root := t.TempDir()
	writeJar(t, filepath.Join(root, "mods", "client.jar"), map[string]string{
		"fabric.mod.json": `{"id":"client_mod","name":"Client Mod","version":"1.0.0","environment":"client"}`,
	})
	writeJar(t, filepath.Join(root, "mods", "serverlib.jar"), map[string]string{
		"fabric.mod.json": `{"id":"server_mod","name":"Server Mod","version":"1.0.0","environment":"server"}`,
	})
	writeJar(t, filepath.Join(root, "mods", "sodium-0.5.8.jar"), map[string]string{
		"META-INF/MANIFEST.MF": "Manifest-Version: 1.0\nImplementation-Title: Sodium\n",
	})
	writeJar(t, filepath.Join(root, "mods", "mystery.jar"), map[string]string{
		"data/readme.txt": "no metadata",
	})
	if err := os.MkdirAll(filepath.Join(root, "config"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "config", "server.toml"), []byte("enabled=true\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(filepath.Join(root, "shaderpacks"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "shaderpacks", "shader.zip"), []byte("shader"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "options.txt"), []byte("fov:0.5\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	return root
}

func TestConvertPack(t *testing.T) {
	root := makeClientPack(t)
	p, err := OpenPack(root, ScanOptions{Online: false})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if len(p.Mods) != 4 {
		t.Fatalf("mods = %d, want 4", len(p.Mods))
	}
	var clientKey, sodiumKey string
	for _, m := range p.Mods {
		switch m.FileName {
		case "client.jar":
			clientKey = m.Key
			if !m.AutoRemove || m.Side != SideClient {
				t.Fatalf("client mod side = %s auto = %v", m.Side, m.AutoRemove)
			}
		case "sodium-0.5.8.jar":
			sodiumKey = m.Key
			if m.Side != SideClient {
				t.Fatalf("sodium side = %s reason %s", m.Side, m.Reason)
			}
		case "serverlib.jar":
			if m.Side != SideServer || m.Removable {
				t.Fatalf("server mod should be protected, side=%s removable=%v", m.Side, m.Removable)
			}
		}
	}
	out := t.TempDir()
	result, err := p.Convert(ConvertOptions{
		OutputDir:             out,
		Name:                  "ServerFiles",
		Version:               "1.0.0",
		AddVersion:            true,
		Format:                FormatZip,
		Exclude:               map[string]bool{clientKey: true, sodiumKey: true},
		RemoveClientResources: true,
		GenerateScripts:       true,
		GenerateServerConfig:  true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if filepath.Base(result.OutputPath) != "ServerFiles-1.0.0.zip" {
		t.Fatalf("output = %s", result.OutputPath)
	}
	zr, err := zip.OpenReader(result.OutputPath)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	names := make(map[string]bool)
	for _, f := range zr.File {
		names[f.Name] = true
	}
	for _, want := range []string{
		"mods/serverlib.jar", "mods/mystery.jar", "config/server.toml",
		"server.properties", "eula.txt", "user_jvm_args.txt",
		"start-server.bat", "start-server.sh", "Pack2Server-服务端说明.txt", "Pack2Server-report.txt",
	} {
		if !names[want] {
			t.Errorf("missing %s", want)
		}
	}
	for _, banned := range []string{"mods/client.jar", "mods/sodium-0.5.8.jar", "shaderpacks/shader.zip", "options.txt"} {
		if names[banned] {
			t.Errorf("unexpected %s", banned)
		}
	}
}

func TestCleanModsZip(t *testing.T) {
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "mods.zip")
	writeJar(t, filepath.Join(dir, "staging", "client.jar"), map[string]string{
		"fabric.mod.json": `{"id":"client_mod","name":"Client Mod","version":"1","environment":"client"}`,
	})
	writeJar(t, filepath.Join(dir, "staging", "server.jar"), map[string]string{
		"fabric.mod.json": `{"id":"server_mod","name":"Server Mod","version":"1","environment":"server"}`,
	})
	writeZip(t, zipPath, map[string]string{
		"mods/client.jar": "placeholder",
		"mods/server.jar": "placeholder",
	})
	// The zip above intentionally only checks container handling; replace it
	// with a real zip containing the two jars.
	f, err := os.Create(zipPath)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for _, name := range []string{"client.jar", "server.jar"} {
		w, err := zw.Create("mods/" + name)
		if err != nil {
			t.Fatal(err)
		}
		data, err := os.ReadFile(filepath.Join(dir, "staging", name))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	session, err := OpenMods(zipPath, ScanOptions{Online: false})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	if len(session.Mods) != 2 {
		t.Fatalf("mods = %d", len(session.Mods))
	}
	var clientKey string
	for _, m := range session.Mods {
		if m.FileName == "client.jar" {
			clientKey = m.Key
		}
	}
	out := t.TempDir()
	result, err := session.Clean(CleanOptions{
		OutputDir: out,
		Name:      "Mods-Clean",
		Format:    FormatZip,
		Exclude:   map[string]bool{clientKey: true},
	})
	if err != nil {
		t.Fatal(err)
	}
	zr, err := zip.OpenReader(result.OutputPath)
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	names := make(map[string]bool)
	for _, f := range zr.File {
		names[f.Name] = true
	}
	if !names["mods/server.jar"] || names["mods/client.jar"] {
		t.Fatalf("unexpected output: %v", names)
	}
}

func TestZipSlipRejected(t *testing.T) {
	dir := t.TempDir()
	zipPath := filepath.Join(dir, "bad.zip")
	writeZip(t, zipPath, map[string]string{"../evil.txt": "evil"})
	_, err := ExtractZip(zipPath, filepath.Join(dir, "out"), nil)
	if err == nil || !strings.Contains(err.Error(), "越界") {
		t.Fatalf("expected traversal error, got %v", err)
	}
}

func TestCurseForgeLayeringAndFolderOutput(t *testing.T) {
	root := t.TempDir()
	manifest := `{"minecraft":{"version":"1.20.1","modLoaders":[{"id":"forge-47.2.0","primary":true}]},"name":"Demo"}`
	if err := os.WriteFile(filepath.Join(root, "manifest.json"), []byte(manifest), 0o644); err != nil {
		t.Fatal(err)
	}
	writeJar(t, filepath.Join(root, "overrides", "mods", "client.jar"), map[string]string{
		"fabric.mod.json": `{"id":"client_mod","name":"Client Mod","version":"1","environment":"client"}`,
	})
	writeJar(t, filepath.Join(root, "overrides", "mods", "server.jar"), map[string]string{
		"fabric.mod.json": `{"id":"server_mod","name":"Server Mod","version":"1","environment":"server"}`,
	})
	if err := os.MkdirAll(filepath.Join(root, "overrides", "config"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "overrides", "config", "demo.toml"), []byte("a=1\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	p, err := OpenPack(root, ScanOptions{Online: false})
	if err != nil {
		t.Fatal(err)
	}
	if p.Kind != KindCurseForge || p.Loader != "Forge" || p.MinecraftVersion != "1.20.1" {
		t.Fatalf("kind=%s loader=%s mc=%s", p.Kind, p.Loader, p.MinecraftVersion)
	}
	if _, ok := p.Entries["overrides/mods/server.jar"]; ok {
		t.Fatal("override prefix was not flattened")
	}
	if _, ok := p.Entries["mods/server.jar"]; !ok {
		t.Fatal("expected flattened mod entry")
	}
	if _, ok := p.Entries["manifest.json"]; ok {
		t.Fatal("manifest should not be copied")
	}
	p.Close()

	p2, err := OpenPack(root, ScanOptions{Online: false})
	if err != nil {
		t.Fatal(err)
	}
	defer p2.Close()
	clientKey := ""
	for _, m := range p2.Mods {
		if m.FileName == "client.jar" {
			clientKey = m.Key
		}
	}
	out := t.TempDir()
	result, err := p2.Convert(ConvertOptions{
		OutputDir: out, Name: "ServerFiles", Format: FormatFolder,
		Exclude: map[string]bool{clientKey: true}, RemoveClientResources: true,
		GenerateScripts: true, GenerateServerConfig: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(filepath.Join(result.OutputPath, "mods", "server.jar")); err != nil {
		t.Fatalf("folder output was deleted or incomplete: %v", err)
	}
	if _, err := os.Stat(filepath.Join(result.OutputPath, "start-server.sh")); err != nil {
		t.Fatal(err)
	}
}

func TestCleanFolderOutput(t *testing.T) {
	root := t.TempDir()
	writeJar(t, filepath.Join(root, "client.jar"), map[string]string{
		"fabric.mod.json": `{"id":"client_mod","name":"Client Mod","version":"1","environment":"client"}`,
	})
	writeJar(t, filepath.Join(root, "server.jar"), map[string]string{
		"fabric.mod.json": `{"id":"server_mod","name":"Server Mod","version":"1","environment":"server"}`,
	})
	writeJar(t, filepath.Join(root, "sodium-1.jar"), map[string]string{
		"META-INF/MANIFEST.MF": "Manifest-Version: 1.0\n",
	})
	session, err := OpenMods(root, ScanOptions{Online: false})
	if err != nil {
		t.Fatal(err)
	}
	defer session.Close()
	var exclude = map[string]bool{}
	for _, m := range session.Mods {
		if m.FileName == "client.jar" || m.FileName == "sodium-1.jar" {
			exclude[m.Key] = true
		}
	}
	out := t.TempDir()
	result, err := session.Clean(CleanOptions{OutputDir: out, Name: "Mods", Format: FormatFolder, Exclude: exclude})
	if err != nil {
		t.Fatal(err)
	}
	entries, err := os.ReadDir(result.OutputPath)
	if err != nil {
		t.Fatal(err)
	}
	if len(entries) != 1 || entries[0].Name() != "server.jar" {
		t.Fatalf("unexpected output dir: %v", entries)
	}
}

func TestModrinthPackDownloadsServerFiles(t *testing.T) {
	serverJarPath := filepath.Join(t.TempDir(), "server.jar")
	writeJar(t, serverJarPath, map[string]string{
		"fabric.mod.json": `{"id":"server_mod","name":"Server Mod","version":"1.0","environment":"server"}`,
	})
	serverData, err := os.ReadFile(serverJarPath)
	if err != nil {
		t.Fatal(err)
	}
	hash, _, err := fileSHA1(serverJarPath)
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write(serverData)
	}))
	defer ts.Close()
	oldClient := downloadHTTPClient
	downloadHTTPClient = ts.Client()
	defer func() { downloadHTTPClient = oldClient }()

	index := fmt.Sprintf(`{
  "formatVersion": 1,
  "game": "minecraft",
  "name": "MR Demo",
  "files": [
    {"path":"./mods/client.jar","hashes":{"sha1":"0000000000000000000000000000000000000000"},"env":{"client":"required","server":"unsupported"},"downloads":[]},
    {"path":"./mods/server.jar","hashes":{"sha1":"%s"},"env":{"client":"required","server":"required"},"downloads":["%s"]}
  ],
  "dependencies": {"minecraft":"1.20.1","fabric-loader":"0.15.0"}
}`, hash, ts.URL)
	root := t.TempDir()
	f, err := os.Create(filepath.Join(root, "Demo.mrpack"))
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	for name, data := range map[string][]byte{
		"modrinth.index.json":        []byte(index),
		"overrides/config/demo.toml": []byte("x=1\n"),
	} {
		w, err := zw.Create(name)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(data); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	if err := f.Close(); err != nil {
		t.Fatal(err)
	}

	p, err := OpenPack(filepath.Join(root, "Demo.mrpack"), ScanOptions{Online: true})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	if p.Kind != KindModrinth || p.Loader != "Fabric" || p.MinecraftVersion != "1.20.1" {
		t.Fatalf("kind=%s loader=%s mc=%s", p.Kind, p.Loader, p.MinecraftVersion)
	}
	if _, ok := p.Entries["mods/server.jar"]; !ok {
		t.Fatal("server mod was not downloaded into entries")
	}
	if _, ok := p.Entries["mods/client.jar"]; ok {
		t.Fatal("client-only mrpack file should not be included")
	}
	var sawClient, sawServer bool
	for _, m := range p.Mods {
		if m.FileName == "client.jar" && m.Side == SideClient {
			sawClient = true
		}
		if m.FileName == "server.jar" && m.Side == SideServer {
			sawServer = true
		}
	}
	if !sawClient || !sawServer {
		t.Fatalf("unexpected mods: %+v", p.Mods)
	}
}

func TestMcmodInfoMultipleEntries(t *testing.T) {
	dir := t.TempDir()
	mixed := filepath.Join(dir, "mixed.jar")
	writeJar(t, mixed, map[string]string{
		"mcmod.info": `[{"modid":"client_part","clientSideOnly":true},{"modid":"server_part","serverSideOnly":true}]`,
	})
	got, err := inspectModJar(mixed)
	if err != nil {
		t.Fatal(err)
	}
	if got.Side != SideServer {
		t.Fatalf("mixed mcmod side = %s, want server", got.Side)
	}
	allClient := filepath.Join(dir, "allclient.jar")
	writeJar(t, allClient, map[string]string{
		"mcmod.info": `[{"modid":"a","clientSideOnly":true},{"modid":"b","clientSideOnly":true}]`,
	})
	got, err = inspectModJar(allClient)
	if err != nil {
		t.Fatal(err)
	}
	if got.Side != SideClient {
		t.Fatalf("all-client mcmod side = %s, want client", got.Side)
	}
}

func TestSymlinkSeparationChecks(t *testing.T) {
	dir := t.TempDir()
	realFile := filepath.Join(dir, "real.zip")
	if err := os.WriteFile(realFile, []byte("source"), 0o644); err != nil {
		t.Fatal(err)
	}
	link := filepath.Join(dir, "input.zip")
	if err := os.Symlink(realFile, link); err != nil {
		t.Skip("symlink not supported:", err)
	}
	if err := CheckInputOutputSeparation(link, realFile); err == nil {
		t.Fatal("expected symlinked input/output collision to be rejected")
	}
	srcDir := filepath.Join(dir, "src")
	if err := os.MkdirAll(srcDir, 0o755); err != nil {
		t.Fatal(err)
	}
	outLink := filepath.Join(dir, "out")
	if err := os.Symlink(srcDir, outLink); err != nil {
		t.Skip("symlink not supported:", err)
	}
	if err := CheckInputOutputSeparation(srcDir, filepath.Join(outLink, "ServerFiles")); err == nil {
		t.Fatal("expected output symlink into source to be rejected")
	}
}

func TestOutputTargetDoesNotCreateDirectory(t *testing.T) {
	root := t.TempDir()
	out := filepath.Join(root, "new", "nested")
	if _, err := OutputTarget(out, "ServerFiles", FormatFolder); err != nil {
		t.Fatal(err)
	}
	if _, err := os.Stat(out); !os.IsNotExist(err) {
		t.Fatal("OutputTarget must not create the output directory")
	}
}

func TestShellScriptForgeUnixArgsAndJVMArgs(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("shell script test")
	}
	dir := t.TempDir()
	script := startShellScript("Forge")
	if err := os.WriteFile(filepath.Join(dir, "start-server.sh"), []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "user_jvm_args.txt"), []byte("-Xms1G\r\n-Xmx2G"), 0o644); err != nil {
		t.Fatal(err)
	}
	logPath := filepath.Join(dir, "java-args.txt")
	bin := filepath.Join(dir, "bin")
	if err := os.MkdirAll(bin, 0o755); err != nil {
		t.Fatal(err)
	}
	fakeJava := "#!/usr/bin/env bash\nprintf '%s\\n' \"$@\" > \"$LOG_PATH\"\n"
	if err := os.WriteFile(filepath.Join(bin, "java"), []byte(fakeJava), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "forge-1.20.1-47.2.0-installer.jar"), []byte("installer"), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command("bash", "start-server.sh")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"), "LOG_PATH="+logPath)
	out, _ := cmd.CombinedOutput()
	if strings.Contains(string(out), "Starting forge") {
		t.Fatalf("installer was executed: %s", out)
	}
	// A real Forge server jar should run with arguments split from CRLF lines.
	if err := os.WriteFile(filepath.Join(dir, "forge-1.20.1-47.2.0.jar"), []byte("server"), 0o644); err != nil {
		t.Fatal(err)
	}
	cmd = exec.Command("bash", "start-server.sh")
	cmd.Dir = dir
	cmd.Env = append(os.Environ(), "PATH="+bin+string(os.PathListSeparator)+os.Getenv("PATH"), "LOG_PATH="+logPath)
	out2, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("script failed: %v\n%s", err, out2)
	}
	args, err := os.ReadFile(logPath)
	if err != nil {
		t.Fatal(err)
	}
	got := string(args)
	if !strings.Contains(got, "-Xms1G\n-Xmx2G\n") || strings.Contains(got, "\r") {
		t.Fatalf("bad JVM args: %q", got)
	}
}

func TestDependencyAndDuplicateWarnings(t *testing.T) {
	root := t.TempDir()
	writeJar(t, filepath.Join(root, "mods", "client-lib.jar"), map[string]string{
		"fabric.mod.json": `{"id":"client_lib","name":"Client Lib","version":"1","environment":"client"}`,
	})
	writeJar(t, filepath.Join(root, "mods", "server-mod.jar"), map[string]string{
		"fabric.mod.json": `{"id":"server_mod","name":"Server Mod","version":"1","environment":"server","depends":{"client_lib":"*"}}`,
	})
	writeJar(t, filepath.Join(root, "mods", "server-mod-old.jar"), map[string]string{
		"fabric.mod.json": `{"id":"server_mod","name":"Server Mod Old","version":"0.9","environment":"server"}`,
	})
	p, err := OpenPack(root, ScanOptions{Online: false})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	foundDuplicate := false
	for _, warning := range p.Warnings {
		if strings.Contains(warning, "重复 Mod ID") {
			foundDuplicate = true
		}
	}
	if !foundDuplicate {
		t.Fatalf("missing duplicate warning: %v", p.Warnings)
	}
	var clientKey string
	for _, m := range p.Mods {
		if m.FileName == "client-lib.jar" {
			clientKey = m.Key
		}
	}
	result, err := p.Convert(ConvertOptions{
		OutputDir: t.TempDir(), Name: "ServerFiles", Format: FormatZip,
		Exclude: map[string]bool{clientKey: true}, RemoveClientResources: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	foundDependency := false
	for _, warning := range result.Warnings {
		if strings.Contains(warning, "依赖") && strings.Contains(warning, "client_lib") {
			foundDependency = true
		}
	}
	if !foundDependency {
		t.Fatalf("missing dependency warning: %v", result.Warnings)
	}
}

func TestOverwriteKeepsBackup(t *testing.T) {
	root := makeClientPack(t)
	p, err := OpenPack(root, ScanOptions{Online: false})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	out := t.TempDir()
	target := filepath.Join(out, "ServerFiles")
	if err := os.MkdirAll(target, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(target, "old.txt"), []byte("old"), 0o644); err != nil {
		t.Fatal(err)
	}
	result, err := p.Convert(ConvertOptions{
		OutputDir: out, Name: "ServerFiles", Format: FormatFolder,
		RemoveClientResources: true, Overwrite: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	matches, err := filepath.Glob(filepath.Join(out, ".pack2server-old-ServerFiles-*"))
	if err != nil || len(matches) == 0 {
		t.Fatalf("backup not found: %v, %v", matches, err)
	}
	foundWarning := false
	for _, warning := range result.Warnings {
		if strings.Contains(warning, "备份") {
			foundWarning = true
		}
	}
	if !foundWarning {
		t.Fatalf("backup warning missing: %v", result.Warnings)
	}
}

func TestForgeDependencies(t *testing.T) {
	data := []byte(`[[dependencies.example]]
modId="required_lib"
mandatory=true
[[dependencies.example]]
modId="optional_lib"
mandatory=false
`)
	deps := parseForgeDependencies(data)
	if len(deps) != 1 || deps[0] != "required_lib" {
		t.Fatalf("deps = %v", deps)
	}
}

func TestBatchScriptReadsJVMArgs(t *testing.T) {
	script := startBatScript("Forge")
	if strings.Contains(script, "@user_jvm_args.txt") {
		t.Fatal("batch script still depends on Java 9 argfile")
	}
	if !strings.Contains(script, `for /f "usebackq delims=" %%A in ("user_jvm_args.txt")`) {
		t.Fatal("batch script does not read JVM args for Java 8")
	}
}

func TestPCLClientLauncherDirectoryIsRemoved(t *testing.T) {
	if !isClientJunk("PCL/config.json") {
		t.Fatal("PCL launcher directory should be treated as client junk")
	}
	if !isClientJunk("HMCL/accounts.json") {
		t.Fatal("HMCL launcher directory should be treated as client junk")
	}
}

func TestServerSettingsValidationAndProperties(t *testing.T) {
	settings := DefaultServerSettings()
	settings.Port = 25566
	settings.MOTD = "Hello Pack2Server"
	settings.MaxPlayers = 42
	settings.OnlineMode = false
	settings.AllowFlight = true
	settings.WhiteList = true
	settings.PVP = false
	settings.CommandBlocks = false
	settings.Difficulty = "hard"
	settings.ViewDistance = 12
	settings.SimulationDistance = 8
	settings.LevelName = "testworld"
	settings.Gamemode = "creative"
	settings.Properties = map[string]string{
		"enable-rcon":   "true",
		"rcon.password": "secret",
		"custom-key":    "custom-value",
	}
	if err := settings.Validate(); err != nil {
		t.Fatal(err)
	}
	existing := []byte("# keep me\nserver-port=25565\ncustom-key=keep\n")
	got := string(BuildServerProperties(existing, settings))
	for _, want := range []string{
		"custom-key=custom-value", "server-port=25566", "motd=Hello Pack2Server",
		"max-players=42", "online-mode=false", "allow-flight=true",
		"white-list=true", "pvp=false", "enable-command-block=false",
		"difficulty=hard", "view-distance=12", "simulation-distance=8",
		"level-name=testworld", "gamemode=creative",
		"enable-rcon=true", "rcon.password=secret", "custom-key=custom-value",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("missing %q in:\n%s", want, got)
		}
	}
}

func TestCoreInstallerURLs(t *testing.T) {
	forge, err := coreInstallerURL("Forge", "1.20.1", "47.2.0")
	if err != nil || !strings.Contains(forge, "forge-1.20.1-47.2.0-installer.jar") {
		t.Fatalf("forge url: %q, %v", forge, err)
	}
	neo, err := coreInstallerURL("NeoForge", "1.21.1", "21.1.0")
	if err != nil || !strings.Contains(neo, "neoforge-21.1.0-installer.jar") {
		t.Fatalf("neoforge url: %q, %v", neo, err)
	}
	if _, err := coreInstallerURL("Quilt", "1.20.1", "0.23.1"); err == nil {
		t.Fatal("expected Quilt manual-install error")
	}
}

func TestConvertWritesConfiguredServerProperties(t *testing.T) {
	root := makeClientPack(t)
	p, err := OpenPack(root, ScanOptions{Online: false})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	settings := DefaultServerSettings()
	settings.Port = 25577
	settings.MOTD = "Pack2Server Test"
	settings.MaxPlayers = 31
	settings.AllowFlight = true
	settings.MemoryMin = "2G"
	settings.MemoryMax = "6G"
	out := t.TempDir()
	result, err := p.Convert(ConvertOptions{
		OutputDir: out, Name: "Configured", Format: FormatFolder,
		Settings: &settings, GenerateServerConfig: true, RemoveClientResources: true,
	})
	if err != nil {
		t.Fatal(err)
	}
	props, err := os.ReadFile(filepath.Join(result.OutputPath, "server.properties"))
	if err != nil {
		t.Fatal(err)
	}
	text := string(props)
	for _, want := range []string{"server-port=25577", "motd=Pack2Server Test", "max-players=31", "allow-flight=true"} {
		if !strings.Contains(text, want) {
			t.Errorf("missing %q in server.properties:\n%s", want, text)
		}
	}
	jvm, err := os.ReadFile(filepath.Join(result.OutputPath, "user_jvm_args.txt"))
	if err != nil {
		t.Fatal(err)
	}
	if string(jvm) != "-Xms2G\n-Xmx6G\n" {
		t.Fatalf("jvm args = %q", jvm)
	}
}

func TestConvertInstallsCoreWithFakeJava(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("fake java shell script test")
	}
	root := makeClientPack(t)
	p, err := OpenPack(root, ScanOptions{Online: false})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	dir := t.TempDir()
	fakeJava := filepath.Join(dir, "java")
	script := "#!/usr/bin/env bash\nprintf 'core-installed\\n' > core.txt\n"
	if err := os.WriteFile(fakeJava, []byte(script), 0o755); err != nil {
		t.Fatal(err)
	}
	installer := filepath.Join(dir, "forge-installer.jar")
	if err := os.WriteFile(installer, []byte("fake"), 0o644); err != nil {
		t.Fatal(err)
	}
	out := t.TempDir()
	result, err := p.Convert(ConvertOptions{
		OutputDir: out, Name: "WithCore", Format: FormatFolder,
		Settings:             func() *ServerSettings { s := DefaultServerSettings(); return &s }(),
		GenerateServerConfig: true,
		Core: &CoreInstallOptions{
			Install: true, AutoDownload: false, Loader: "Forge",
			LoaderVersion: "47.2.0", MinecraftVersion: "1.20.1",
			InstallerPath: installer, JavaPath: fakeJava,
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !result.CoreInstalled {
		t.Fatal("core was not marked installed")
	}
	if _, err := os.Stat(filepath.Join(result.OutputPath, "core.txt")); err != nil {
		t.Fatalf("fake core output missing: %v", err)
	}
}

func TestMOTDDefaultsAndColors(t *testing.T) {
	if got := DefaultServerSettings().MOTD; got != "A Minecraft Server" {
		t.Fatalf("default MOTD = %q", got)
	}
	if got := ApplyMOTDColor("Hello", "c"); got != "§cHello" {
		t.Fatalf("colored MOTD = %q", got)
	}
	if got := ApplyMOTDColor("§aHello", "b"); got != "§bHello" {
		t.Fatalf("recolored MOTD = %q", got)
	}
	if len(MOTDColorPresets()) < 16 {
		t.Fatal("expected 16 Minecraft colors")
	}
}

func TestConvertContinuesWhenCoreFails(t *testing.T) {
	root := makeClientPack(t)
	p, err := OpenPack(root, ScanOptions{Online: false})
	if err != nil {
		t.Fatal(err)
	}
	defer p.Close()
	out := t.TempDir()
	result, err := p.Convert(ConvertOptions{
		OutputDir: out, Name: "NoCore", Format: FormatFolder,
		GenerateServerConfig: true,
		ContinueWithoutCore:  true,
		Core: &CoreInstallOptions{
			Install: true, AutoDownload: false, Loader: "Forge",
			LoaderVersion: "47.2.0", MinecraftVersion: "1.20.1",
			JavaPath: filepath.Join(out, "missing-java.exe"),
		},
	})
	if err != nil {
		t.Fatal(err)
	}
	if result.CoreInstalled {
		t.Fatal("core should not be installed")
	}
	if len(result.Warnings) == 0 {
		t.Fatal("expected a core failure warning")
	}
}
