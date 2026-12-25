package ui

import (
	"fmt"
	"path/filepath"
	"time"

	"github.com/egoist/mygo"
)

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
	d.updateTaskRun(func() {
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
			d.updateToast(func() { d.toastErr(err.Error()) })
			return
		}
		if out != "" {
			d.updateToast(func() { d.toast(L("结果已保存到 ") + out) })
		}
	}()
}

// mygoDialogSaveCopy is a seam for tests: the real implementation asks for a
// destination and copies the file.
var mygoDialogSaveCopy = func(src, name string) (string, error) {
	return mygo.Dialog.SaveCopy(src, name)
}
