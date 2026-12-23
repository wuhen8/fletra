package ui

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/wuhen8/fletra/internal/ansitext"

	"github.com/wuhen8/fletra/internal/flowpkg"

	"github.com/pkg/sftp"
)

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
	if flowpkg.NormalizeScriptType(flow.ScriptType) == FlowPython {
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
		text := ansitext.Clean(data)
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
