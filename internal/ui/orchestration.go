package ui

import (
	"context"
	"crypto/rand"
	"fmt"
	"sort"
	"strings"
	"time"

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
