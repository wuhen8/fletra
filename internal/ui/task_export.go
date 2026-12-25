package ui

import (
	"bytes"
	"encoding/csv"
	"os"
	"strconv"

	"github.com/egoist/mygo"
)

func taskHostResultStatus(bs *taskHostState) string {
	if taskHostFailed(bs) {
		return L("失败")
	}
	if bs == nil {
		return ""
	}
	switch bs.Status {
	case "done":
		return L("成功")
	case "stopped":
		return L("已停止")
	case "stopping":
		return L("停止中")
	case "waiting":
		return L("等待")
	case "uploading":
		return L("上传中")
	case "running":
		return L("执行中")
	case "collecting":
		return L("收集结果")
	case "error":
		return L("失败")
	default:
		return bs.Status
	}
}

func taskHostDisplayPhase(bs *taskHostState) string {
	if taskHostFailed(bs) {
		return L("失败")
	}
	return taskHostPhase(bs)
}

func (d *desk) taskResultsCSV(task TaskConfig, flow OrchestrationConfig) ([]byte, error) {
	var buf bytes.Buffer
	buf.WriteString("\ufeff")
	w := csv.NewWriter(&buf)
	headers := []string{
		L("任务"), L("编排包"), L("运行 ID"), L("主机"), L("地址"), L("分组"),
		L("状态"), L("阶段"), L("退出码"), L("耗时(毫秒)"), L("开始时间"),
		L("结果文件数"), L("错误"), L("结果收集错误"), L("标准输出"), L("错误输出"),
	}
	if err := w.Write(headers); err != nil {
		return nil, err
	}
	for _, id := range d.taskOrder {
		bs := d.taskHosts[id]
		if bs == nil {
			continue
		}
		h, _ := d.host(id)
		started := ""
		if !bs.StartedAt.IsZero() {
			started = bs.StartedAt.Format("2006-01-02 15:04:05")
		}
		row := []string{
			task.Name,
			flow.Name,
			d.taskRunID,
			h.Name,
			h.Address,
			h.Group,
			taskHostResultStatus(bs),
			taskHostDisplayPhase(bs),
			strconv.Itoa(bs.ExitCode),
			strconv.FormatInt(bs.DurationMs, 10),
			started,
			strconv.Itoa(bs.Artifacts),
			d.app.RedactSecrets(bs.Err),
			d.app.RedactSecrets(bs.ArtifactErr),
			d.app.RedactSecrets(bs.Output),
			d.app.RedactSecrets(bs.StdErr),
		}
		if err := w.Write(row); err != nil {
			return nil, err
		}
	}
	w.Flush()
	if err := w.Error(); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func taskCSVFileName(taskName, runID string) string {
	base := safeLogFileName(taskName)
	if base == "" || base == "execution.log" {
		base = "task"
	}
	if runID == "" {
		return base + ".csv"
	}
	return base + "-" + runID + ".csv"
}

// mygoDialogSaveTaskCSV is a seam for tests: the real implementation asks for
// a destination and returns the chosen path.
var mygoDialogSaveTaskCSV = func(opts mygo.SaveDialogOptions) (string, error) {
	return mygo.Dialog.Save(opts)
}

func (d *desk) exportTaskResultsCSV() {
	if d.taskRunning || len(d.taskOrder) == 0 {
		return
	}
	task := cloneTask(d.taskDraft)
	flow, _ := d.taskFlow(task)
	data, err := d.taskResultsCSV(task, flow)
	if err != nil {
		d.toastErr(L("生成执行结果 CSV 失败：") + err.Error())
		return
	}
	name := taskCSVFileName(task.Name, d.taskRunID)
	go func() {
		defer d.recoverBackground("task_export")
		savePath, err := mygoDialogSaveTaskCSV(mygo.SaveDialogOptions{
			Parent:      d.win,
			Title:       L("导出执行结果"),
			DefaultPath: name,
		})
		if err != nil {
			d.updateToast(func() { d.toastErr(err.Error()) })
			return
		}
		if savePath == "" {
			return
		}
		if err := os.WriteFile(savePath, data, 0o600); err != nil {
			d.updateToast(func() { d.toastErr(L("写入 CSV 失败：") + err.Error()) })
			return
		}
		if err := os.Chmod(savePath, 0o600); err != nil {
			d.updateToast(func() { d.toastErr(L("写入 CSV 失败：") + err.Error()) })
			return
		}
		d.updateToast(func() {
			d.toast(L("执行结果已导出到 ") + savePath)
		})
	}()
}
