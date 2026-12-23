package ui

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/wuhen8/fletra/internal/flowpkg"

	"github.com/pkg/sftp"
	"github.com/wuhen8/fletra/internal/atomicfile"
)

func (d *desk) taskRunDir(runID string) string {
	return filepath.Join(d.app.Dir, "task-runs", runID)
}

func flowRemoteWorkDir(sc *sftp.Client, home, remoteDir, runID, hostFolder string) (string, error) {
	base := strings.TrimSpace(remoteDir)
	if base == "" {
		base = "/tmp/fletra-orchestrate"
	}
	if base == "~" {
		base = home
	} else if strings.HasPrefix(base, "~/") {
		base = path.Join(home, strings.TrimPrefix(base, "~/"))
	} else if !strings.HasPrefix(base, "/") {
		base = path.Join(home, base)
	}
	if strings.ContainsAny(base, "\r\n\x00") {
		return "", errors.New(L("远端工作目录包含非法字符"))
	}
	runDir := path.Join(base, runID)
	if hostFolder == "" {
		return runDir, nil
	}
	return path.Join(runDir, hostFolder), nil
}

func flowUploadPlan(inputs []string, work string) ([]uploadItem, error) {
	if len(inputs) == 0 {
		return nil, nil
	}
	return buildUploadPlan(inputs, work)
}

func uploadRemoteBytes(sc *sftp.Client, remote string, data []byte) error {
	if err := mkdirAll(sc, path.Dir(remote)); err != nil {
		return err
	}
	f, err := sc.Create(remote)
	if err != nil {
		return err
	}
	if _, err := f.Write(data); err != nil {
		_ = f.Close()
		return err
	}
	chmodErr := f.Chmod(0o600)
	closeErr := f.Close()
	if chmodErr != nil {
		return chmodErr
	}
	return closeErr
}

func flowRunCommand(kind, work, runID string, flow OrchestrationConfig, task TaskConfig, h HostSummary, scriptName string) string {
	kind = flowpkg.NormalizeScriptType(kind)
	env := strings.Join([]string{
		"FLETRA_WORKDIR=" + shellQuote(work),
		"FLETRA_RUN_ID=" + shellQuote(runID),
		"FLETRA_FLOW_ID=" + shellQuote(flow.ID),
		"FLETRA_FLOW_NAME=" + shellQuote(flow.Name),
		"FLETRA_TASK_ID=" + shellQuote(task.ID),
		"FLETRA_TASK_NAME=" + shellQuote(task.Name),
		"FLETRA_HOST_ID=" + shellQuote(h.ID),
		"FLETRA_HOST_NAME=" + shellQuote(h.Name),
		// Keep the pre-0.2 names available so existing orchestration
		// scripts keep working after the Fletra rename.
		"MYSSH_WORKDIR=" + shellQuote(work),
		"MYSSH_RUN_ID=" + shellQuote(runID),
		"MYSSH_FLOW_ID=" + shellQuote(flow.ID),
		"MYSSH_FLOW_NAME=" + shellQuote(flow.Name),
		"MYSSH_TASK_ID=" + shellQuote(task.ID),
		"MYSSH_TASK_NAME=" + shellQuote(task.Name),
		"MYSSH_HOST_ID=" + shellQuote(h.ID),
		"MYSSH_HOST_NAME=" + shellQuote(h.Name),
	}, " ")
	script := "./" + scriptName
	secret := "if [ -f ./_fletra_secrets.sh ]; then set -a; . ./_fletra_secrets.sh; set +a; fi; "
	if kind == FlowPython {
		return "cd " + shellQuote(work) + " && export " + env +
			" && " + secret + "if command -v python3 >/dev/null 2>&1; then python3 " + script +
			"; else python " + script + "; fi"
	}
	interp := scriptInterpreter(flow.Script)
	if interp == "" {
		interp = "sh"
	}
	return "cd " + shellQuote(work) + " && export " + env + " && " + secret + shellQuote(interp) + " " + script
}

// scriptInterpreter reads the interpreter named on a script's first line, the
// way the kernel does when a script is executed: "#!/bin/bash" runs bash and
// "#!/usr/bin/env bash" runs bash too. It returns "" when there is no shebang,
// and callers keep their previous default. Arguments on the shebang line are
// ignored, as only the interpreter itself matters here.
func scriptInterpreter(script string) string {
	line := script
	if i := strings.IndexAny(line, "\r\n"); i >= 0 {
		line = line[:i]
	}
	line = strings.TrimSpace(strings.TrimPrefix(line, "\ufeff"))
	if !strings.HasPrefix(line, "#!") {
		return ""
	}
	fields := strings.Fields(strings.TrimSpace(line[2:]))
	if len(fields) == 0 {
		return ""
	}
	if path.Base(fields[0]) == "env" {
		for _, f := range fields[1:] {
			// Skip env's own options and VAR=value assignments so
			// "#!/usr/bin/env -S bash -e" still finds bash.
			if strings.HasPrefix(f, "-") || strings.Contains(f, "=") {
				continue
			}
			return f
		}
		return ""
	}
	return fields[0]
}

func flowArtifactPath(home, work, raw string) (remote, localRel string, err error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", "", errors.New(L("结果路径为空"))
	}
	if raw == "~" {
		raw = home
	} else if strings.HasPrefix(raw, "~/") {
		raw = path.Join(home, strings.TrimPrefix(raw, "~/"))
	}
	if strings.ContainsAny(raw, "\r\n\x00") {
		return "", "", fmt.Errorf(L("结果路径包含非法字符：%s"), raw)
	}
	if raw == "/" {
		return "", "", errors.New(L("不能把整个根目录作为结果文件"))
	}
	remote = raw
	if !strings.HasPrefix(remote, "/") {
		remote = path.Join(work, remote)
		localRel = path.Clean(strings.ReplaceAll(raw, "\\", "/"))
		// The remote path is user-controlled, but the local result path must
		// stay inside the run directory. Reject relative traversal (`../`),
		// absolute paths and Windows volume names before joining them under
		// the local results tree.
		if localRel == "." || localRel == ".." || strings.HasPrefix(localRel, "../") ||
			path.IsAbs(localRel) || filepath.VolumeName(filepath.FromSlash(localRel)) != "" {
			return "", "", fmt.Errorf(L("结果路径不能跳出任务目录：%s"), raw)
		}
	} else {
		localRel = path.Join("root", strings.TrimPrefix(path.Clean(raw), "/"))
	}
	if localRel == "." || localRel == "" {
		return "", "", errors.New(L("不能把整个根目录作为结果文件"))
	}
	return remote, localRel, nil
}

// flowStageArtifact copies one result into a staging directory inside the
// remote work directory. It runs as root when the target is elevated so it
// can read root-owned results anywhere, but it only writes inside work. The
// caller later chowns work and downloads from this copy.
func flowStageArtifact(ctx context.Context, sc *sftp.Client, target *execTarget, work, remote string, index int) (string, error) {
	remote = path.Clean(remote)
	work = path.Clean(work)
	if remote == "/" {
		return "", errors.New(L("不能把整个根目录作为结果文件"))
	}
	if remote == work {
		return remote, nil
	}
	if strings.HasPrefix(remote, work+"/") && remote != work {
		// Already inside the work directory. No copy is needed, and copying
		// a path that contains the staging area could recurse.
		return remote, nil
	}
	// Refuse ancestors of the work directory: copying them into work would
	// include the staging directory itself and recurse.
	if strings.HasPrefix(work+"/", remote+"/") {
		return "", errors.New(L("结果路径不能是工作目录的上级目录"))
	}
	stagingBase := path.Join(work, "_fletra_results")
	if err := mkdirAll(sc, stagingBase); err != nil {
		return "", fmt.Errorf(L("创建结果暂存目录失败：%w"), err)
	}
	dest := path.Join(stagingBase, fmt.Sprintf("artifact-%d", index), path.Base(remote))
	if err := target.RunQuiet(ctx, "mkdir -p "+shellQuote(path.Dir(dest))+" && cp -a -- "+shellQuote(remote)+" "+shellQuote(dest)); err != nil {
		return "", fmt.Errorf(L("复制结果到工作目录失败：%w"), err)
	}
	return dest, nil
}

const flowArtifactStaging = "_fletra_results"

// downloadRemotePath downloads a file or a directory tree. Symlinks are
// skipped, and skip names a directory that must not be packaged when the
// work directory itself is a result path: the root staging copy would
// otherwise appear twice in the results.
func downloadRemotePath(ctx context.Context, sc *sftp.Client, remote, local, skip string) (int, error) {
	info, err := sc.Stat(remote)
	if err != nil {
		return 0, errors.New(L("远端路径不存在"))
	}
	if !info.IsDir() {
		if err := downloadTo(ctx, sc, remote, local); err != nil {
			return 0, err
		}
		return 1, nil
	}
	entries, err := sc.ReadDir(remote)
	if err != nil {
		return 0, err
	}
	n := 0
	for _, entry := range entries {
		name := entry.Name()
		// SFTP servers can return arbitrary entry names. A name containing a
		// separator or `..` must not be allowed to escape the local results
		// directory when it is joined below.
		if name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\\\x00") {
			continue
		}
		if entry.Mode()&os.ModeSymlink != 0 || (skip != "" && name == skip) {
			continue
		}
		count, err := downloadRemotePath(ctx, sc, path.Join(remote, name), filepath.Join(local, name), skip)
		if err != nil {
			return n, err
		}
		n += count
	}
	return n, nil
}

func (d *desk) packageTaskResults(runID string, task TaskConfig) (string, error) {
	root := d.taskRunDir(runID)
	results := filepath.Join(root, "results")
	var files []string
	if err := filepath.Walk(results, func(p string, info os.FileInfo, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return nil
			}
			return err
		}
		if info.Mode().IsRegular() {
			files = append(files, p)
		}
		return nil
	}); err != nil {
		return "", err
	}
	if len(files) == 0 {
		return "", errors.New(L("没有可收集的结果文件"))
	}
	if len(files) == 1 {
		// A script that already produced one archive or file is passed through
		// as-is; Fletra does not wrap it in a second ZIP.
		return files[0], nil
	}
	name := safeLogFileName(task.Name)
	if name == "execution.log" {
		name = "task"
	}
	zipPath := filepath.Join(root, fmt.Sprintf("%s-%s.zip", name, runID))
	if err := zipDirectory(results, zipPath); err != nil {
		return "", err
	}
	return zipPath, nil
}

func zipDirectory(src, dst string) error {
	root := filepath.Clean(src)
	// Build the archive through a sibling temporary file. A failed collection
	// must not leave a truncated ZIP that the user later downloads as the
	// result of a successful task.
	return atomicfile.WriteLocal(dst, 0o644, func(f *os.File) error {
		zw := zip.NewWriter(f)
		walkErr := filepath.WalkDir(root, func(p string, e os.DirEntry, err error) error {
			if err != nil {
				return err
			}
			if p == root {
				return nil
			}
			info, err := e.Info()
			if err != nil {
				return err
			}
			if info.IsDir() {
				return nil
			}
			rel, err := filepath.Rel(root, p)
			if err != nil {
				return err
			}
			hdr, err := zip.FileInfoHeader(info)
			if err != nil {
				return err
			}
			hdr.Name = filepath.ToSlash(rel)
			hdr.Method = zip.Deflate
			w, err := zw.CreateHeader(hdr)
			if err != nil {
				return err
			}
			srcFile, err := os.Open(p)
			if err != nil {
				return err
			}
			_, copyErr := io.Copy(w, srcFile)
			closeErr := srcFile.Close()
			if copyErr != nil {
				return copyErr
			}
			return closeErr
		})
		closeErr := zw.Close()
		if walkErr != nil {
			return walkErr
		}
		return closeErr
	})
}
