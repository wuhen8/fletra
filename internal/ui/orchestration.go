package ui

import (
	"archive/zip"
	"context"
	"crypto/rand"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/pkg/sftp"
	"github.com/wuhen8/fletra/internal/atomicfile"
	"github.com/wuhen8/fletra/internal/hostproto"
)

type taskHostState struct {
	ID          string
	Status      string
	Phase       string
	Output      string
	StdErr      string
	ExitCode    int
	Err         string
	ArtifactErr string
	WorkDir     string
	Uploaded    int
	UploadTotal int
	Artifacts   int
	LogOpen     bool
	ExecStarted bool
	StartedAt   time.Time
	DurationMs  int64
}

func (d *desk) reloadFlows() {
	d.flows = d.app.Store.Orchestrations()
	sort.SliceStable(d.flows, func(i, j int) bool {
		return d.flows[i].UpdatedAt.After(d.flows[j].UpdatedAt)
	})
}

func (d *desk) flowByID(id string) (OrchestrationConfig, bool) {
	for _, o := range d.flows {
		if o.ID == id {
			return o, true
		}
	}
	return OrchestrationConfig{}, false
}

func (d *desk) taskTargets(t TaskConfig) []HostSummary {
	want := map[string]bool{}
	excluded := map[string]bool{}
	for _, id := range t.ExcludeHostIDs {
		excluded[id] = true
	}
	for _, id := range t.HostIDs {
		if !excluded[id] {
			want[id] = true
		}
	}
	for _, h := range d.hosts {
		if !hostproto.IsSSH(h.Protocol) || excluded[h.ID] {
			continue
		}
		if want[h.ID] {
			continue
		}
		if t.IncludeUngrouped && h.Group == "" {
			want[h.ID] = true
		}
		for _, g := range t.Groups {
			if h.Group == g {
				want[h.ID] = true
				break
			}
		}
	}
	out := make([]HostSummary, 0, len(want))
	for _, h := range d.hosts {
		if want[h.ID] && hostproto.IsSSH(h.Protocol) {
			out = append(out, h)
		}
	}
	return out
}

func (d *desk) taskTargetCount(t TaskConfig) int {
	return len(d.taskTargets(t))
}

func (d *desk) newFlow() {
	d.closeSelectPopups()
	d.section = "flows"
	d.screen = screenFlow
	d.currentFlow = ""
	d.flowDraft = OrchestrationConfig{
		ScriptType: FlowShell,
		RunAs:      ExecAsUser,
		Script:     defaultFlowScript(FlowShell),
		RemoteDir:  "/tmp/fletra-orchestrate",
	}
	d.flowArtifactText = ""
	d.flowScroll.Y = 0
	d.flowRightScroll.Y = 0
	d.invalidate()
}

func (d *desk) openFlow(id string) {
	d.closeSelectPopups()
	o, ok := d.flowByID(id)
	if !ok {
		return
	}
	d.section = "flows"
	d.screen = screenFlow
	d.currentFlow = id
	d.flowDraft = cloneOrchestration(o)
	if d.flowDraft.ScriptType == "" {
		d.flowDraft.ScriptType = FlowShell
	}
	if d.flowDraft.RunAs == "" {
		d.flowDraft.RunAs = ExecAsUser
	}
	d.flowArtifactText = joinPathLines(d.flowDraft.ArtifactPaths)
	d.flowScroll.Y = 0
	d.flowRightScroll.Y = 0
	d.invalidate()
}

func (d *desk) openFlows() {
	d.closeSelectPopups()
	defer d.bumpView()
	d.leftCollapsed = false
	d.section = "flows"
	if d.screen == screenFlow || d.flowDraft.ID != "" {
		d.screen = screenFlow
		d.bumpView()
		return
	}
	if len(d.flows) > 0 {
		d.openFlow(d.flows[0].ID)
		return
	}
	d.newFlow()
}

func (d *desk) resetTaskRun() {
	d.taskRunning = false
	d.taskStopping = false
	d.taskCancel = nil
	for _, cancel := range d.taskHostCancels {
		cancel()
	}
	d.taskHostCancels = map[string]context.CancelFunc{}
	d.taskHosts = map[string]*taskHostState{}
	d.taskOrder = nil
	d.taskDone = 0
	d.taskTotal = 0
	d.taskResult = ""
	d.taskRunID = ""
	d.taskStarted = time.Time{}
}

func defaultFlowScript(kind string) string {
	if kind == FlowPython {
		return `import os, socket, glob

print("host:", socket.gethostname())
print("workdir:", os.getcwd())
print("files:", [os.path.basename(p) for p in glob.glob("*")])
`
	}
	return `set -eu
echo "host: $(hostname)"
echo "workdir: $(pwd)"
echo "files:"
ls -la
`
}

func normalizeFlowScriptType(v string) string {
	if v == FlowPython {
		return FlowPython
	}
	return FlowShell
}

func normalizeFlowRunAs(v string) string {
	if v == ExecAsRoot {
		return ExecAsRoot
	}
	return ExecAsUser
}

func splitPathLines(v string) []string {
	lines := strings.Split(strings.ReplaceAll(v, "\r\n", "\n"), "\n")
	out := make([]string, 0, len(lines))
	for _, line := range lines {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		out = append(out, line)
	}
	return out
}

func joinPathLines(paths []string) string {
	return strings.Join(paths, "\n")
}

func (d *desk) saveFlowDraft(quiet bool) bool {
	o := &d.flowDraft
	o.Name = strings.TrimSpace(o.Name)
	o.Description = strings.TrimSpace(o.Description)
	o.ScriptType = normalizeFlowScriptType(o.ScriptType)
	o.RunAs = normalizeFlowRunAs(o.RunAs)
	o.RemoteDir = strings.TrimSpace(o.RemoteDir)
	o.Script = strings.TrimRight(o.Script, "\n")
	if o.Name == "" {
		d.toastErr(L("请先给编排起一个名称"))
		return false
	}
	if strings.TrimSpace(o.Script) == "" {
		d.toastErr(L("请填写要执行的脚本"))
		return false
	}
	now := time.Now()
	if o.ID == "" {
		o.ID = newOrchestrationID()
		o.CreatedAt = now
	}
	o.InputFiles = uniqueStrings(o.InputFiles)
	o.ArtifactPaths = uniqueStrings(splitPathLines(d.flowArtifactText))
	o.UpdatedAt = now
	if err := d.app.Store.UpsertOrchestration(*o); err != nil {
		d.toastErr(L("保存编排失败：") + err.Error())
		return false
	}
	d.currentFlow = o.ID
	d.reloadFlows()
	if !quiet {
		d.toast(L("编排包已保存，可在任务中引用"))
	}
	return true
}

func (d *desk) deleteFlow(id string) {
	if d.taskRunning {
		if running, ok := d.taskByID(d.currentTask); ok && running.FlowID == id {
			d.toastErr(L("引用了这个编排的任务正在运行，请先停止或等待完成"))
			return
		}
	}
	o, ok := d.flowByID(id)
	if !ok {
		return
	}
	used := len(d.flowTasks(id))
	message := L("只删除这个编排包；已经下载到本地的结果文件不会被删除。")
	if used > 0 {
		message = fmt.Sprintf(L("有 %d 个任务引用这个编排包。删除后任务仍保留，但需要重新选择编排包；已下载的结果文件不会被删除。"), used)
	}
	d.confirm = confirmState{
		Danger:  true,
		Open:    true,
		Title:   L("删除编排包「") + o.Name + "」？",
		Message: message,
		Action: func() {
			if err := d.app.Store.DeleteOrchestration(id); err != nil {
				d.toastErr(err.Error())
				return
			}
			if d.currentFlow == id {
				d.currentFlow = ""
				d.screen = screenFlow
				d.section = "flows"
				d.flowDraft = OrchestrationConfig{ScriptType: FlowShell, RunAs: ExecAsUser, Script: defaultFlowScript(FlowShell), RemoteDir: "/tmp/fletra-orchestrate"}
				d.flowArtifactText = ""
			}
			d.reloadFlows()
			d.reloadTasks()
			if d.taskDraft.FlowID == id {
				d.taskDraft.FlowID = ""
			}
			d.toast(L("编排包已删除"))
		},
	}
	d.invalidate()

}

func randomSuffix(n int) string {
	b := make([]byte, (n+1)/2)
	_, _ = rand.Read(b)
	hex := fmt.Sprintf("%x", b)
	if len(hex) > n {
		hex = hex[:n]
	}
	return hex
}

func taskConcurrency(n int) int {
	if n <= 0 {
		return 32
	}
	if n < 2 {
		return 2
	}
	if n > 128 {
		return 128
	}
	return n
}

func flowHostFolders(hosts []HostSummary) map[string]string {
	out := make(map[string]string, len(hosts))
	used := map[string]int{}
	for _, h := range hosts {
		// The address leads the folder: display names repeat ("web", "db"),
		// the address is what actually tells two hosts apart. The name stays
		// behind it so the folder is still readable.
		name := safeLogFileName(h.Name)
		if name == "" || name == "execution.log" {
			name = "host"
		}
		base := name
		if addr := safeLogFileName(strings.TrimSpace(h.Address)); addr != "" && addr != "execution.log" {
			base = addr + "-" + name
		}
		// Two hosts can still be saved with the same address and name (for
		// example one behind another port); keep the suffix as a last resort.
		for used[base] > 0 {
			used[base]++
			base = fmt.Sprintf("%s-%d", base, used[base])
		}
		used[base]++
		out[h.ID] = base
	}
	return out
}

func (d *desk) taskDoneOne() {
	if d.taskDone < d.taskTotal {
		d.taskDone++
	}
}

func taskHostFailed(bs *taskHostState) bool {
	if bs == nil {
		return false
	}
	if bs.Status == "error" {
		return true
	}
	if bs.Status == "done" {
		return bs.ExitCode != 0 || bs.ArtifactErr != ""
	}
	return false
}

func taskHostActive(bs *taskHostState) bool {
	if bs == nil {
		return false
	}
	switch bs.Status {
	case "uploading", "running", "collecting":
		return true
	default:
		return false
	}
}

func (d *desk) taskFailedHostIDs() []string {
	out := make([]string, 0)
	for _, id := range d.taskOrder {
		if taskHostFailed(d.taskHosts[id]) {
			out = append(out, id)
		}
	}
	return out
}

func (d *desk) runTaskOnHost(ctx context.Context, runID string, flow OrchestrationConfig, task TaskConfig, h HostSummary, folder, as string) error {
	state := d.taskHosts[h.ID]
	start := time.Now()
	update := func(fn func(*taskHostState)) {
		d.updateTaskRun(func() { fn(state) })
	}
	fail := func(err error) error {
		status := "error"
		phase := L("失败")
		message := err.Error()
		if ctx.Err() != nil {
			status = "stopped"
			phase = L("已停止")
			message = L("已取消")
		}
		update(func(s *taskHostState) {
			s.Status = status
			s.Phase = phase
			s.Err = message
			s.DurationMs = time.Since(start).Milliseconds()
			d.taskDoneOne()
			d.logTaskHost(flow, task, runID, h, s, start, as)
		})
		return err
	}
	update(func(s *taskHostState) {
		s.Status = "uploading"
		s.Phase = L("连接主机")
		s.StartedAt = start
	})

	target, cleanup, err := d.app.ExecClientOnce(withAutoTrustHostKey(ctx), h.ID, as)
	if err != nil {
		return fail(err)
	}
	defer cleanup()
	sc, err := sftp.NewClient(target.Client)
	if err != nil {
		return fail(fmt.Errorf(L("建立 SFTP 失败：%w"), err))
	}
	defer sc.Close()
	home, err := sc.RealPath(".")
	if err != nil {
		home = "/"
	}
	work, err := flowRemoteWorkDir(sc, home, flow.RemoteDir, runID, folder)
	if err != nil {
		return fail(err)
	}
	// Best-effort cleanup: the remote flow directory is temporary. A retry
	// re-uploads the script and inputs into the same per-host folder, so it
	// can be removed on success, failure, or cancellation.
	defer func() { _ = removeAll(sc, work) }()
	update(func(s *taskHostState) {
		s.Phase = L("创建工作目录")
		s.WorkDir = work
	})
	// A retry may be reusing this run directory; start each attempt clean.
	if _, err := sc.Stat(work); err == nil {
		if err := removeAll(sc, work); err != nil {
			return fail(err)
		}
	}
	if err := mkdirAll(sc, work); err != nil {
		return fail(err)
	}
	// Inputs and the temporary secret file live here. SFTP creates files with
	// the server default mode, so the directory itself must keep other local
	// users out; it is still empty at this point.
	if err := sc.Chmod(work, 0o700); err != nil {
		return fail(fmt.Errorf(L("设置工作目录权限失败：%w"), err))
	}

	plan, err := flowUploadPlan(flow.InputFiles, work)
	if err != nil {
		return fail(err)
	}
	update(func(s *taskHostState) {
		s.Status = "uploading"
		s.Phase = L("上传输入文件")
		s.UploadTotal = len(plan)
	})
	for i, item := range plan {
		if err := ctx.Err(); err != nil {
			return fail(errors.New(L("已取消")))
		}
		if err := copyLocalToRemote(ctx, sc, item.Local, item.Remote, nil); err != nil {
			return fail(fmt.Errorf(L("上传 %s 失败：%w"), filepath.Base(item.Local), err))
		}
		idx := i + 1
		update(func(s *taskHostState) { s.Uploaded = idx })
	}

	scriptName := "_fletra_orchestrate.sh"
	if normalizeFlowScriptType(flow.ScriptType) == FlowPython {
		scriptName = "_fletra_orchestrate.py"
	}
	remoteScript := path.Join(work, scriptName)
	if err := uploadRemoteBytes(sc, remoteScript, []byte(flow.Script)); err != nil {
		return fail(fmt.Errorf(L("写入脚本失败：%w"), err))
	}
	secretName := "_fletra_secrets.sh"
	secretPath := path.Join(work, secretName)
	secretEnv := d.app.FlowSecretEnvironment(flow.Script)
	if len(secretEnv) > 0 {
		if err := uploadRemoteBytes(sc, secretPath, []byte(flowSecretFileContent(secretEnv))); err != nil {
			return fail(fmt.Errorf(L("写入加密变量文件失败：%w"), err))
		}
	}

	update(func(s *taskHostState) {
		s.Status = "running"
		s.Phase = L("执行脚本")
	})
	command := flowRunCommand(flow.ScriptType, work, runID, flow, task, h, scriptName)
	code, runErr := target.Run(ctx, command, func(kind string, data []byte) {
		text := cleanTerminal(data)
		update(func(s *taskHostState) {
			if kind == "stdout" {
				s.Output = appendLimited(s.Output, text, 240<<10)
			} else {
				s.StdErr = appendLimited(s.StdErr, text, 120<<10)
			}
		})
	}, start, func() {
		update(func(s *taskHostState) { s.ExecStarted = true })
	})
	if len(secretEnv) > 0 {
		// Remove the temporary environment file before collecting results so
		// it can never be packaged, even when the artifact path is ".".
		_ = sc.Remove(secretPath)
	}
	if runErr != nil {
		return fail(runErr)
	}
	update(func(s *taskHostState) {
		s.ExitCode = code
		s.Status = "collecting"
		s.Phase = L("收集结果文件")
	})

	localResult := filepath.Join(d.taskRunDir(runID), "results", folder)
	// Retrying a host reuses the run directory; remove only that host's
	// previous results so a failed retry cannot leave stale files behind.
	_ = os.RemoveAll(localResult)
	if len(flow.ArtifactPaths) > 0 {
		_ = os.MkdirAll(localResult, 0o755)
	}

	artifacts := 0
	var artifactErrs []string
	type artifactJob struct {
		raw    string
		remote string
		staged string
		local  string
		index  int
	}
	jobs := make([]artifactJob, 0, len(flow.ArtifactPaths))
	for _, raw := range flow.ArtifactPaths {
		if err := ctx.Err(); err != nil {
			return fail(errors.New(L("已取消")))
		}
		raw = strings.TrimSpace(raw)
		if raw == "" {
			continue
		}
		remote, localRel, err := flowArtifactPath(home, work, raw)
		if err != nil {
			artifactErrs = append(artifactErrs, err.Error())
			continue
		}
		if target.Elevated {
			// root 脚本的结果可能落在工作目录外，而且属于 root。绝不改动
			// 工作目录外路径的权限；改为用 root 复制一份到工作目录内的
			// staging，随后只 chown 工作目录，再由普通用户 SFTP 下载副本。
			staged, err := flowStageArtifact(ctx, sc, target, work, remote, len(jobs)+1)
			if err != nil {
				artifactErrs = append(artifactErrs, fmt.Sprintf("%s：%v", raw, err))
				continue
			}
			jobs = append(jobs, artifactJob{raw: raw, remote: remote, staged: staged, local: filepath.Join(localResult, localRel), index: len(jobs) + 1})
			continue
		}
		jobs = append(jobs, artifactJob{raw: raw, remote: remote, local: filepath.Join(localResult, localRel)})
	}
	if target.Elevated {
		if err := target.ChownWork(ctx, target.LoginUser, work); err != nil {
			artifactErrs = append(artifactErrs, L("交还工作目录权限失败：")+err.Error())
		}
	}
	for _, job := range jobs {
		if err := ctx.Err(); err != nil {
			return fail(errors.New(L("已取消")))
		}
		remote := job.remote
		if job.staged != "" {
			remote = job.staged
		}
		n, err := downloadRemotePath(ctx, sc, remote, job.local, flowArtifactStaging)
		if err != nil {
			artifactErrs = append(artifactErrs, fmt.Sprintf("%s：%v", job.raw, err))
			continue
		}
		if n == 0 {
			artifactErrs = append(artifactErrs, fmt.Sprintf(L("%s：路径下没有文件"), job.raw))
			continue
		}
		artifacts += n
	}

	duration := time.Since(start).Milliseconds()
	update(func(s *taskHostState) {
		s.ExitCode = code
		s.Status = "done"
		s.Phase = L("完成")
		s.DurationMs = duration
		s.Artifacts = artifacts
		if len(artifactErrs) > 0 {
			s.ArtifactErr = strings.Join(artifactErrs, "；")
		}
		d.taskDoneOne()
		d.logTaskHost(flow, task, runID, h, s, start, as)
	})
	if code != 0 {
		return fmt.Errorf(L("退出码 %d"), code)
	}
	return nil
}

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
	kind = normalizeFlowScriptType(kind)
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

func (d *desk) finishTaskRun(task TaskConfig, zipErr error, runErrs []string) string {
	ok, failed, stopped := 0, 0, 0
	for _, id := range d.taskOrder {
		s := d.taskHosts[id]
		if s == nil {
			continue
		}
		switch s.Status {
		case "done":
			if s.ExitCode == 0 && s.ArtifactErr == "" {
				ok++
			} else {
				failed++
			}
		case "stopped":
			stopped++
		case "waiting":
			if d.taskStopping {
				stopped++
			} else {
				failed++
			}
		default:
			failed++
		}
	}
	if zipErr != nil {
		d.toastErr(L("生成结果物失败：") + zipErr.Error())
	}
	if stopped > 0 {
		d.toast(fmt.Sprintf(L("任务已停止：%d 台完成，%d 台未完成"), ok, stopped))
		return "stopped"
	}
	if zipErr != nil {
		return "partial"
	}
	if len(runErrs) > 0 || failed > 0 {
		d.toast(fmt.Sprintf(L("任务结束：%d 台成功，%d 台失败"), ok, failed))
		return "partial"
	}
	d.toast(fmt.Sprintf(L("任务完成：%d 台主机全部成功"), ok))
	return "success"
}

func (d *desk) stopTaskHost(id string) {
	if !d.taskRunning {
		return
	}
	s := d.taskHosts[id]
	if !taskHostActive(s) {
		return
	}
	cancel := d.taskHostCancels[id]
	if cancel == nil {
		return
	}
	cancel()
	d.update(func() {
		if taskHostActive(s) {
			s.Status = "stopping"
			s.Phase = L("停止中")
		}
	})
}

func (d *desk) stopTaskRun() {
	if d.taskCancel != nil {
		d.taskCancel()
		d.taskCancel = nil
	}
	d.taskStopping = true
	for _, id := range d.taskOrder {
		s := d.taskHosts[id]
		if s == nil {
			continue
		}
		switch s.Status {
		case "waiting", "uploading", "running", "collecting":
			s.Status = "stopped"
			s.Phase = L("已停止")
		}
	}
	d.toast(L("已停止任务"))
}

func (d *desk) logTaskHost(flow OrchestrationConfig, task TaskConfig, runID string, h HostSummary, s *taskHostState, start time.Time, as string) {
	entry := ExecLogEntry{
		ID:          nextExecLogID(),
		RunID:       runID,
		Kind:        "task",
		FlowID:      flow.ID,
		FlowName:    flow.Name,
		TaskID:      task.ID,
		TaskName:    task.Name,
		RunAs:       as,
		HostID:      h.ID,
		HostName:    h.Name,
		Group:       h.Group,
		HostIP:      h.Address,
		Port:        h.Port,
		Address:     h.Address,
		Username:    execLogUsername(h, as),
		Command:     fmt.Sprintf(L("任务「%s」· 编排「%s」· %s"), task.Name, flow.Name, s.WorkDir),
		Stdout:      d.app.RedactSecrets(s.Output),
		Stderr:      d.app.RedactSecrets(s.StdErr),
		ExitCode:    s.ExitCode,
		Status:      s.Status,
		ExecStarted: s.ExecStarted,
		Error:       d.app.RedactSecrets(s.Err),
		ArtifactErr: d.app.RedactSecrets(s.ArtifactErr),
		StartedAt:   start,
		DurationMs:  s.DurationMs,
	}
	// Success here means the script was actually started on the host. A
	// nonzero script exit, stderr output or missing result artifact stays in
	// the success log because the connection and execution path worked.
	success := s.ExecStarted
	if err := d.app.AppendTaskLog(entry, success); err != nil {
		d.toastErr(L("保存任务日志失败：") + err.Error())
	}
}

func (d *desk) saveTaskResultAs() {
	result := d.taskResult
	if result == "" {
		return
	}
	go func() {
		defer d.recoverBackground("orchestration")
		name := filepath.Base(result)
		out, err := mygoDialogSaveCopy(result, name)
		if err != nil {
			d.update(func() { d.toastErr(err.Error()) })
			return
		}
		if out != "" {
			d.update(func() { d.toast(L("结果已保存到 ") + out) })
		}
	}()
}

// mygoDialogSaveCopy is a seam for tests: the real implementation asks for a
// destination and copies the file.
var mygoDialogSaveCopy = func(src, name string) (string, error) {
	return mygo.Dialog.SaveCopy(src, name)
}
