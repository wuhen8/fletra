package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/wuhen8/fletra/internal/hostdisplay"

	s "github.com/egoist/mygo/style"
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

func (d *desk) taskSidebar() {
	ui.Column().Style(s.Width(leftSidebarWidth), s.Height(s.Fill)).Children(func() {
		ui.Row().Style(s.Padding(12, 10, 8, 10), s.Gap(5), s.Align(s.Center)).Children(func() {
			ui.Column().Style(s.Gap(3), s.Grow(1)).Children(func() {
				ui.Text(L("任务")).Style(s.FontSize(16), s.FontWeight(s.Bold))
				ui.Text(L("编排包 · 主机 · 可重复")).Style(s.FontSize(9), s.TextColor(s.Palette.TextMuted))
			})
			iconButtonSmall(iconChevronLeft, L("收起左侧列表")).OnClick(func() {
				d.leftCollapsed = true
			})
		})
		d.textField(&d.taskSearch).Placeholder(L("搜索任务、编排包、分组")).Style(s.Height(32), s.Padding(0, 12, 4, 10)).Label(L("搜索任务")).OnChange(onBoundChange(func() {
			d.bumpNavList()
		}))

		ui.Row().Style(s.Padding(12, 3), s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Text(L("已保存")).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted), s.Grow(1))
			ui.Textf(L("%d 个"), len(d.tasks)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			iconButton(iconPlus, L("新建任务")).OnClick(func() {
				d.newTask()
			})
		})

		ui.Dynamic(func() {
			d.buildRegion(func() {
				d.navListVer.Get()
				saved := d.filteredTasks()
				if len(saved) == 0 {
					ui.Column().Style(s.Padding(24, 28), s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Row().Style(s.Width(40), s.Height(40), s.Radius(20), s.Background(s.Palette.Accent.Alpha(0.1)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
							ui.Icon(iconPlay).Style(s.Width(20), s.Height(20), s.TextColor(s.Palette.Accent))
						})
						ui.Text(L("还没有任务")).Style(s.FontSize(13), s.FontWeight(s.Bold))
						ui.Text(ternary(strings.TrimSpace(d.taskSearch) != "", L("没有匹配的任务"), L("选择一个编排包，再选择要执行的主机"))).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center))
					})
				} else {
					ui.List(saved, func(task TaskConfig) string { return task.ID }, func(task TaskConfig, _ ui.ListRow) {
						d.withViewLock(func() { d.taskSidebarRow(task) })
					}).RowLabel(func(task TaskConfig) string { return task.Name }).
						TrackScroll(d.scrollState("tasks")).
						Style(s.Grow(1), s.Gap(6), s.Padding(10, 12))
				}
			})
		})

		divider()
		ui.Column().Style(s.Padding(12), s.Gap(7)).Children(func() {
			if d.taskRunning {
				ui.Row().Style(s.Padding(9, 10), s.Gap(6), s.Align(s.Center), s.Radius(8), s.Background(s.Palette.
					Warning.Alpha(0.08))).Children(func() {
					ui.Spinner()
					ui.Text(L("任务运行中")).Style(s.FontSize(11), s.TextColor(s.Palette.Warning), s.Grow(1))
				})
			}
			primaryIconButton(iconPlus, L("新建任务")).Style(s.Grow(1)).OnClick(func() {
				d.newTask()
			})
			ui.Text(L("任务只保存编排包和主机选择；脚本与输入文件属于编排包。")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.MaxLines(2))
		})
	})
}

func (d *desk) taskSidebarRow(task TaskConfig) {
	active := d.currentTask == task.ID && d.screen == screenTask
	flowName := L("编排包已删除")
	if f, ok := d.taskFlow(task); ok {
		flowName = f.Name
	}
	row := ui.Column().Style(s.Padding(10), s.Gap(4), s.Radius(8), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Icon(iconPlay).Style(s.Width(13), s.Height(13), s.TextColor(ternary(active, s.Palette.Accent, s.Palette.TextMuted)))
			ui.Text(task.Name).Style(s.FontSize(11), s.FontWeight(s.Bold), s.Grow(1), s.SingleLine(true))
			statusKey, _ := d.taskRunState(task)
			if statusKey != "idle" {
				statusDot(statusKey, 6)
			}
		})
		ui.Textf(L("%s · %d 台"), flowName, d.taskTargetCount(task)).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
		lastRun := taskLastRunText(task)
		if d.taskRunning && task.ID == d.currentTask {
			lastRun = fmt.Sprintf(L("正在运行 · %d / %d 台"), d.taskDone, d.taskTotal)
		}
		ui.Text(lastRun).Style(s.FontSize(10), s.TextColor(ternary(d.taskRunning && task.ID == d.currentTask, s.Palette.Warning, s.Palette.TextMuted)), s.SingleLine(true))
	})
	if active {
		row.Style(s.Background(s.Palette.Accent.Alpha(0.12)), s.BorderWidth(1), s.BorderColor(s.Palette.Accent.Alpha(0.4)))
	} else {
		row.Style(s.Hover(s.Background(s.Palette.SurfaceHover)))
	}
	row.OnClick(func() {
		d.openTask(task.ID)
	})
	row.ContextMenu(func(m *ui.Menu) {
		m.Item(L("打开任务")).OnClick(func() {
			d.openTask(task.ID)
		})
		m.Item(L("运行一次")).Checked(true).OnClick(func() {
			if d.taskRunning {
				d.toastErr(L("任务正在运行，请先停止或等待完成"))
				return
			}
			d.openTask(task.ID)
			d.startTaskRun()
		})
		m.Separator()
		m.Item(L("删除任务")).OnClick(func() {
			d.deleteTask(task.ID)
		})
	})
}

func taskRunStateColor(key string) s.Color {
	switch key {
	case "success":
		return s.Palette.Success
	case "partial":
		return s.Palette.Danger
	case "running", "stopping":
		return s.Palette.Warning
	case "ran":
		return s.Palette.Accent
	default:
		return s.Palette.TextMuted
	}
}

func taskRunStateBadge(d *desk, task TaskConfig) ui.Element {
	key, label := d.taskRunState(task)
	color := taskRunStateColor(key)
	return ui.Row().Style(s.Gap(5), s.Align(s.Center), s.Padding(3, 8), s.Radius(999), s.Background(color.Alpha(0.1))).Children(func() {
		if key == "running" || key == "stopping" {
			ui.Spinner().Style(s.Width(10), s.Height(10))
		} else {
			ui.Box().Style(s.Width(6), s.Height(6), s.Radius(3), s.Background(color))
		}
		ui.Text(label).Style(s.FontSize(10), s.TextColor(color), s.SingleLine(true))
	})
}

func (d *desk) taskView() {
	if d.taskDraft.ID == "" && d.taskDraft.FlowID == "" && len(d.tasks) == 0 {
		d.emptyTaskView()
		return
	}
	ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.Overflow(s.Clip), s.Padding(16, 20, 18, 20), s.Gap(12)).Children(func() {
		d.scrollPane("ui_tasks.go:1").Style(s.Grow(1), s.Height(s.Fill)).Children(func() {
			ui.Column().Style(s.Gap(12)).Children(func() {
				d.taskSettingsCard()
				d.taskFlowCard()
			})
		})
		ui.Column().Style(s.Width(352), s.Height(s.Fill)).Children(func() {
			d.scrollPane("ui_tasks.go:2").Style(s.Grow(1), s.Height(s.Fill)).Children(func() {
				ui.Column().Style(s.Gap(12)).Children(func() {
					d.taskTargetsCard()
					ui.Dynamic(func() {
						d.buildRegion(func() {
							d.taskRunVer.Get()
							d.taskResultCard()
						})
					})
				})
			})
		})
	})
}

func (d *desk) emptyTaskView() {
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center), s.Gap(10)).Children(func() {
		ui.Row().Style(s.Width(48), s.Height(48), s.Radius(24), s.Background(s.Palette.Accent.Alpha(0.1)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Icon(iconPlay).Style(s.Width(24), s.Height(24), s.TextColor(s.Palette.Accent))
		})
		ui.Text(L("创建第一个任务")).Style(s.FontSize(18), s.FontWeight(s.Bold))
		ui.Text(L("任务会选择一个编排包，再选择要执行的主机。保存后可以反复运行。")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center), s.MaxLines(3))
		primaryIconButton(iconPlus, L("新建任务")).OnClick(func() {
			d.newTask()
		})
	})
}

// taskTimeoutChoices lists the selectable whole-run limits; "0" is unlimited.
var taskTimeoutChoices = []string{"0", "15", "30", "60", "120", "240"}

func (d *desk) taskSettingsCard() {
	card(func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
				ui.Text(L("任务设置")).Style(s.FontSize(15), s.FontWeight(s.Bold))
				ui.Text(L("任务名称、说明和同时执行的主机数")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
			})
			if d.taskDraft.ID != "" {
				ui.Badge(L("已保存")).Style(s.Background(s.Palette.Success.Alpha(0.1)), s.TextColor(s.Palette.Success))
			}
		})
		ui.Field(L("名称"), func() {
			d.textField(&d.taskDraft.Name).Placeholder(L("例如：生产 Web 发布")).Style(s.Height(34)).Label(L("任务名称")).Disabled(d.taskRunning).
				// The page header shows the draft name.
				OnChange(onBoundChange(func() { d.bumpHeader() }))
		}).Style(s.Grow(1))
		ui.Field(L("说明（可选）"), func() {
			d.textAreaField(&d.taskDraft.Description).Placeholder(L("写清这个任务覆盖哪些主机、什么时候运行")).Style(s.Height(52)).Label(L("任务说明")).Disabled(d.taskRunning)
		})
		ui.Row().Style(s.Gap(10), s.Align(s.End)).Children(func() {
			ui.Field(L("并发数"), func() {
				n := fmt.Sprintf("%d", taskConcurrency(d.taskDraft.Concurrency))
				sel := d.selectValue("task.concurrency", n, []string{"8", "16", "32", "64", "128"}, func(v string) {
					n = v
					if iv, err := strconv.Atoi(n); err == nil {
						d.taskDraft.Concurrency = taskConcurrency(iv)
					}
					d.invalidate()
				}).Label(L("任务并发数")).Style(s.Width(90))
				sel.Disabled(d.taskRunning)
			}).Style(s.Width(90))
			ui.Textf(L("%d 台目标 · 最多同时 %d 台"), d.taskTargetCount(d.taskDraft), taskConcurrency(d.taskDraft.Concurrency)).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.Grow(1))
		})
		ui.Text(L("完成一台立即释放并发位，下一台马上开始；不等待整批结束。")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
		ui.Field(L("超时"), func() {
			minutes := "0"
			if d.taskDraft.TimeoutMinutes > 0 {
				minutes = fmt.Sprintf("%d", d.taskDraft.TimeoutMinutes)
			}
			sel := d.selectValue("task.timeout", minutes, taskTimeoutChoices, func(v string) {
				minutes = v
				if iv, err := strconv.Atoi(minutes); err == nil {
					d.taskDraft.TimeoutMinutes = iv
				}
			}).Label(L("任务超时")).Style(s.Width(110))
			sel.Disabled(d.taskRunning)
		}).Style(s.Width(110))
		ui.Text(L("整个任务的最长运行时间；到点后所有主机都会停止。")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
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

func (d *desk) taskFlowCard() {
	card(func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
				ui.Text(L("编排资源包")).Style(s.FontSize(15), s.FontWeight(s.Bold))
				ui.Text(L("只选择执行内容；主机不写进编排包")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
			})
			if d.taskDraft.FlowID != "" {
				labeledIconButton(iconEdit, L("打开编排")).OnClick(func() {
					d.openFlow(d.taskDraft.FlowID)
				})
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
		sel := d.selectValue("task.flow", label, labels, func(v string) {
			label = v
			d.taskDraft.FlowID = ids[label]
			d.invalidatePageAndHeader()
		}).Label(L("选择编排包"))
		sel.Disabled(d.taskRunning)
		flow, ok := d.flowByID(d.taskDraft.FlowID)
		if !ok {
			ui.Text(L("还没有选择编排包。编排包负责脚本、输入文件和结果路径，任务只负责选择主机。")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.MaxLines(2))
			ui.Button(L("新建编排包")).OnClick(func() {
				d.newFlow()
			})
			return
		}
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			pill(flowScriptLabel(flow.ScriptType), s.Palette.Accent)
			ui.Textf(L("%d 个输入文件"), len(flow.InputFiles)).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
			ui.Text("·").Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
			if len(flow.ArtifactPaths) == 0 {
				ui.Text(L("只执行，不收集结果")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
			} else {
				ui.Textf(L("%d 个结果路径"), len(flow.ArtifactPaths)).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
			}
			ui.Row().Style(s.Grow(1))
			ui.Text(flowRunAsLabel(flow.RunAs)).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
		})
		if flow.Description != "" {
			ui.Text(flow.Description).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.MaxLines(2))
		}
		if len(flow.InputFiles) > 0 {
			names := make([]string, 0, len(flow.InputFiles))
			for _, p := range flow.InputFiles {
				names = append(names, filepath.Base(p))
			}
			ui.Text(L("输入文件：")+strings.Join(names, "、")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.MaxLines(2))
		}
	})
}

func (d *desk) taskTargetsCard() {
	card(func() {
		targets := d.taskTargets(d.taskDraft)
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
				ui.Text(L("主机选择")).Style(s.FontSize(15), s.FontWeight(s.Bold))
				ui.Textf(L("按分组和按单机可同时选择 · 当前 %d 台"), len(targets)).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
			})
			ui.Badge(fmt.Sprintf("%d", len(targets))).Style(s.Background(s.Palette.Accent.Alpha(0.1)), s.TextColor(s.Palette.Accent))
		})
		ui.Text(L("按分组")).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted))
		groups := d.hostGroups()
		if len(groups) == 0 {
			ui.Text(L("还没有分组，可直接选择下方单机。")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
		}
		groupRow := func(name, group string) {
			ui.Row().Style(s.Gap(5), s.Align(s.Center)).Children(func() {
				checkValue(taskGroupChecked(d.taskDraft, group), "", func(on bool) {
					d.setTaskGroup(group, on)
				}).Label(L("选择分组 ") + groupDisplayName(group)).Disabled(d.taskRunning)
				ui.Text(groupDisplayName(group)).Style(s.FontSize(10), s.Grow(1), s.SingleLine(true))
				ui.Textf(L("%d 台"), len(d.hostsInGroup(group))).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
			})
		}
		if d.taskDraft.IncludeUngrouped || len(d.hostsInGroup("")) > 0 {
			groupRow(L("未分组"), "")
		}
		for _, g := range groups {
			groupRow(g, g)
		}
		divider()
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Text(L("单独选择")).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted), s.Grow(1))
			if d.hostSelection().Len() > 0 && !d.taskRunning {
				ui.Button(L("带入左侧选择")).OnClick(func() {
					ids := uniqueNonEmptyIDs(d.selectedIDs())
					d.taskDraft.HostIDs = uniqueNonEmptyIDs(append(d.taskDraft.HostIDs, ids...))
					for _, id := range ids {
						d.taskDraft.ExcludeHostIDs = removeID(d.taskDraft.ExcludeHostIDs, id)
					}
				})
			}
		})
		if len(d.hosts) == 0 {
			ui.Text(L("还没有主机，请先在「主机」中添加。")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
		} else {
			d.scrollPane("ui_tasks.go:3").Style(s.MaxHeight(230)).Children(func() {
				ui.Column().Style(s.Gap(2)).Children(func() {
					for _, h := range d.hosts {
						h := h
						if !hostproto.IsSSH(h.Protocol) {
							ui.Row().Style(s.Gap(5), s.Align(s.Center)).Children(func() {
								ui.Checkbox(ui.NewSignal(false), "").Label(h.Name).Disabled(true)
								ui.Text(h.Name).Style(s.FontSize(10), s.Grow(1), s.SingleLine(true))
								ui.Badge(ternary(hostproto.IsFTP(h.Protocol), L("仅文件"), ternary(hostproto.IsAgent(h.Protocol), L("Agent"), L("仅终端")))).Style(s.Background(s.Palette.TextMuted.Alpha(0.08)), s.TextColor(s.Palette.TextMuted))
							})
							continue
						}
						covered := taskHostCovered(d.taskDraft, h)
						excluded := taskHostExcluded(d.taskDraft, h.ID)
						ui.Row().Style(s.Gap(5), s.Align(s.Center)).Children(func() {
							checkValue(taskHostSelected(d.taskDraft, h), "", func(on bool) {
								d.setTaskHostSelected(h, covered, on)
							}).Label(L("单独选择 ") + h.Name).Disabled(d.taskRunning)
							ui.Text(h.Name).Style(s.FontSize(10), s.Grow(1), s.SingleLine(true))
							if covered {
								if excluded {
									ui.Badge(L("已排除")).Style(s.Background(s.Palette.TextMuted.Alpha(0.1)), s.TextColor(s.Palette.TextMuted))
								} else {
									ui.Badge(L("组内")).Style(s.Background(s.Palette.Accent.Alpha(0.08)), s.TextColor(s.Palette.Accent))
								}
							} else {
								ui.Text(hostdisplay.Addr(h)).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
							}
						})
					}
				})
			})
		}
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Button(L("清空目标")).Disabled(d.taskRunning).OnClick(func() {
				d.taskDraft.Groups = nil
				d.taskDraft.IncludeUngrouped = false
				d.taskDraft.HostIDs = nil
				d.taskDraft.ExcludeHostIDs = nil
			})
			ui.Row().Style(s.Grow(1))
			if len(targets) > 0 {
				ui.Textf(L("%d 台将被执行"), len(targets)).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
			}
		})
		ui.Row().Style(s.Gap(8)).Children(func() {
			labeledIconButton(iconCheck, L("保存任务")).Disabled(d.taskRunning).OnClick(func() {
				d.saveTaskDraft(false)
			})
			btn := primaryIconButton(iconPlay, L("运行任务"))
			btn.Disabled(d.taskRunning)
			btn.OnClick(func() {
				d.startTaskRun()
			})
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
	for _, h := range d.hostsInGroup(group) {
		d.taskDraft.ExcludeHostIDs = removeID(d.taskDraft.ExcludeHostIDs, h.ID)
	}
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

func taskHostExcluded(t TaskConfig, id string) bool {
	for _, v := range t.ExcludeHostIDs {
		if v == id {
			return true
		}
	}
	return false
}

func taskHostSelected(t TaskConfig, h HostSummary) bool {
	if taskHostExcluded(t, h.ID) {
		return false
	}
	return taskHostPicked(t, h.ID) || taskHostCovered(t, h)
}

func (d *desk) setTaskHostSelected(h HostSummary, covered, on bool) {
	if on {
		d.taskDraft.ExcludeHostIDs = removeID(d.taskDraft.ExcludeHostIDs, h.ID)
		if !covered {
			d.taskDraft.HostIDs = uniqueNonEmptyIDs(append(d.taskDraft.HostIDs, h.ID))
		}
		return
	}
	d.taskDraft.HostIDs = removeID(d.taskDraft.HostIDs, h.ID)
	if covered {
		d.taskDraft.ExcludeHostIDs = uniqueNonEmptyIDs(append(d.taskDraft.ExcludeHostIDs, h.ID))
	} else {
		d.taskDraft.ExcludeHostIDs = removeID(d.taskDraft.ExcludeHostIDs, h.ID)
	}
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

func (d *desk) taskResultCard() {
	card(func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
				ui.Text(L("运行结果")).Style(s.FontSize(15), s.FontWeight(s.Bold))
				ui.Text(d.taskRunSummary()).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
			})
			if d.taskRunning {
				pill(ternary(d.taskStopping, L("停止中"), L("运行中")), s.Palette.Warning)
			} else if d.taskResult != "" {
				pill(L("有结果物"), s.Palette.Success)
			}
		})
		if !d.taskRunning && len(d.taskOrder) > 0 {
			failed := d.taskFailedHostIDs()
			ui.Row().Style(s.Gap(8)).Children(func() {
				if len(failed) > 0 {
					labeledIconButton(iconRefresh, fmt.Sprintf(L("重试失败主机 · %d"), len(failed))).OnClick(func() {
						d.retryFailedTaskHosts()
					})
				}
				labeledIconButton(iconDownload, L("导出 CSV")).OnClick(func() {
					d.exportTaskResultsCSV()
				})
			})
		}
		if d.taskTotal > 0 {
			value := float64(d.taskDone) / float64(d.taskTotal)
			if d.taskRunning && value > 0.99 {
				value = 0.99
			}
			ui.ProgressBar(value)
			ui.Textf(L("%d / %d 台已结束"), d.taskDone, d.taskTotal).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
		}
		result := d.taskResult
		if result == "" && !d.taskRunning {
			result = d.taskDraft.LastResult
		}
		if result != "" {
			if taskResultExists(result) {
				ui.Row().Style(s.Padding(8, 9), s.Gap(6), s.Align(s.Center), s.Radius(8), s.Background(s.Palette.Background)).Children(func() {
					ui.Icon(iconFile).Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.Accent))
					ui.Column().Style(s.Gap(1), s.Grow(1)).Children(func() {
						ui.Text(filepath.Base(result)).Style(s.FontSize(10), s.FontWeight(s.Bold), s.SingleLine(true))
						ui.Text(result).Style(s.Font("monospace"), s.FontSize(8), s.TextColor(s.Palette.TextMuted), s.MaxLines(2)).Selectable()
					})
					if !d.taskRunning {
						ui.Button(L("另存…")).OnClick(func() {
							d.saveTaskResultAs()
						})
					}
				})
			} else {
				ui.Text(L("上次结果文件已被移动或删除")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
			}
		}
		if d.taskRunID != "" {
			ui.Text(L("运行 ID ")+d.taskRunID).Style(s.Font("monospace"), s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
		}
		if len(d.taskOrder) == 0 {
			if flow, ok := d.taskFlow(d.taskDraft); ok && len(flow.ArtifactPaths) == 0 {
				ui.Text(L("编排包未配置结果路径：运行只执行脚本，不产生结果物。")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
			} else if !d.taskDraft.LastRunAt.IsZero() {
				ui.Text(L("上次运行没有留下结果文件；可检查结果路径或运行记录。")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
			} else {
				ui.Text(L("选择主机并运行后，这里会显示每台主机的脚本输出和结果文件数量。")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
			}
			return
		}
		for _, id := range d.taskOrder {
			bs := d.taskHosts[id]
			if bs == nil {
				continue
			}
			d.taskRunHostRow(hostSummaryOr(d, id), bs)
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

func (d *desk) taskRunHostRow(h HostSummary, bs *taskHostState) {
	hasLog := bs.Output != "" || bs.StdErr != ""
	var header ui.Element
	cardEl := cardFlat(func() {
		header = ui.Row().Style(s.Padding(2, 4), s.Gap(6), s.Radius(6), s.Align(s.Center)).Children(func() {
			statusDot(bs.Status, 7)
			ui.Text(h.Name).Style(s.FontSize(11), s.FontWeight(s.Bold), s.SingleLine(true), s.Grow(1))
			if bs.ExitCode != 0 || bs.Status == "error" {
				ui.Textf(L("退出码 %d"), bs.ExitCode).Style(s.FontSize(10), s.TextColor(s.Palette.Danger))
			}
			ui.Text(taskHostDisplayPhase(bs)).Style(s.FontSize(10), s.TextColor(hookTextColor(bs.Status)))
			if d.taskRunning && taskHostActive(bs) {
				ui.Button(L("停止")).Style(s.Height(24), s.FontSize(10)).Tooltip(L("停止这台主机")).OnClick(func() {
					d.stopTaskHost(h.ID)
				})
			} else if taskHostFailed(bs) {
				retry := ui.Button(L("重试")).Style(s.Height(24), s.FontSize(10)).Disabled(d.taskRunning).
					Tooltip(ternary(d.taskRunning, L("等待当前任务结束后重试"), L("只重试这台主机")))
				retry.OnClick(func() {
					d.retryTaskHosts([]string{h.ID})
				})
			}
			if hasLog {
				ui.Icon(ternary(bs.LogOpen, iconChevronDown, iconChevron)).Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted))
			}
		})
		ui.Text(hostdisplay.Login(h)).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
		if bs.Err != "" {
			ui.Text(bs.Err).Style(s.FontSize(10), s.TextColor(s.Palette.Danger), s.MaxLines(3)).Selectable()
		}
		if bs.ArtifactErr != "" {
			ui.Text(bs.ArtifactErr).Style(s.FontSize(10), s.TextColor(s.Palette.Warning), s.MaxLines(3)).Selectable()
		}
		if bs.Status == "uploading" && bs.UploadTotal > 0 {
			ui.Textf(L("上传 %d / %d"), bs.Uploaded, bs.UploadTotal).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
		}
		if hasLog && bs.LogOpen {
			if bs.Output != "" {
				d.scrollPane("ui_tasks.go:4").Style(s.Height(88), s.Padding(6), s.Radius(6), s.Background(s.Palette.Background)).Children(func() {
					ui.Text(bs.Output).Style(s.Font("monospace"), s.FontSize(9), s.LineHeight(1.45)).Selectable()
				})
			}
			if bs.StdErr != "" {
				d.scrollPane("ui_tasks.go:5").Style(s.Height(48), s.Padding(6), s.Radius(6), s.Background(s.Palette.Danger.Alpha(0.05))).Children(func() {
					ui.Text(bs.StdErr).Style(s.Font("monospace"), s.FontSize(9), s.TextColor(s.Palette.Danger), s.LineHeight(1.4)).Selectable()
				})
			}
		}
		if bs.Artifacts > 0 || bs.WorkDir != "" {
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				if bs.Artifacts > 0 {
					ui.Textf(L("结果文件 %d 个"), bs.Artifacts).Style(s.FontSize(10), s.TextColor(s.Palette.Success))
				}
				if bs.WorkDir != "" {
					ui.Text(bs.WorkDir).Style(s.Font("monospace"), s.FontSize(9), s.TextColor(s.Palette.TextMuted), s.Grow(1), s.SingleLine(true))
				}
			})
		}
	})
	if hasLog {
		if bs.LogOpen {
			header.Style(s.Hover(s.Background(s.Palette.SurfaceHover)))
			header.OnClick(func() {
				bs.LogOpen = false
			})
		} else {
			cardEl.Style(s.Hover(s.Background(s.Palette.SurfaceHover)))
			cardEl.OnClick(func() {
				bs.LogOpen = true
			})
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

func hookTextColor(status string) s.Color {
	switch status {
	case "done":
		return s.Palette.Success
	case "error":
		return s.Palette.Danger
	case "stopped":
		return s.Palette.TextMuted
	case "running", "uploading", "collecting", "stopping":
		return s.Palette.Warning
	default:
		return s.Palette.TextMuted
	}
}

func taskResultExists(p string) bool {
	if strings.TrimSpace(p) == "" {
		return false
	}
	_, err := os.Stat(p)
	return err == nil
}
