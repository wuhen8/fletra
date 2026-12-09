package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/wuhen8/fletra/internal/hostproto"
)

func (d *desk) filteredTasks() []TaskConfig {
	q := strings.ToLower(strings.TrimSpace(d.taskSearch))
	if q == "" {
		return d.tasks
	}
	out := make([]TaskConfig, 0, len(d.tasks))
	for _, t := range d.tasks {
		flowName := ""
		if f, ok := d.taskFlow(t); ok {
			flowName = f.Name
		}
		hay := strings.ToLower(t.Name + " " + t.Description + " " + flowName + " " + strings.Join(t.Groups, " "))
		if strings.Contains(hay, q) {
			out = append(out, t)
		}
	}
	return out
}

func (d *desk) taskSidebar(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Width(leftSidebarWidth).FillHeight().Children(func() {
		ui.Row(c).Padding(12, 10, 8, 10).Gap(5).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Gap(3).Grow(1).Children(func() {
				ui.Text(c, L("任务")).FontSize(16).Bold()
				ui.Text(c, L("编排包 · 主机 · 可重复")).FontSize(9).TextColor(t.TextMuted)
			})
			if iconButtonSmall(c, iconChevronLeft, L("收起左侧列表")).Clicked() {
				d.leftCollapsed = true
			}
		})
		ui.TextInput(c, &d.taskSearch).Height(32).Placeholder(L("搜索任务、编排包、分组")).Label(L("搜索任务")).Padding(0, 12, 4, 10)

		ui.Row(c).Padding(12, 3).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, L("已保存")).FontSize(10).Bold().TextColor(t.TextMuted).Grow(1)
			ui.Textf(c, L("%d 个"), len(d.tasks)).FontSize(11).TextColor(t.TextMuted)
			if iconButton(c, iconPlus, L("新建任务")).Clicked() {
				d.newTask()
			}
		})

		saved := d.filteredTasks()
		if len(saved) == 0 {
			ui.Column(c).Padding(24, 28).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Row(c).Size(40, 40).Radius(20).Background(t.Accent.Alpha(0.1)).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					ui.Icon(c, iconPlay).Size(20, 20).TextColor(t.Accent)
				})
				ui.Text(c, L("还没有任务")).FontSize(13).Bold()
				ui.Text(c, ternary(strings.TrimSpace(d.taskSearch) != "", L("没有匹配的任务"), L("选择一个编排包，再选择要执行的主机"))).FontSize(10).TextColor(t.TextMuted).TextAlign(ui.Center)
			})
		} else {
			d.taskList.Key = func(i int) any { return saved[i].ID }
			d.taskList.Label = func(i int) string { return saved[i].Name }
			ui.List(c, &d.taskList, len(saved), func(i int) {
				d.taskSidebarRow(c, saved[i])
			}).Grow(1).Gap(6).Padding(10, 12)
		}

		divider(c)
		ui.Column(c).Padding(12).Gap(7).Children(func() {
			if d.taskRunning {
				ui.Row(c).Padding(9, 10).Gap(6).AlignItems(ui.Center).Radius(8).
					Background(t.Warning.Alpha(0.08)).Children(func() {
					ui.Spinner(c)
					ui.Text(c, L("任务运行中")).FontSize(11).TextColor(t.Warning).Grow(1)
				})
			}
			if primaryIconButton(c, iconPlus, L("新建任务")).Grow(1).Clicked() {
				d.newTask()
			}
			ui.Text(c, L("任务只保存编排包和主机选择；脚本与输入文件属于编排包。")).FontSize(10).TextColor(t.TextMuted).MaxLines(2)
		})
	})
}

func (d *desk) taskSidebarRow(c *ui.Context, task TaskConfig) {
	t := c.Theme()
	active := d.currentTask == task.ID && d.screen == screenTask
	flowName := L("编排包已删除")
	if f, ok := d.taskFlow(task); ok {
		flowName = f.Name
	}
	row := ui.Column(c).Padding(10).Gap(4).Radius(8).Background(t.Background).Border(1, t.Border).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, iconPlay).Size(13, 13).TextColor(ternary(active, t.Accent, t.TextMuted))
			ui.Text(c, task.Name).FontSize(11).Bold().Grow(1).SingleLine()
			statusKey, _ := d.taskRunState(task)
			if statusKey != "idle" {
				statusDot(c, statusKey, 6)
			}
		})
		ui.Text(c, fmt.Sprintf(L("%s · %d 台"), flowName, d.taskTargetCount(task))).FontSize(10).TextColor(t.TextMuted).SingleLine()
		lastRun := taskLastRunText(task)
		if d.taskRunning && task.ID == d.currentTask {
			lastRun = fmt.Sprintf(L("正在运行 · %d / %d 台"), d.taskDone, d.taskTotal)
		}
		ui.Text(c, lastRun).FontSize(10).TextColor(ternary(d.taskRunning && task.ID == d.currentTask, t.Warning, t.TextMuted)).SingleLine()
	})
	if active {
		row.Background(t.Accent.Alpha(0.12)).Border(1, t.Accent.Alpha(0.4))
	} else if row.Hovered() {
		row.Background(t.SurfaceHover)
	}
	if row.Clicked() {
		d.openTask(task.ID)
	}
	row.PopoverMenu(func(m *ui.Menu) {
		if m.Item(L("打开任务")).Chosen() {
			d.openTask(task.ID)
		}
		if m.Item(L("运行一次")).Chosen() {
			if d.taskRunning {
				d.toastErr(L("任务正在运行，请先停止或等待完成"))
				return
			}
			d.openTask(task.ID)
			d.startTaskRun()
		}
		m.Separator()
		if m.Item(L("删除任务")).Chosen() {
			d.deleteTask(task.ID)
		}
	})
}

func taskRunStateColor(c *ui.Context, key string) ui.Color {
	t := c.Theme()
	switch key {
	case "success":
		return t.Success
	case "partial":
		return t.Danger
	case "running", "stopping":
		return t.Warning
	case "ran":
		return t.Accent
	default:
		return t.TextMuted
	}
}

func taskRunStateBadge(c *ui.Context, d *desk, task TaskConfig) ui.Element {
	key, label := d.taskRunState(task)
	color := taskRunStateColor(c, key)
	return ui.Row(c).Gap(5).AlignItems(ui.Center).Padding(3, 8).Radius(999).
		Background(color.Alpha(0.1)).Children(func() {
		if key == "running" || key == "stopping" {
			ui.Spinner(c).Size(10, 10)
		} else {
			ui.Box(c).Size(6, 6).Radius(3).Background(color)
		}
		ui.Text(c, label).FontSize(10).TextColor(color).SingleLine()
	})
}

func (d *desk) taskView(c *ui.Context) {
	if d.taskDraft.ID == "" && d.taskDraft.FlowID == "" && len(d.tasks) == 0 {
		d.emptyTaskView(c)
		return
	}
	ui.Row(c).Grow(1).FillWidth().FillHeight().Clip().Padding(16, 20, 18, 20).Gap(12).Children(func() {
		ui.Scroll(c).Grow(1).FillHeight().TrackScroll(&d.taskScroll).Children(func() {
			ui.Column(c).Gap(12).Children(func() {
				d.taskSettingsCard(c)
				d.taskFlowCard(c)
			})
		})
		ui.Column(c).Width(352).FillHeight().Children(func() {
			ui.Scroll(c).Grow(1).FillHeight().TrackScroll(&d.taskRightScroll).Children(func() {
				ui.Column(c).Gap(12).Children(func() {
					d.taskTargetsCard(c)
					d.taskResultCard(c)
				})
			})
		})
	})
}

func (d *desk) emptyTaskView(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Grow(1).Fill().AlignItems(ui.Center).Justify(ui.Center).Gap(10).Children(func() {
		ui.Row(c).Size(48, 48).Radius(24).Background(t.Accent.Alpha(0.1)).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			ui.Icon(c, iconPlay).Size(24, 24).TextColor(t.Accent)
		})
		ui.Text(c, L("创建第一个任务")).FontSize(18).Bold()
		ui.Text(c, L("任务会选择一个编排包，再选择要执行的主机。保存后可以反复运行。")).FontSize(11).TextColor(t.TextMuted).TextAlign(ui.Center).MaxLines(3)
		if primaryIconButton(c, iconPlus, L("新建任务")).Clicked() {
			d.newTask()
		}
	})
}

// taskTimeoutChoices lists the selectable whole-run limits; "0" is unlimited.
var taskTimeoutChoices = []string{"0", "15", "30", "60", "120", "240"}

func (d *desk) taskSettingsCard(c *ui.Context) {
	t := c.Theme()
	card(c, func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Gap(2).Grow(1).Children(func() {
				ui.Text(c, L("任务设置")).FontSize(15).Bold()
				ui.Text(c, L("任务名称、说明和同时执行的主机数")).FontSize(10).TextColor(t.TextMuted)
			})
			if d.taskDraft.ID != "" {
				ui.Badge(c, L("已保存")).Background(t.Success.Alpha(0.1)).TextColor(t.Success)
			}
		})
		ui.Field(c, L("名称"), func() {
			ui.TextInput(c, &d.taskDraft.Name).Height(34).Placeholder(L("例如：生产 Web 发布")).Label(L("任务名称")).Disabled(d.taskRunning)
		}).Grow(1)
		ui.Field(c, L("说明（可选）"), func() {
			ui.TextArea(c, &d.taskDraft.Description).Height(52).Placeholder(L("写清这个任务覆盖哪些主机、什么时候运行")).Label(L("任务说明")).Disabled(d.taskRunning)
		})
		ui.Row(c).Gap(10).AlignItems(ui.End).Children(func() {
			ui.Field(c, L("并发数"), func() {
				n := fmt.Sprintf("%d", taskConcurrency(d.taskDraft.Concurrency))
				sel := ui.Select(c, &n, []string{"8", "16", "32", "64", "128"}).Label(L("任务并发数")).Width(90)
				sel.Disabled(d.taskRunning)
				if sel.Changed() {
					if v, err := strconv.Atoi(n); err == nil {
						d.taskDraft.Concurrency = taskConcurrency(v)
					}
				}
			}).Width(90)
			ui.Textf(c, L("%d 台目标 · 最多同时 %d 台"), d.taskTargetCount(d.taskDraft), taskConcurrency(d.taskDraft.Concurrency)).FontSize(10).TextColor(t.TextMuted).Grow(1)
		})
		ui.Text(c, L("完成一台立即释放并发位，下一台马上开始；不等待整批结束。")).FontSize(10).TextColor(t.TextMuted)
		ui.Field(c, L("超时"), func() {
			minutes := "0"
			if d.taskDraft.TimeoutMinutes > 0 {
				minutes = fmt.Sprintf("%d", d.taskDraft.TimeoutMinutes)
			}
			sel := ui.Select(c, &minutes, taskTimeoutChoices).Label(L("任务超时")).Width(110)
			sel.Disabled(d.taskRunning)
			if sel.Changed() {
				if v, err := strconv.Atoi(minutes); err == nil {
					d.taskDraft.TimeoutMinutes = v
				}
			}
		}).Width(110)
		ui.Text(c, L("整个任务的最长运行时间；到点后所有主机都会停止。")).FontSize(10).TextColor(t.TextMuted)
	})
}

func (d *desk) taskFlowOptions() (labels []string, ids map[string]string) {
	labels = []string{L("选择编排包")}
	ids = map[string]string{L("选择编排包"): ""}
	baseCount := map[string]int{}
	for _, f := range d.flows {
		baseCount[f.Name]++
	}
	for _, f := range d.flows {
		label := f.Name + " · " + flowScriptLabel(f.ScriptType)
		if baseCount[f.Name] > 1 {
			suffix := f.ID
			if len(suffix) > 5 {
				suffix = suffix[len(suffix)-5:]
			}
			label += " · #" + suffix
		}
		labels = append(labels, label)
		ids[label] = f.ID
	}
	return labels, ids
}

func (d *desk) taskFlowCard(c *ui.Context) {
	t := c.Theme()
	card(c, func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Gap(2).Grow(1).Children(func() {
				ui.Text(c, L("编排资源包")).FontSize(15).Bold()
				ui.Text(c, L("只选择执行内容；主机不写进编排包")).FontSize(10).TextColor(t.TextMuted)
			})
			if d.taskDraft.FlowID != "" {
				if labeledIconButton(c, iconEdit, L("打开编排")).Clicked() {
					d.openFlow(d.taskDraft.FlowID)
				}
			}
		})
		labels, ids := d.taskFlowOptions()
		label := L("选择编排包")
		if f, ok := d.flowByID(d.taskDraft.FlowID); ok {
			for _, candidate := range labels {
				if ids[candidate] == f.ID {
					label = candidate
					break
				}
			}
		}
		sel := ui.Select(c, &label, labels).Label(L("选择编排包"))
		sel.Disabled(d.taskRunning)
		if sel.Changed() {
			d.taskDraft.FlowID = ids[label]
		}
		flow, ok := d.flowByID(d.taskDraft.FlowID)
		if !ok {
			ui.Text(c, L("还没有选择编排包。编排包负责脚本、输入文件和结果路径，任务只负责选择主机。")).FontSize(10).TextColor(t.TextMuted).MaxLines(2)
			if ui.Button(c, L("新建编排包")).Clicked() {
				d.newFlow()
			}
			return
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			pill(c, flowScriptLabel(flow.ScriptType), t.Accent)
			ui.Textf(c, L("%d 个输入文件"), len(flow.InputFiles)).FontSize(10).TextColor(t.TextMuted)
			ui.Text(c, "·").FontSize(10).TextColor(t.TextMuted)
			if len(flow.ArtifactPaths) == 0 {
				ui.Text(c, L("只执行，不收集结果")).FontSize(10).TextColor(t.TextMuted)
			} else {
				ui.Textf(c, L("%d 个结果路径"), len(flow.ArtifactPaths)).FontSize(10).TextColor(t.TextMuted)
			}
			ui.Row(c).Grow(1)
			ui.Text(c, flowRunAsLabel(flow.RunAs)).FontSize(10).TextColor(t.TextMuted)
		})
		if flow.Description != "" {
			ui.Text(c, flow.Description).FontSize(10).TextColor(t.TextMuted).MaxLines(2)
		}
		if len(flow.InputFiles) > 0 {
			names := make([]string, 0, len(flow.InputFiles))
			for _, p := range flow.InputFiles {
				names = append(names, filepath.Base(p))
			}
			ui.Text(c, L("输入文件：")+strings.Join(names, "、")).FontSize(10).TextColor(t.TextMuted).MaxLines(2)
		}
	})
}

func (d *desk) taskTargetsCard(c *ui.Context) {
	t := c.Theme()
	card(c, func() {
		targets := d.taskTargets(d.taskDraft)
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Gap(2).Grow(1).Children(func() {
				ui.Text(c, L("主机选择")).FontSize(15).Bold()
				ui.Textf(c, L("按分组和按单机可同时选择 · 当前 %d 台"), len(targets)).FontSize(10).TextColor(t.TextMuted)
			})
			ui.Badge(c, fmt.Sprintf("%d", len(targets))).Background(t.Accent.Alpha(0.1)).TextColor(t.Accent)
		})
		ui.Text(c, L("按分组")).FontSize(10).Bold().TextColor(t.TextMuted)
		groups := d.hostGroups()
		if len(groups) == 0 {
			ui.Text(c, L("还没有分组，可直接选择下方单机。")).FontSize(10).TextColor(t.TextMuted)
		}
		groupRow := func(name, group string) {
			on := taskGroupChecked(d.taskDraft, group)
			ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
				cb := ui.Checkbox(c, &on, "").Label(L("选择分组 ") + groupDisplayName(group)).Disabled(d.taskRunning)
				if cb.Changed() {
					d.setTaskGroup(group, on)
				}
				ui.Text(c, groupDisplayName(group)).FontSize(10).Grow(1).SingleLine()
				ui.Textf(c, L("%d 台"), len(d.hostsInGroup(group))).FontSize(10).TextColor(t.TextMuted)
			})
		}
		if d.taskDraft.IncludeUngrouped || len(d.hostsInGroup("")) > 0 {
			groupRow(L("未分组"), "")
		}
		for _, g := range groups {
			groupRow(g, g)
		}
		divider(c)
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, L("单独选择")).FontSize(10).Bold().TextColor(t.TextMuted).Grow(1)
			if d.selection.Len() > 0 && !d.taskRunning {
				if ui.Button(c, L("带入左侧选择")).Clicked() {
					d.taskDraft.HostIDs = append(d.taskDraft.HostIDs, d.selectedIDs()...)
					d.taskDraft.HostIDs = uniqueNonEmptyIDs(d.taskDraft.HostIDs)
				}
			}
		})
		if len(d.hosts) == 0 {
			ui.Text(c, L("还没有主机，请先在「主机」中添加。")).FontSize(10).TextColor(t.TextMuted)
		} else {
			ui.Scroll(c).MaxHeight(230).Children(func() {
				ui.Column(c).Gap(2).Children(func() {
					for _, h := range d.hosts {
						h := h
						if !hostproto.IsSSH(h.Protocol) {
							off := false
							ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
								ui.Checkbox(c, &off, "").Label(h.Name).Disabled(true)
								ui.Text(c, h.Name).FontSize(10).Grow(1).SingleLine()
								ui.Badge(c, ternary(hostproto.IsFTP(h.Protocol), L("仅文件"), ternary(hostproto.IsAgent(h.Protocol), L("Agent"), L("仅终端")))).Background(t.TextMuted.Alpha(0.08)).TextColor(t.TextMuted)
							})
							continue
						}
						covered := taskHostCovered(d.taskDraft, h)
						picked := taskHostPicked(d.taskDraft, h.ID)
						on := picked || covered
						if covered {
							ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
								ui.Checkbox(c, &on, "").Label(L("分组已包含 ") + h.Name).Disabled(true)
								ui.Text(c, h.Name).FontSize(10).Grow(1).SingleLine()
								ui.Badge(c, L("组内")).Background(t.Accent.Alpha(0.08)).TextColor(t.Accent)
							})
							continue
						}
						ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
							cb := ui.Checkbox(c, &on, "").Label(L("单独选择 ") + h.Name).Disabled(d.taskRunning)
							if cb.Changed() {
								if on {
									d.taskDraft.HostIDs = append(d.taskDraft.HostIDs, h.ID)
									d.taskDraft.HostIDs = uniqueNonEmptyIDs(d.taskDraft.HostIDs)
								} else {
									d.taskDraft.HostIDs = removeID(d.taskDraft.HostIDs, h.ID)
								}
							}
							ui.Text(c, h.Name).FontSize(10).Grow(1).SingleLine()
							ui.Text(c, hostAddr(h)).FontSize(10).TextColor(t.TextMuted).SingleLine()
						})
					}
				})
			})
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			if ui.Button(c, L("清空目标")).Disabled(d.taskRunning).Clicked() {
				d.taskDraft.Groups = nil
				d.taskDraft.IncludeUngrouped = false
				d.taskDraft.HostIDs = nil
			}
			ui.Row(c).Grow(1)
			if len(targets) > 0 {
				ui.Textf(c, L("%d 台将被执行"), len(targets)).FontSize(10).TextColor(t.TextMuted)
			}
		})
		ui.Row(c).Gap(8).Children(func() {
			if labeledIconButton(c, iconCheck, L("保存任务")).Disabled(d.taskRunning).Clicked() {
				d.saveTaskDraft(false)
			}
			btn := primaryIconButton(c, iconPlay, L("运行任务"))
			btn.Disabled(d.taskRunning)
			if btn.Clicked() {
				d.startTaskRun()
			}
		})
	})
}

func taskGroupChecked(t TaskConfig, group string) bool {
	if strings.TrimSpace(group) == "" {
		return t.IncludeUngrouped
	}
	for _, g := range t.Groups {
		if g == group {
			return true
		}
	}
	return false
}

func (d *desk) setTaskGroup(group string, on bool) {
	if strings.TrimSpace(group) == "" {
		d.taskDraft.IncludeUngrouped = on
		return
	}
	if on {
		d.taskDraft.Groups = append(d.taskDraft.Groups, group)
		d.taskDraft.Groups = uniqueStrings(d.taskDraft.Groups)
		return
	}
	next := d.taskDraft.Groups[:0]
	for _, g := range d.taskDraft.Groups {
		if g != group {
			next = append(next, g)
		}
	}
	d.taskDraft.Groups = next
}

func taskHostCovered(t TaskConfig, h HostSummary) bool {
	if h.Group == "" {
		return t.IncludeUngrouped
	}
	for _, g := range t.Groups {
		if g == h.Group {
			return true
		}
	}
	return false
}

func taskHostPicked(t TaskConfig, id string) bool {
	for _, v := range t.HostIDs {
		if v == id {
			return true
		}
	}
	return false
}

func removeID(ids []string, id string) []string {
	out := make([]string, 0, len(ids))
	for _, v := range ids {
		if v != id {
			out = append(out, v)
		}
	}
	return out
}

func (d *desk) taskResultCard(c *ui.Context) {
	t := c.Theme()
	card(c, func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Gap(2).Grow(1).Children(func() {
				ui.Text(c, L("运行结果")).FontSize(15).Bold()
				ui.Text(c, d.taskRunSummary()).FontSize(10).TextColor(t.TextMuted)
			})
			if d.taskRunning {
				pill(c, ternary(d.taskStopping, L("停止中"), L("运行中")), t.Warning)
			} else if d.taskResult != "" {
				pill(c, L("有结果物"), t.Success)
			}
		})
		if !d.taskRunning && len(d.taskOrder) > 0 {
			failed := d.taskFailedHostIDs()
			ui.Row(c).Gap(8).Children(func() {
				if len(failed) > 0 {
					if labeledIconButton(c, iconRefresh, fmt.Sprintf(L("重试失败主机 · %d"), len(failed))).Clicked() {
						d.retryFailedTaskHosts()
					}
				}
				if labeledIconButton(c, iconDownload, L("导出 CSV")).Clicked() {
					d.exportTaskResultsCSV()
				}
			})
		}
		if d.taskTotal > 0 {
			value := float64(d.taskDone) / float64(d.taskTotal)
			if d.taskRunning && value > 0.99 {
				value = 0.99
			}
			ui.Progress(c, value)
			ui.Textf(c, L("%d / %d 台已结束"), d.taskDone, d.taskTotal).FontSize(10).TextColor(t.TextMuted)
		}
		result := d.taskResult
		if result == "" && !d.taskRunning {
			result = d.taskDraft.LastResult
		}
		if result != "" {
			if taskResultExists(result) {
				ui.Row(c).Padding(8, 9).Gap(6).AlignItems(ui.Center).Radius(8).Background(t.Background).Children(func() {
					ui.Icon(c, iconFile).Size(13, 13).TextColor(t.Accent)
					ui.Column(c).Gap(1).Grow(1).Children(func() {
						ui.Text(c, filepath.Base(result)).FontSize(10).Bold().SingleLine()
						ui.Text(c, result).Font("monospace").FontSize(8).TextColor(t.TextMuted).MaxLines(2).Selectable()
					})
					if !d.taskRunning {
						if ui.Button(c, L("另存…")).Clicked() {
							d.saveTaskResultAs()
						}
					}
				})
			} else {
				ui.Text(c, L("上次结果文件已被移动或删除")).FontSize(10).TextColor(t.TextMuted)
			}
		}
		if d.taskRunID != "" {
			ui.Text(c, L("运行 ID ")+d.taskRunID).Font("monospace").FontSize(10).TextColor(t.TextMuted).SingleLine()
		}
		if len(d.taskOrder) == 0 {
			if flow, ok := d.taskFlow(d.taskDraft); ok && len(flow.ArtifactPaths) == 0 {
				ui.Text(c, L("编排包未配置结果路径：运行只执行脚本，不产生结果物。")).FontSize(10).TextColor(t.TextMuted)
			} else if !d.taskDraft.LastRunAt.IsZero() {
				ui.Text(c, L("上次运行没有留下结果文件；可检查结果路径或运行记录。")).FontSize(10).TextColor(t.TextMuted)
			} else {
				ui.Text(c, L("选择主机并运行后，这里会显示每台主机的脚本输出和结果文件数量。")).FontSize(10).TextColor(t.TextMuted)
			}
			return
		}
		for _, id := range d.taskOrder {
			bs := d.taskHosts[id]
			if bs == nil {
				continue
			}
			d.taskRunHostRow(c, hostSummaryOr(d, id), bs)
		}
	})
}

func (d *desk) taskRunSummary() string {
	if d.taskRunning {
		return fmt.Sprintf(L("正在执行 %d / %d 台主机 · %s"), d.taskDone, d.taskTotal, formatWhen(d.taskStarted))
	}
	if d.taskDraft.LastRunAt.IsZero() && d.taskResult == "" {
		return L("保存任务后可以多次点击运行")
	}
	if d.taskDraft.LastRunAt.IsZero() {
		return L("本次运行结果")
	}
	return L("上次运行 · ") + formatWhen(d.taskDraft.LastRunAt)
}

func (d *desk) taskRunHostRow(c *ui.Context, h HostSummary, bs *taskHostState) {
	t := c.Theme()
	hasLog := bs.Output != "" || bs.StdErr != ""
	var header ui.Element
	cardEl := cardFlat(c, func() {
		header = ui.Row(c).Padding(2, 4).Gap(6).Radius(6).AlignItems(ui.Center).Children(func() {
			statusDot(c, bs.Status, 7)
			ui.Text(c, h.Name).FontSize(11).Bold().SingleLine().Grow(1)
			if bs.ExitCode != 0 || bs.Status == "error" {
				ui.Textf(c, L("退出码 %d"), bs.ExitCode).FontSize(10).TextColor(t.Danger)
			}
			ui.Text(c, taskHostDisplayPhase(bs)).FontSize(10).TextColor(hookTextColor(c, bs.Status))
			if d.taskRunning && taskHostActive(bs) {
				if ui.Button(c, L("停止")).Height(24).FontSize(10).Tooltip(L("停止这台主机")).Clicked() {
					d.stopTaskHost(h.ID)
				}
			} else if taskHostFailed(bs) {
				retry := ui.Button(c, L("重试")).Height(24).FontSize(10).Disabled(d.taskRunning).
					Tooltip(ternary(d.taskRunning, L("等待当前任务结束后重试"), L("只重试这台主机")))
				if retry.Clicked() {
					d.retryTaskHosts([]string{h.ID})
				}
			}
			if hasLog {
				ui.Icon(c, ternary(bs.LogOpen, iconChevronDown, iconChevron)).Size(12, 12).TextColor(t.TextMuted)
			}
		})
		ui.Text(c, hostLogin(h)).FontSize(10).TextColor(t.TextMuted).SingleLine()
		if bs.Err != "" {
			ui.Text(c, bs.Err).FontSize(10).TextColor(t.Danger).Selectable().MaxLines(3)
		}
		if bs.ArtifactErr != "" {
			ui.Text(c, bs.ArtifactErr).FontSize(10).TextColor(t.Warning).Selectable().MaxLines(3)
		}
		if bs.Status == "uploading" && bs.UploadTotal > 0 {
			ui.Textf(c, L("上传 %d / %d"), bs.Uploaded, bs.UploadTotal).FontSize(10).TextColor(t.TextMuted)
		}
		if hasLog && bs.LogOpen {
			if bs.Output != "" {
				ui.Scroll(c).Height(88).Padding(6).Radius(6).Background(t.Background).Children(func() {
					ui.Text(c, bs.Output).Font("monospace").FontSize(9).LineHeight(1.45).Selectable()
				})
			}
			if bs.StdErr != "" {
				ui.Scroll(c).Height(48).Padding(6).Radius(6).Background(t.Danger.Alpha(0.05)).Children(func() {
					ui.Text(c, bs.StdErr).Font("monospace").FontSize(9).TextColor(t.Danger).LineHeight(1.4).Selectable()
				})
			}
		}
		if bs.Artifacts > 0 || bs.WorkDir != "" {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				if bs.Artifacts > 0 {
					ui.Textf(c, L("结果文件 %d 个"), bs.Artifacts).FontSize(10).TextColor(t.Success)
				}
				if bs.WorkDir != "" {
					ui.Text(c, bs.WorkDir).Font("monospace").FontSize(9).TextColor(t.TextMuted).Grow(1).SingleLine()
				}
			})
		}
	})
	if hasLog {
		if bs.LogOpen {
			if header.Hovered() {
				header.Background(t.SurfaceHover)
			}
			if header.Clicked() {
				bs.LogOpen = false
			}
		} else {
			if cardEl.Hovered() {
				cardEl.Background(t.SurfaceHover)
			}
			if cardEl.Clicked() {
				bs.LogOpen = true
			}
		}
	}
}

func taskHostPhase(bs *taskHostState) string {
	if bs.Phase != "" {
		return bs.Phase
	}
	switch bs.Status {
	case "waiting":
		return L("等待")
	case "uploading":
		return L("上传")
	case "running":
		return L("执行")
	case "collecting":
		return L("收结果")
	case "done":
		return L("完成")
	case "error":
		return L("失败")
	case "stopping":
		return L("停止中")
	case "stopped":
		return L("已停止")
	default:
		return bs.Status
	}
}

func hookTextColor(c *ui.Context, status string) ui.Color {
	t := c.Theme()
	switch status {
	case "done":
		return t.Success
	case "error":
		return t.Danger
	case "stopped":
		return t.TextMuted
	case "running", "uploading", "collecting", "stopping":
		return t.Warning
	default:
		return t.TextMuted
	}
}

func taskResultExists(p string) bool {
	if strings.TrimSpace(p) == "" {
		return false
	}
	_, err := os.Stat(p)
	return err == nil
}
