package ui

import (
	"archive/zip"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
)

const (
	flowPackageFormat         = "fletra-flow"
	legacyFlowPackageFormat   = "myssh-flow"
	flowPackageVersion        = 1
	flowPackageManifestName   = "flow.json"
	flowPackageInputsDir      = "inputs"
	flowPackageMaxManifestLen = 4 << 20
)

type flowPackageInput struct {
	ArchivePath string `json:"archivePath"`
	IsDir       bool   `json:"isDir,omitempty"`
	LocalPath   string `json:"-"`
}

type flowPackageManifest struct {
	Format     string              `json:"format"`
	Version    int                 `json:"version"`
	ExportedAt time.Time           `json:"exportedAt"`
	Flow       OrchestrationConfig `json:"flow"`
	Inputs     []flowPackageInput  `json:"inputs,omitempty"`
}

func flowPackageFileName(o OrchestrationConfig) string {
	name := safeLogFileName(o.Name)
	base := strings.TrimSuffix(name, filepath.Ext(name))
	if base == "" || base == "execution" || base == "input" {
		base = "orchestration"
	}
	return base + ".fletraflow"
}

func archiveSafeName(name string) string {
	name = strings.TrimSpace(strings.ReplaceAll(name, "\\", "/"))
	if name == "" || name == "." || name == ".." {
		return "input"
	}
	var b strings.Builder
	for _, r := range name {
		switch {
		case r == '/' || r == ':' || r == '*' || r == '?' || r == '"' ||
			r == '<' || r == '>' || r == '|' || r < 32:
			b.WriteRune('_')
		default:
			b.WriteRune(r)
		}
	}
	out := strings.TrimSpace(b.String())
	if out == "" || out == "." || out == ".." {
		return "input"
	}
	return out
}

func packagePathSafe(name string) (string, error) {
	clean := path.Clean(strings.ReplaceAll(strings.TrimSpace(name), "\\", "/"))
	if clean == "." || clean == "" || clean == ".." || strings.HasPrefix(clean, "../") || path.IsAbs(clean) {
		return "", fmt.Errorf(L("编排包内路径非法：%s"), name)
	}
	return clean, nil
}

func writeZipDir(zw *zip.Writer, name string, when time.Time) error {
	name = strings.TrimSuffix(name, "/") + "/"
	header := &zip.FileHeader{Name: name, Method: zip.Store}
	header.SetMode(os.ModeDir | 0o755)
	header.Modified = when
	_, err := zw.CreateHeader(header)
	return err
}

func writeZipFile(zw *zip.Writer, name, local string, info os.FileInfo) error {
	src, err := os.Open(local)
	if err != nil {
		return err
	}
	defer src.Close()
	header, err := zip.FileInfoHeader(info)
	if err != nil {
		return err
	}
	header.Name = name
	header.Method = zip.Deflate
	header.Modified = info.ModTime()
	header.SetMode(info.Mode())
	w, err := zw.CreateHeader(header)
	if err != nil {
		return err
	}
	_, err = io.Copy(w, src)
	return err
}

func addFlowInputToPackage(zw *zip.Writer, archivePath, local string, info os.FileInfo) error {
	if !info.IsDir() {
		return writeZipFile(zw, archivePath, local, info)
	}
	if err := writeZipDir(zw, archivePath, info.ModTime()); err != nil {
		return err
	}
	return filepath.WalkDir(local, func(p string, entry os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if p == local {
			return nil
		}
		info, err := entry.Info()
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return nil
		}
		rel, err := filepath.Rel(local, p)
		if err != nil {
			return err
		}
		name := path.Join(archivePath, filepath.ToSlash(rel))
		if info.IsDir() {
			return writeZipDir(zw, name, info.ModTime())
		}
		if !info.Mode().IsRegular() {
			return nil
		}
		return writeZipFile(zw, name, p, info)
	})
}

// ExportFlowPackage writes a portable .fletraflow ZIP containing the script,
// all settings, and every local input file or folder. Host selection and run
// history are intentionally absent: the receiver creates a task and chooses
// their own hosts.
func ExportFlowPackage(appDir string, original OrchestrationConfig, dest string) error {
	_ = appDir
	if strings.TrimSpace(dest) == "" {
		return errors.New(L("请选择导出位置"))
	}
	flow := cloneOrchestration(original)
	if strings.TrimSpace(flow.Name) == "" {
		flow.Name = L("未命名编排")
	}

	inputs := make([]flowPackageInput, 0, len(flow.InputFiles))
	used := map[string]bool{}
	for _, local := range flow.InputFiles {
		local = strings.TrimSpace(local)
		if local == "" {
			continue
		}
		info, err := os.Stat(local)
		if err != nil {
			return fmt.Errorf(L("读取输入文件 %s 失败：%w"), local, err)
		}
		name := archiveSafeName(filepath.Base(local))
		base := name
		for n := 2; used[name]; n++ {
			name = fmt.Sprintf("%s-%d", base, n)
		}
		used[name] = true
		inputs = append(inputs, flowPackageInput{
			ArchivePath: path.Join(flowPackageInputsDir, filepath.ToSlash(name)),
			IsDir:       info.IsDir(),
			LocalPath:   local,
		})
	}

	flow.InputFiles = make([]string, 0, len(inputs))
	for _, in := range inputs {
		flow.InputFiles = append(flow.InputFiles, in.ArchivePath)
	}
	manifest := flowPackageManifest{
		Format:     flowPackageFormat,
		Version:    flowPackageVersion,
		ExportedAt: time.Now(),
		Flow:       flow,
		Inputs:     inputs,
	}
	body, err := json.MarshalIndent(manifest, "", "  ")
	if err != nil {
		return err
	}

	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	tmp, err := os.CreateTemp(filepath.Dir(dest), ".fletraflow-*")
	if err != nil {
		return err
	}
	tmpPath := tmp.Name()
	keep := false
	defer func() {
		_ = tmp.Close()
		if !keep {
			_ = os.Remove(tmpPath)
		}
	}()

	zw := zip.NewWriter(tmp)
	mw, err := zw.CreateHeader(&zip.FileHeader{Name: flowPackageManifestName, Method: zip.Deflate})
	if err != nil {
		return err
	}
	if _, err := mw.Write(body); err != nil {
		return err
	}
	for _, in := range inputs {
		local := in.LocalPath
		// Use the manifest's sanitized duplicate-safe name, not the original
		// basename, so the archive and flow.InputFiles stay in sync.
		info, err := os.Stat(local)
		if err != nil {
			return fmt.Errorf(L("读取输入文件 %s 失败：%w"), local, err)
		}
		if err := addFlowInputToPackage(zw, in.ArchivePath, local, info); err != nil {
			return fmt.Errorf(L("打包输入文件 %s 失败：%w"), local, err)
		}
	}
	if err := zw.Close(); err != nil {
		return err
	}
	if err := tmp.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmpPath, 0o600); err != nil {
		return err
	}
	if err := os.Rename(tmpPath, dest); err != nil {
		return err
	}
	keep = true
	return nil
}

func copyZipFile(dst, src string, f *zip.File) error {
	if err := os.MkdirAll(filepath.Dir(dst), 0o700); err != nil {
		return err
	}
	rc, err := f.Open()
	if err != nil {
		return err
	}
	defer rc.Close()
	mode := f.Mode().Perm()
	if mode == 0 {
		mode = 0o600
	}
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, rc); err != nil {
		_ = out.Close()
		return err
	}
	if err := out.Close(); err != nil {
		return err
	}
	return os.Chmod(dst, mode)
}

func extractPackageInputs(zr *zip.Reader, inputs []flowPackageInput, root string) error {
	byName := map[string]*zip.File{}
	for _, f := range zr.File {
		name, err := packagePathSafe(f.Name)
		if err != nil {
			return err
		}
		byName[name] = f
	}
	for _, in := range inputs {
		archivePath, err := packagePathSafe(in.ArchivePath)
		if err != nil {
			return err
		}
		if !strings.HasPrefix(archivePath, flowPackageInputsDir+"/") {
			return fmt.Errorf(L("输入文件路径不在 inputs 目录：%s"), in.ArchivePath)
		}
		base := path.Base(archivePath)
		if base == "." || base == ".." || base == flowPackageInputsDir {
			return fmt.Errorf(L("输入文件名称非法：%s"), in.ArchivePath)
		}
		destRoot := filepath.Join(root, filepath.FromSlash(base))
		if !in.IsDir {
			f, ok := byName[archivePath]
			if !ok || f.FileInfo().IsDir() {
				return fmt.Errorf(L("编排包缺少输入文件：%s"), base)
			}
			if err := copyZipFile(destRoot, archivePath, f); err != nil {
				return err
			}
			continue
		}
		if err := os.MkdirAll(destRoot, 0o700); err != nil {
			return err
		}
		prefix := archivePath + "/"
		found := false
		for name, f := range byName {
			if name != archivePath && !strings.HasPrefix(name, prefix) {
				continue
			}
			found = true
			if name == archivePath || f.FileInfo().IsDir() {
				continue
			}
			if f.Mode()&os.ModeSymlink != 0 {
				continue
			}
			rel := strings.TrimPrefix(strings.TrimPrefix(name, prefix), "/")
			if rel == "" {
				continue
			}
			dst := filepath.Join(destRoot, filepath.FromSlash(rel))
			if err := copyZipFile(dst, name, f); err != nil {
				return err
			}
		}
		if !found {
			return fmt.Errorf(L("编排包缺少输入目录：%s"), base)
		}
	}
	return nil
}

// ImportFlowPackage restores a portable package. It always allocates a new
// flow ID and copies input files into the app data directory so the imported
// flow keeps working after the package file is moved or deleted.
func ImportFlowPackage(appDir, src string) (OrchestrationConfig, error) {
	zr, err := zip.OpenReader(src)
	if err != nil {
		return OrchestrationConfig{}, fmt.Errorf(L("读取编排包失败：%w"), err)
	}
	defer zr.Close()

	var manifestFile *zip.File
	for _, f := range zr.File {
		if f.Name == flowPackageManifestName {
			manifestFile = f
			break
		}
	}
	if manifestFile == nil {
		return OrchestrationConfig{}, errors.New(L("不是有效的 Fletra 编排包：缺少 flow.json"))
	}
	if manifestFile.UncompressedSize64 > flowPackageMaxManifestLen {
		return OrchestrationConfig{}, errors.New(L("编排包描述文件过大"))
	}
	rc, err := manifestFile.Open()
	if err != nil {
		return OrchestrationConfig{}, err
	}
	var manifest flowPackageManifest
	dec := json.NewDecoder(io.LimitReader(rc, flowPackageMaxManifestLen))
	err = dec.Decode(&manifest)
	_ = rc.Close()
	if err != nil {
		return OrchestrationConfig{}, fmt.Errorf(L("读取编排包描述失败：%w"), err)
	}
	if (manifest.Format != flowPackageFormat && manifest.Format != legacyFlowPackageFormat) ||
		manifest.Version < 1 || manifest.Version > flowPackageVersion {
		return OrchestrationConfig{}, errors.New(L("编排包格式或版本不受支持"))
	}

	flow := manifest.Flow
	flow.ID = newOrchestrationID()
	flow.Name = strings.TrimSpace(flow.Name)
	if flow.Name == "" {
		flow.Name = L("导入的编排")
	}
	flow.Description = strings.TrimSpace(flow.Description)
	flow.ScriptType = normalizeFlowScriptType(flow.ScriptType)
	flow.RunAs = normalizeFlowRunAs(flow.RunAs)
	flow.RemoteDir = strings.TrimSpace(flow.RemoteDir)
	flow.ArtifactPaths = uniqueStrings(flow.ArtifactPaths)
	flow.Script = strings.TrimRight(flow.Script, "\n")
	now := time.Now()
	flow.CreatedAt = now
	flow.UpdatedAt = now

	inputRoot := filepath.Join(appDir, "flow-inputs", flow.ID)
	if err := os.MkdirAll(inputRoot, 0o700); err != nil {
		return OrchestrationConfig{}, err
	}
	fail := func(err error) (OrchestrationConfig, error) {
		_ = os.RemoveAll(inputRoot)
		return OrchestrationConfig{}, err
	}
	if err := extractPackageInputs(&zr.Reader, manifest.Inputs, inputRoot); err != nil {
		return fail(err)
	}
	flow.InputFiles = make([]string, 0, len(manifest.Inputs))
	for _, in := range manifest.Inputs {
		archivePath, err := packagePathSafe(in.ArchivePath)
		if err != nil {
			return fail(err)
		}
		flow.InputFiles = append(flow.InputFiles, filepath.Join(inputRoot, filepath.FromSlash(path.Base(archivePath))))
	}
	if len(flow.InputFiles) == 0 {
		_ = os.RemoveAll(inputRoot)
	}
	return flow, nil
}

var mygoDialogSaveFlow = func(opts mygo.SaveDialogOptions) (string, error) {
	return mygo.Dialog.Save(opts)
}

func (d *desk) exportCurrentFlow() {
	// Export the current editor state, including edits made since the last
	// explicit save.
	if !d.saveFlowDraft(true) {
		return
	}
	d.exportFlowByID(d.flowDraft.ID)
}

func (d *desk) exportFlowByID(id string) {
	o, ok := d.flowByID(id)
	if !ok {
		d.toastErr(L("编排包不存在"))
		return
	}
	go func() {
		defer d.recoverBackground("flow_transfer")
		out, err := mygoDialogSaveFlow(mygo.SaveDialogOptions{
			Parent:      d.win,
			Title:       L("导出编排包"),
			DefaultPath: flowPackageFileName(o),
			ButtonLabel: L("导出"),
			Filters: []mygo.FileFilter{
				{Name: L("Fletra 编排包"), Extensions: []string{"fletraflow", "mysshflow"}},
				{Name: L("ZIP 压缩包"), Extensions: []string{"zip"}},
			},
		})
		if err != nil {
			d.update(func() { d.toastErr(err.Error()) })
			return
		}
		if strings.TrimSpace(out) == "" {
			return
		}
		if err := ExportFlowPackage(d.app.Dir, o, out); err != nil {
			d.update(func() { d.toastErr(L("导出编排包失败：") + err.Error()) })
			return
		}
		d.update(func() { d.toast(L("编排包已导出到 ") + out) })
	}()
}

func (d *desk) importFlowPackage() {
	go func() {
		defer d.recoverBackground("flow_transfer")
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: d.win,
			Title:  L("导入编排包"),
			Filters: []mygo.FileFilter{
				{Name: L("Fletra 编排包"), Extensions: []string{"fletraflow", "mysshflow", "zip"}},
			},
		})
		if err != nil {
			d.update(func() { d.toastErr(err.Error()) })
			return
		}
		if len(paths) == 0 {
			return
		}
		flow, err := ImportFlowPackage(d.app.Dir, paths[0])
		if err != nil {
			d.update(func() { d.toastErr(L("导入编排包失败：") + err.Error()) })
			return
		}
		d.update(func() {
			if err := d.app.Store.UpsertOrchestration(flow); err != nil {
				d.toastErr(L("保存导入的编排包失败：") + err.Error())
				return
			}
			d.reloadFlows()
			d.openFlow(flow.ID)
			d.toast(L("已导入编排包「") + flow.Name + L("」，请到「任务」选择主机"))
		})
	}()
}
