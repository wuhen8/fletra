package main

import (
	"archive/zip"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestFlowPackageRoundTripIncludesInputsAndNoHosts(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	inputDir := filepath.Join(t.TempDir(), "build")
	if err := os.MkdirAll(filepath.Join(inputDir, "bin"), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(inputDir, "VERSION"), []byte("1.2.3\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(inputDir, "bin", "app"), []byte("binary"), 0o755); err != nil {
		t.Fatal(err)
	}
	flow := OrchestrationConfig{
		ID: "flow_old", Name: "发布/生产", Description: "上传构建产物",
		ScriptType: FlowShell, Script: "set -eu\ncat VERSION\n", InputFiles: []string{filepath.Join(inputDir, "VERSION"), inputDir},
		RemoteDir: "/srv/releases", ArtifactPaths: []string{"dist/release.tar.gz"}, RunAs: ExecAsRoot,
		CreatedAt: time.Now().Add(-time.Hour), UpdatedAt: time.Now(),
	}
	out := filepath.Join(t.TempDir(), "release.fletraflow")
	if err := ExportFlowPackage(d.app.dir, flow, out); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.OpenReader(out)
	if err != nil {
		t.Fatal(err)
	}
	entries := map[string]*zip.File{}
	for _, f := range zr.File {
		entries[f.Name] = f
	}
	if entries[flowPackageManifestName] == nil || entries["inputs/VERSION"] == nil || entries["inputs/build/bin/app"] == nil {
		t.Fatalf("package entries = %v", entries)
	}
	rc, err := entries[flowPackageManifestName].Open()
	if err != nil {
		t.Fatal(err)
	}
	var manifest flowPackageManifest
	if err := json.NewDecoder(rc).Decode(&manifest); err != nil {
		t.Fatal(err)
	}
	_ = rc.Close()
	_ = zr.Close()
	if len(manifest.Inputs) != 2 || !manifest.Inputs[1].IsDir {
		t.Fatalf("manifest inputs = %+v", manifest.Inputs)
	}
	if manifest.Flow.InputFiles[0] != "inputs/VERSION" {
		t.Fatalf("manifest flow inputs = %+v", manifest.Flow.InputFiles)
	}

	imported, err := ImportFlowPackage(d.app.dir, out)
	if err != nil {
		t.Fatal(err)
	}
	if imported.ID == flow.ID || imported.Name != flow.Name || strings.TrimRight(imported.Script, "\n") != strings.TrimRight(flow.Script, "\n") || imported.RemoteDir != flow.RemoteDir ||
		imported.RunAs != ExecAsRoot || len(imported.ArtifactPaths) != 1 || imported.ArtifactPaths[0] != "dist/release.tar.gz" {
		t.Fatalf("imported flow = %+v", imported)
	}
	if len(imported.InputFiles) != 2 {
		t.Fatalf("imported input files = %+v", imported.InputFiles)
	}
	version, err := os.ReadFile(imported.InputFiles[0])
	if err != nil || string(version) != "1.2.3\n" {
		t.Fatalf("version input = %q err=%v", version, err)
	}
	app, err := os.ReadFile(filepath.Join(imported.InputFiles[1], "bin", "app"))
	if err != nil || string(app) != "binary" {
		t.Fatalf("directory input = %q err=%v", app, err)
	}
	if _, err := os.Stat(filepath.Join(imported.InputFiles[0])); err != nil {
		t.Fatalf("imported input should persist in app data: %v", err)
	}
}

func TestImportLegacyFlowPackageFormat(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	pkg := filepath.Join(t.TempDir(), "legacy.mysshflow")
	f, err := os.Create(pkg)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	manifest := flowPackageManifest{
		Format: legacyFlowPackageFormat, Version: flowPackageVersion,
		Flow: OrchestrationConfig{Name: "旧包", ScriptType: FlowShell, Script: "echo legacy"},
	}
	body, _ := json.Marshal(manifest)
	mw, _ := zw.CreateHeader(&zip.FileHeader{Name: flowPackageManifestName})
	_, _ = mw.Write(body)
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	got, err := ImportFlowPackage(d.app.dir, pkg)
	if err != nil {
		t.Fatal(err)
	}
	if got.Name != "旧包" || got.Script != "echo legacy" {
		t.Fatalf("imported legacy flow = %+v", got)
	}
}

func TestFlowPackageExportFailsWhenInputMissing(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	err := ExportFlowPackage(d.app.dir, OrchestrationConfig{
		ID: "flow_x", Name: "缺失", ScriptType: FlowShell, Script: "echo ok",
		InputFiles: []string{filepath.Join(t.TempDir(), "not-there.txt")},
	}, filepath.Join(t.TempDir(), "x.fletraflow"))
	if err == nil || !strings.Contains(err.Error(), "输入文件") {
		t.Fatalf("missing input export error = %v", err)
	}
}

func TestImportFlowPackageRejectsEscapingInputPath(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	pkg := filepath.Join(t.TempDir(), "bad.fletraflow")
	f, err := os.Create(pkg)
	if err != nil {
		t.Fatal(err)
	}
	zw := zip.NewWriter(f)
	manifest := flowPackageManifest{
		Format: flowPackageFormat, Version: flowPackageVersion,
		Flow:   OrchestrationConfig{Name: "bad", ScriptType: FlowShell, Script: "echo bad"},
		Inputs: []flowPackageInput{{ArchivePath: "inputs/../escape", IsDir: false}},
	}
	body, _ := json.Marshal(manifest)
	mw, _ := zw.CreateHeader(&zip.FileHeader{Name: flowPackageManifestName})
	_, _ = mw.Write(body)
	iw, _ := zw.CreateHeader(&zip.FileHeader{Name: "inputs/../escape"})
	_, _ = iw.Write([]byte("escape"))
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	_ = f.Close()
	if _, err := ImportFlowPackage(d.app.dir, pkg); err == nil {
		t.Fatal("zip-slip input path was accepted")
	}
}
