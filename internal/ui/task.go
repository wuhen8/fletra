package ui

import (
	"context"
	"fmt"
	"os"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/wuhen8/fletra/internal/flowpkg"
	"github.com/wuhen8/fletra/internal/hostproto"
)

func (d *desk) reloadTasks() {
	d.tasks = d.app.Store.Tasks()
	sort.SliceStable(d.tasks, func(i, j int) bool {
		return d.tasks[i].UpdatedAt.After(d.tasks[j].UpdatedAt)
	})
}

func (d *desk) taskByID(id string) (TaskConfig, bool) {
	for _, t := range d.tasks {
		if t.ID == id {
			return t, true
		}
	}
	return TaskConfig{}, false
}

func (d *desk) flowTasks(flowID string) []TaskConfig {
	out := make([]TaskConfig, 0)
	for _, t := range d.tasks {
		if t.FlowID == flowID {
			out = append(out, t)
		}
	}
	return out
}

func (d *desk) taskFlow(t TaskConfig) (OrchestrationConfig, bool) {
	return d.flowByID(t.FlowID)
}

func (d *desk) defaultTaskName(flow OrchestrationConfig) string {
	base := strings.TrimSpace(flow.Name)
	if base == "" {
		base = L("未命名任务")
	}
	used := map[string]bool{}
	for _, t := range d.tasks {
		used[t.Name] = true
	}
	if !used[base] {
		return base
	}
	for n := 2; ; n++ {
		name := fmt.Sprintf("%s %d", base, n)
		if !used[name] {
			return name
		}
	}
}

func (d *desk) newTaskForFlow(flowID string) {
	if d.taskRunning {
		d.toastErr(L("任务正在运行，请先停止或等待完成"))
		return
	}
	flow, ok := d.flowByID(flowID)
	if !ok {
		d.toastErr(L("请先选择要引用的编排包"))
		return
	}
	d.section = "tasks"
	d.currentTask = ""
	d.taskDraft = TaskConfig{
		Name:        d.defaultTaskName(flow),
		FlowID:      flow.ID,
		Concurrency: 32,
	}
	d.taskScroll.Y = 0
	d.taskRightScroll.Y = 0
	d.resetTaskRun()
	if d.useToolWindows() {
		d.bottomPanel = ""
		d.showToolWindow(toolTask)
		d.bumpToolWindow(toolTask)
		return
	}
	d.screen = screenTask
	d.invalidate()
}

func (d *desk) newTask() {
	if d.taskRunning {
		d.toastErr(L("任务正在运行，请先停止或等待完成"))
		return
	}
	if len(d.flows) == 0 {
		d.toastErr(L("请先在「编排」中创建一个编排包"))
		d.openFlows()
		return
	}
	d.newTaskForFlow(d.flows[0].ID)
}

func (d *desk) newTaskForGroup(group string) {
	if len(d.flows) == 0 {
		d.toastErr(L("请先在「编排」中创建一个编排包"))
		d.openFlows()
		return
	}
	flowID := d.flows[0].ID
	if _, ok := d.flowByID(d.currentFlow); ok {
		flowID = d.currentFlow
	}
	flow, _ := d.flowByID(flowID)
	d.newTaskForFlow(flowID)
	d.taskDraft.Groups = []string{group}
	if d.taskDraft.Name == flow.Name {
		d.taskDraft.Name = groupDisplayName(group) + " · " + flow.Name
	}
}

func (d *desk) openTask(id string) {
	d.closeSelectPopups()
	if d.taskRunning && id != d.currentTask {
		d.toastErr(L("任务正在运行，请先停止或等待完成"))
		return
	}
	t, ok := d.taskByID(id)
	if !ok {
		return
	}
	d.section = "tasks"
	d.currentTask = id
	d.taskDraft = cloneTask(t)
	d.taskDraft.Concurrency = taskConcurrency(d.taskDraft.Concurrency)
	d.taskScroll.Y = 0
	d.taskRightScroll.Y = 0
	if !d.taskRunning {
		d.resetTaskRun()
		if t.LastResult != "" {
			d.taskResult = t.LastResult
		}
	}
	if d.useToolWindows() {
		d.bottomPanel = ""
		d.showToolWindow(toolTask)
		d.bumpToolWindow(toolTask)
		return
	}
	d.screen = screenTask
}

func (d *desk) openTasks() {
	d.closeSelectPopups()
	d.section = "tasks"
	if d.useToolWindows() {
		d.toggleBottomPanel(bottomPanelTasks)
		d.invalidate()
		return
	}
	if d.taskRunning {
		d.screen = screenTask
		return
	}
	if d.screen == screenTask && d.taskDraft.ID != "" {
		return
	}
	if len(d.tasks) > 0 {
		d.openTask(d.tasks[0].ID)
		return
	}
	if len(d.flows) > 0 {
		d.newTaskForFlow(d.flows[0].ID)
		return
	}
	d.screen = screenTask
	d.currentTask = ""
	d.taskDraft = TaskConfig{}
	d.resetTaskRun()
}

func (d *desk) saveTaskDraft(quiet bool) bool {
	t := &d.taskDraft
	t.Name = strings.TrimSpace(t.Name)
	t.Description = strings.TrimSpace(t.Description)
	t.FlowID = strings.TrimSpace(t.FlowID)
	t.Concurrency = taskConcurrency(t.Concurrency)
	d.normalizeTaskDraftTargets()
	if t.Name == "" {
		d.toastErr(L("请先给任务起一个名称"))
		return false
	}
	if _, ok := d.flowByID(t.FlowID); !ok {
		d.toastErr(L("请选择一个存在的编排包"))
		return false
	}
	if len(d.taskTargets(*t)) == 0 {
		d.toastErr(L("请至少选择一台主机，或选择一个包含主机的分组"))
		return false
	}
	old, existed := d.taskByID(t.ID)
	if existed && old.FlowID != t.FlowID {
		// A result downloaded under the old script package no longer
		// represents this task after switching packages.
		t.LastResult = ""
		t.LastStatus = ""
		t.LastRunAt = time.Time{}
	}
	now := time.Now()
	if t.ID == "" {
		t.ID = newTaskID()
		t.CreatedAt = now
	}
	t.UpdatedAt = now
	if err := d.app.Store.UpsertTask(*t); err != nil {
		d.toastErr(L("保存任务失败：") + err.Error())
		return false
	}
	d.currentTask = t.ID
	d.reloadTasks()
	if d.useToolWindows() {
		d.bumpToolWindow(toolTask)
	}
	if !quiet {
		d.toast(L("任务已保存，可以重复运行"))
	}
	return true
}

// normalizeTaskDraftTargets keeps the explicit host list and the group
// exclusions mutually exclusive, and drops exclusions for hosts no longer
// covered by a selected group.
func (d *desk) normalizeTaskDraftTargets() {
	t := &d.taskDraft
	t.Groups = uniqueStrings(t.Groups)
	t.HostIDs = uniqueNonEmptyIDs(t.HostIDs)
	t.ExcludeHostIDs = uniqueNonEmptyIDs(t.ExcludeHostIDs)
	if len(t.ExcludeHostIDs) == 0 {
		t.ExcludeHostIDs = nil
		return
	}
	covered := map[string]bool{}
	for _, h := range d.hosts {
		if taskHostCovered(*t, h) {
			covered[h.ID] = true
		}
	}
	excluded := map[string]bool{}
	kept := make([]string, 0, len(t.ExcludeHostIDs))
	for _, id := range t.ExcludeHostIDs {
		if covered[id] && !excluded[id] {
			excluded[id] = true
			kept = append(kept, id)
		}
	}
	if len(kept) == 0 {
		kept = nil
	}
	t.ExcludeHostIDs = kept
	if len(excluded) > 0 {
		picked := make([]string, 0, len(t.HostIDs))
		for _, id := range t.HostIDs {
			if !excluded[id] {
				picked = append(picked, id)
			}
		}
		t.HostIDs = picked
	}
}

func (d *desk) deleteTask(id string) {
	if d.taskRunning && d.currentTask == id {
		d.toastErr(L("任务正在运行，请先停止或等待完成"))
		return
	}
	t, ok := d.taskByID(id)
	if !ok {
		return
	}
	d.confirm = confirmState{
		Danger:  true,
		Open:    true,
		Title:   L("删除任务「") + t.Name + "」？",
		Message: L("只删除任务和它的主机选择，编排包与已下载的结果文件都会保留。"),
		Action: func() {
			if err := d.app.Store.DeleteTask(id); err != nil {
				d.toastErr(err.Error())
				return
			}
			if d.currentTask == id {
				d.currentTask = ""
				d.taskDraft = TaskConfig{}
				d.screen = screenTask
				d.section = "tasks"
			}
			d.reloadTasks()
			d.toast(L("任务已删除"))
		},
	}
	d.invalidateModals()

}

func taskLastRunText(t TaskConfig) string {
	if t.LastRunAt.IsZero() {
		return L("尚未运行")
	}
	switch t.LastStatus {
	case "success":
		return L("上次成功 · ") + formatWhen(t.LastRunAt)
	case "partial":
		return L("上次部分失败 · ") + formatWhen(t.LastRunAt)
	case "stopped":
		return L("上次已停止 · ") + formatWhen(t.LastRunAt)
	default:
		return L("上次 ") + formatWhen(t.LastRunAt)
	}
}

// taskRunState returns the stable key and visible label for a task's current
// run state. The current task can be running while saved tasks keep showing
// their previous result in the sidebar.
func (d *desk) taskRunState(task TaskConfig) (key, label string) {
	if d.taskRunning && task.ID != "" && task.ID == d.currentTask {
		if d.taskStopping {
			return "stopping", L("停止中")
		}
		if d.taskTotal > 0 {
			return "running", fmt.Sprintf(L("运行中 · %d/%d"), d.taskDone, d.taskTotal)
		}
		return "running", L("运行中")
	}
	switch task.LastStatus {
	case "success":
		return "success", L("成功")
	case "partial", "error":
		return "partial", L("部分失败")
	case "stopped":
		return "stopped", L("已停止")
	}
	if !task.LastRunAt.IsZero() {
		return "ran", L("已运行")
	}
	return "idle", L("未运行")
}

func (d *desk) prepareTaskRun() (TaskConfig, OrchestrationConfig, []HostSummary, bool) {
	if !d.saveTaskDraft(true) {
		return TaskConfig{}, OrchestrationConfig{}, nil, false
	}
	task := cloneTask(d.taskDraft)
	flow, ok := d.taskFlow(task)
	if !ok {
		d.toastErr(L("任务引用的编排包不存在，请重新选择"))
		return TaskConfig{}, OrchestrationConfig{}, nil, false
	}
	flow = cloneOrchestration(flow)
	hosts := d.taskTargets(task)
	if len(hosts) == 0 {
		d.toastErr(L("请至少选择一台主机，或选择一个包含主机的分组"))
		return TaskConfig{}, OrchestrationConfig{}, nil, false
	}
	if strings.TrimSpace(flow.Script) == "" {
		d.toastErr(L("编排包没有脚本，请先补全"))
		return TaskConfig{}, OrchestrationConfig{}, nil, false
	}
	for _, p := range flow.InputFiles {
		if _, err := os.Stat(p); err != nil {
			d.toastErr(L("输入文件不存在：") + p)
			return TaskConfig{}, OrchestrationConfig{}, nil, false
		}
	}
	if strings.ContainsAny(strings.TrimSpace(flow.RemoteDir), "\r\n\x00") {
		d.toastErr(L("远端工作目录包含非法字符"))
		return TaskConfig{}, OrchestrationConfig{}, nil, false
	}
	return task, flow, hosts, true
}

func (d *desk) taskOrderHosts() []HostSummary {
	out := make([]HostSummary, 0, len(d.taskOrder))
	for _, id := range d.taskOrder {
		if h, ok := d.host(id); ok {
			out = append(out, h)
		}
	}
	return out
}

type taskHostRun struct {
	host   HostSummary
	ctx    context.Context
	cancel context.CancelFunc
}

func (d *desk) beginTaskRun(task TaskConfig, flow OrchestrationConfig, hosts []HostSummary) {
	d.taskRunning = true
	d.taskStopping = false
	d.taskStarted = time.Now()
	// A task used to be killed after a fixed 30 minutes, which cut off
	// long batch jobs with no way to change it. The cap is now per task
	// and 0 means unlimited; each host can still be stopped by hand.
	var ctx context.Context
	var cancel context.CancelFunc
	if task.TimeoutMinutes > 0 {
		ctx, cancel = context.WithTimeout(context.Background(), time.Duration(task.TimeoutMinutes)*time.Minute)
	} else {
		ctx, cancel = context.WithCancel(context.Background())
	}
	d.taskCancel = cancel
	d.taskDoneCh = make(chan struct{})
	done := d.taskDoneCh
	as := flowpkg.NormalizeRunAs(flow.RunAs)
	runID := d.taskRunID
	folders := flowHostFolders(d.taskOrderHosts())

	d.taskHostCancels = make(map[string]context.CancelFunc, len(hosts))
	runs := make([]taskHostRun, 0, len(hosts))
	for _, h := range hosts {
		hostCtx, hostCancel := context.WithCancel(ctx)
		d.taskHostCancels[h.ID] = hostCancel
		runs = append(runs, taskHostRun{host: h, ctx: hostCtx, cancel: hostCancel})
	}

	go func() {
		defer d.recoverBackground("task")
		sem := make(chan struct{}, taskConcurrency(task.Concurrency))
		var wg sync.WaitGroup
		var mu sync.Mutex
		var runErrs []string

		for _, run := range runs {
			run := run
			wg.Add(1)
			go func() {
				defer d.recoverBackground("task")
				defer wg.Done()
				select {
				case sem <- struct{}{}:
				case <-run.ctx.Done():
					return
				}
				defer func() { <-sem }()
				err := d.runTaskOnHost(run.ctx, runID, flow, task, run.host, folders[run.host.ID], as)
				if err != nil {
					mu.Lock()
					runErrs = append(runErrs, run.host.Name+"："+err.Error())
					mu.Unlock()
				}
			}()
		}
		wg.Wait()
		for _, run := range runs {
			run.cancel()
		}

		var zipPath string
		var zipErr error
		if ctx.Err() == nil && len(flow.ArtifactPaths) > 0 {
			zipPath, zipErr = d.packageTaskResults(runID, task)
		}
		d.update(func() {
			defer close(done)
			d.taskRunning = false
			d.taskStopping = false
			if d.taskCancel != nil {
				d.taskCancel()
			}
			d.taskCancel = nil
			if zipErr == nil && zipPath != "" {
				d.taskResult = zipPath
			}
			status := d.finishTaskRun(task, zipErr, runErrs)
			task.LastRunAt = time.Now()
			task.LastStatus = status
			task.LastResult = d.taskResult
			if task.ID != "" {
				_ = d.app.Store.UpsertTask(task)
				d.reloadTasks()
				if d.taskDraft.ID == task.ID {
					d.taskDraft.LastRunAt = task.LastRunAt
					d.taskDraft.LastStatus = task.LastStatus
					d.taskDraft.LastResult = task.LastResult
				}
			}
		})
	}()
}

func (d *desk) startTaskRun() {
	if d.taskRunning {
		return
	}
	task, flow, hosts, ok := d.prepareTaskRun()
	if !ok {
		return
	}
	d.resetTaskRun()
	d.taskOrder = make([]string, 0, len(hosts))
	d.taskHosts = make(map[string]*taskHostState, len(hosts))
	for _, h := range hosts {
		d.taskOrder = append(d.taskOrder, h.ID)
		d.taskHosts[h.ID] = &taskHostState{ID: h.ID, Status: "waiting", Phase: L("等待")}
	}
	d.taskTotal = len(hosts)
	d.taskRunID = "task-" + time.Now().Format("20060102-150405") + "-" + randomSuffix(8) // separates run directories on shared remote /tmp
	d.beginTaskRun(task, flow, hosts)
}

func (d *desk) retryFailedTaskHosts() {
	d.retryTaskHosts(d.taskFailedHostIDs())
}

func (d *desk) retryTaskHosts(ids []string) {
	if len(ids) == 0 {
		return
	}
	if d.taskRunning {
		d.toastErr(L("任务正在运行，请等待结束后再重试"))
		return
	}
	if d.taskRunID == "" || len(d.taskOrder) == 0 {
		d.toastErr(L("还没有可重试的执行记录"))
		return
	}
	task, flow, _, ok := d.prepareTaskRun()
	if !ok {
		return
	}
	seen := map[string]bool{}
	selected := make([]HostSummary, 0, len(ids))
	for _, id := range ids {
		if seen[id] || !taskOrderContains(d.taskOrder, id) {
			continue
		}
		seen[id] = true
		h, ok := d.host(id)
		if !ok || !hostproto.IsSSH(h.Protocol) {
			continue
		}
		if !taskHostFailed(d.taskHosts[id]) {
			continue
		}
		selected = append(selected, h)
	}
	if len(selected) == 0 {
		d.toastErr(L("没有可重试的失败主机"))
		return
	}
	for _, h := range selected {
		if d.taskDone > 0 {
			d.taskDone--
		}
		d.taskHosts[h.ID] = &taskHostState{ID: h.ID, Status: "waiting", Phase: L("等待")}
	}
	// The previous result bundle belongs to the old set of host results.
	// Hide it while a retry runs; finishTaskRun replaces it if new files
	// are collected.
	d.taskResult = ""
	d.taskTotal = len(d.taskOrder)
	d.beginTaskRun(task, flow, selected)
}

func taskOrderContains(list []string, value string) bool {
	for _, item := range list {
		if item == value {
			return true
		}
	}
	return false
}
