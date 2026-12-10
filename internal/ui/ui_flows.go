package ui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func flowScriptLabel(kind string) string {
	if kind == FlowPython {
		return "Python"
	}
	return "Shell"
}

func flowRunAsLabel(v string) string {
	if v == ExecAsRoot {
		return L("root 执行")
	}
	return L("普通用户")
}

func flowRunAsFromLabel(v string) string {
	if v == L("root 执行") {
		return ExecAsRoot
	}
	return ExecAsUser
}

func (d *desk) filteredFlows() []OrchestrationConfig {
	q := strings.ToLower(strings.TrimSpace(d.flowSearch))
	if q == "" {
		return d.flows
	}
	out := make([]OrchestrationConfig, 0, len(d.flows))
	for _, o := range d.flows {
		hay := strings.ToLower(o.Name + " " + o.Description)
		if strings.Contains(hay, q) {
			out = append(out, o)
		}
	}
	return out
}

func (d *desk) flowSidebar() {
	ui.Column().Style(s.Width(leftSidebarWidth), s.Height(s.Fill)).Children(func() {
		ui.Row().Style(s.Padding(12, 10, 8, 10), s.Gap(5), s.Align(s.Center)).Children(func() {
			ui.Column().Style(s.Gap(3), s.Grow(1)).Children(func() {
				ui.Text(L("编排")).Style(s.FontSize(16), s.FontWeight(s.Bold))
				ui.Text(L("脚本 · 输入 · 结果")).Style(s.FontSize(9), s.TextColor(s.Palette.TextMuted))
			})
			// TODO(mygo 1.0): this handler changes d.leftCollapsed, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			iconButtonSmall(iconChevronLeft, L("收起左侧列表")).OnClick(func() {
				d.leftCollapsed = true
			})
		})
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep d.flowSearch in a *ui.Signal and pass it
		ui.TextInput(&d.flowSearch).Placeholder(L("搜索编排名称、说明")).Style(s.Height(32), s.Padding(0, 12, 4, 10)).Label(L("搜索编排"))

		ui.Row().Style(s.Padding(12, 3), s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Text(L("资源包")).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted), s.Grow(1))
			ui.Textf(L("%d 个"), len(d.flows)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			iconButton(iconUpload, L("导入编排包")).OnClick(func() {
				d.importFlowPackage()
			})
			iconButton(iconPlus, L("新建编排")).OnClick(func() {
				d.newFlow()
			})
		})

		saved := d.filteredFlows()
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(saved) == 0 {
			ui.Column().Style(s.Padding(24, 28), s.Gap(8), s.Align(s.Center)).Children(func() {
				// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(s.Width(40), s.Height(40), s.Radius(20), s.Background(s.Palette.Accent.Alpha(0.1)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Icon(iconLayers).Style(s.Width(20), s.Height(20), s.TextColor(s.Palette.Accent))
				})
				ui.Text(L("还没有编排包")).Style(s.FontSize(13), s.FontWeight(s.Bold))
				ui.Text(ternary(strings.TrimSpace(d.flowSearch) != "", L("没有匹配的编排包"), L("把脚本、输入文件和结果路径保存成可复用资源包"))).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center))
			})
		} else {
			d.flowList.Key = func(i int) any { return saved[i].ID }
			d.flowList.Label = func(i int) string { return saved[i].Name }
			// TODO(mygo 1.0): ui.List takes the items and a key in 1.0, not a *ListState: ui.List(items, func(it T) K { … }, func(it T, r ui.ListRow) { … }); what ListState held are the list's methods (.Select, .SelectMany, .FollowEnd, .RowHeight…)
			ui.List(&d.flowList, len(saved), func(i int) {
				d.flowSidebarRow(saved[i])
			}).Style(s.Grow(1), s.Gap(6), s.Padding(10, 12))
		}

		divider()
		ui.Column().Style(s.Padding(12), s.Gap(7)).Children(func() {
			ui.Row().Style(s.Gap(7)).Children(func() {
				primaryIconButton(iconPlus, L("新建编排")).Style(s.Grow(1)).OnClick(func() {
					d.newFlow()
				})
				labeledIconButton(iconUpload, L("导入")).OnClick(func() {
					d.importFlowPackage()
				})
			})
			ui.Text(L("编排只保存执行内容；主机选择和运行记录放在「任务」中。")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.MaxLines(2))
		})
	})
}

func (d *desk) flowSidebarRow(o OrchestrationConfig) {
	active := d.currentFlow == o.ID && d.screen == screenFlow
	used := len(d.flowTasks(o.ID))
	row := ui.Column().Style(s.Padding(10), s.Gap(4), s.Radius(8), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			// TODO(mygo 1.0): .TextColor(ternary(active, s.Palette.Accent, s.Palette.TextMuted)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Icon(iconLayers).Style(s.Width(13), s.Height(13), s.TextColor(ternary(active, s.Palette.Accent, s.Palette.TextMuted)))
			ui.Text(o.Name).Style(s.FontSize(11), s.FontWeight(s.Bold), s.Grow(1), s.SingleLine(true))
		})
		ui.Textf(L("%s · %d 个输入 · %d 个任务"), flowScriptLabel(o.ScriptType), len(o.InputFiles), used).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
		ui.Text(L("更新于 ")+formatWhen(o.UpdatedAt)).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
	})
	// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
	if active {
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Background(s.Palette.Accent.Alpha(0.12)).Border(1, s.Palette.Accent.Alpha(0.4))
	} else if row.Hovered() {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		row.Background(s.Palette.SurfaceHover)
	}
	row.OnClick(func() {
		d.openFlow(o.ID)
	})
	row.PopoverMenu(func(m *ui.Menu) {
		m.Item(L("打开编排包")).OnClick(func() {
			d.openFlow(o.ID)
		})
		m.Item(L("创建任务")).OnClick(func() {
			d.newTaskForFlow(o.ID)
		})
		m.Item(L("导出编排包")).OnClick(func() {
			d.exportFlowByID(o.ID)
		})
		m.Separator()
		m.Item(L("删除编排包")).OnClick(func() {
			d.deleteFlow(o.ID)
		})
	})
}

func (d *desk) flowView() {
	ui.Row().Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.Overflow(s.Clip), s.Padding(16, 20, 18, 20), s.Gap(12)).Children(func() {
		ui.ScrollView().Style(s.Grow(1), s.Height(s.Fill)).TrackScroll(&d.flowScroll).Children(func() {
			ui.Column().Style(s.Gap(12)).Children(func() {
				d.flowSettingsCard()
				d.flowScriptCard()
				d.flowIOCard()
			})
		})
		ui.Column().Style(s.Width(352), s.Height(s.Fill)).Children(func() {
			ui.ScrollView().Style(s.Grow(1), s.Height(s.Fill)).TrackScroll(&d.flowRightScroll).Children(func() {
				ui.Column().Style(s.Gap(12)).Children(func() {
					d.flowResourceCard()
					d.flowUsedByCard()
				})
			})
		})
	})
}

func (d *desk) flowSettingsCard() {
	card(func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
				ui.Text(L("编排设置")).Style(s.FontSize(15), s.FontWeight(s.Bold))
				ui.Text(L("名称、脚本类型和执行身份；保存后作为资源包被任务引用")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if d.flowDraft.ID != "" {
				// TODO(mygo 1.0): .Background(s.Palette.Success.Alpha(0.1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Badge(L("已保存")).Style(s.Background(s.Palette.Success.Alpha(0.1)), s.TextColor(s.Palette.Success))
			}
		})
		ui.Row().Style(s.Gap(10), s.Align(s.End)).Children(func() {
			ui.Field(L("名称"), func() {
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep d.flowDraft.Name in a *ui.Signal and pass it
				ui.TextInput(&d.flowDraft.Name).Placeholder(L("例如：巡检 Web 节点")).Style(s.Height(34)).Label(L("编排名称"))
			}).Style(s.Grow(1))
			ui.Field(L("脚本类型"), func() {
				label := flowScriptLabel(d.flowDraft.ScriptType)
				// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep label in a *ui.Signal and pass it
				sel := ui.Select(&label, []string{"Shell", "Python"}).Label(L("脚本类型")).Style(s.Width(126))
				// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
				if sel.Changed() {
					oldKind := normalizeFlowScriptType(d.flowDraft.ScriptType)
					oldDefault := d.flowDraft.Script == defaultFlowScript(oldKind)
					if label == "Python" {
						d.flowDraft.ScriptType = FlowPython
					} else {
						d.flowDraft.ScriptType = FlowShell
					}
					if oldDefault {
						d.flowDraft.Script = defaultFlowScript(d.flowDraft.ScriptType)
					}
				}
			}).Style(s.Width(126))
			ui.Field(L("执行身份"), func() {
				label := flowRunAsLabel(d.flowDraft.RunAs)
				// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep label in a *ui.Signal and pass it
				sel := ui.Select(&label, []string{L("普通用户"), L("root 执行")}).Label(L("执行身份")).Style(s.Width(136))
				// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
				if sel.Changed() {
					d.flowDraft.RunAs = flowRunAsFromLabel(label)
				}
			}).Style(s.Width(136))
		})
		ui.Field(L("说明（可选）"), func() {
			// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep d.flowDraft.Description in a *ui.Signal and pass it
			ui.TextArea(&d.flowDraft.Description).Placeholder(L("写清这条编排做什么、结果会放在哪里")).Style(s.Height(58)).Label(L("编排说明"))
		})
		ui.Text(L("编排包只包含执行内容，不保存主机选择、并发数或运行结果。")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
	})
}

func (d *desk) flowScriptCard() {
	card(func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
				ui.Text(L("脚本")).Style(s.FontSize(15), s.FontWeight(s.Bold))
				ui.Text(L("手写脚本，输入文件已提前放入本次工作目录")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
			})
			pill(flowScriptLabel(d.flowDraft.ScriptType), s.Palette.Accent)
			// TODO(mygo 1.0): this handler changes d.flowDraft.Script, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			ui.Button(L("填入示例")).OnClick(func() {
				d.flowDraft.Script = defaultFlowScript(d.flowDraft.ScriptType)
			})
		})
		// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep d.flowDraft.Script in a *ui.Signal and pass it
		ui.TextArea(&d.flowDraft.Script).
			Placeholder(ternary(d.flowDraft.ScriptType == FlowPython, L("填写 Python 3 脚本"), L("填写 POSIX Shell 脚本"))).Style(s.Height(258), s.Font("monospace")).Label(L("编排脚本"))

		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Text(L("运行时注入 FLETRA_WORKDIR / FLETRA_RUN_ID / FLETRA_HOST_NAME；加密变量以 FLETRA_SECRET_变量名 环境变量引用")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.Grow(1), s.MaxLines(2))
			// TODO(mygo 1.0): this handler changes d.settingsTab, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			ui.Button(L("管理加密变量")).OnClick(func() {
				d.openSettings()
				d.settingsTab = "secrets"
			})
		})
		ui.Text(L("加密变量只写入本次工作目录的 0600 临时文件，脚本结束后立即删除，不会进入结果物或任务日志。")).Style(s.FontSize(9), s.TextColor(s.Palette.TextMuted))
	})
}

func (d *desk) flowIOCard() {
	card(func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Text(L("传入文件与结果")).Style(s.FontSize(15), s.FontWeight(s.Bold), s.Grow(1))
		})
		ui.Field(L("远端工作目录"), func() {
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep d.flowDraft.RemoteDir in a *ui.Signal and pass it
			ui.TextInput(&d.flowDraft.RemoteDir).Placeholder("/tmp/fletra-orchestrate").Style(s.Height(34), s.Font("monospace")).Label(L("远端工作目录"))
		}).Description(L("每次运行会在该目录下创建一个独立子目录；留空使用 /tmp/fletra-orchestrate。"))
		divider()
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
				ui.Text(L("输入文件")).Style(s.FontSize(12), s.FontWeight(s.Bold))
				ui.Text(L("上传到每台主机的本次工作目录；目录会保留原层级")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
			})
			labeledIconButton(iconUpload, L("选择文件")).OnClick(func() {
				d.pickFlowInputFiles(false)
			})
			labeledIconButton(iconFolder, L("选择文件夹")).OnClick(func() {
				d.pickFlowInputFiles(true)
			})
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(d.flowDraft.InputFiles) == 0 {
			ui.Text(L("尚未选择输入文件，脚本仍可直接运行。")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
		} else {
			ui.ScrollView().Style(s.MaxHeight(104)).Children(func() {
				ui.Column().Style(s.Gap(4)).Children(func() {
					for i, p := range d.flowDraft.InputFiles {
						idx := i
						ui.Row().Style(s.Gap(6), s.Align(s.Center), s.Padding(4, 6), s.Radius(6), s.Background(s.Palette.Background)).Children(func() {
							ui.Icon(iconFile).Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted))
							ui.Text(p).Style(s.Font("monospace"), s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.Grow(1), s.SingleLine(true))
							// TODO(mygo 1.0): this handler changes d.flowDraft.InputFiles, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
							iconButtonSmall(iconX, L("移除输入文件")).OnClick(func() {
								d.flowDraft.InputFiles = append(d.flowDraft.InputFiles[:idx], d.flowDraft.InputFiles[idx+1:]...)
							})
						})
					}
				})
			})
		}
		divider()
		ui.Field(L("输出文件或目录（可选，每行一个）"), func() {
			// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep d.flowArtifactText in a *ui.Signal and pass it
			ui.TextArea(&d.flowArtifactText).
				Placeholder(L("留空只执行\n示例：./dist/app.zip\n      ./reports/release.tar.gz")).Style(s.Height(78), s.Font("monospace"))

		}).Description(L("留空只执行脚本，不生成结果物。填写后只收集这些文件或目录；脚本可自行打包成一个文件，单个结果会原样保留，多个结果会合并为 ZIP。stdout/stderr 只写入编排日志，不再放进结果。"))
	})
}

func (d *desk) pickFlowInputFiles(folder bool) {
	go func() {
		defer d.recoverBackground("ui_flows")
		opts := mygo.OpenDialogOptions{Parent: d.win, Title: L("选择输入文件"), Multiple: true}
		if folder {
			opts = mygo.OpenDialogOptions{Parent: d.win, Title: L("选择输入文件夹"), Directory: true}
		}
		paths, err := mygo.Dialog.Open(opts)
		if err != nil {
			d.update(func() { d.toastErr(err.Error()) })
			return
		}
		if len(paths) == 0 {
			return
		}
		d.update(func() {
			for _, p := range paths {
				exists := false
				for _, old := range d.flowDraft.InputFiles {
					if old == p {
						exists = true
						break
					}
				}
				if !exists {
					d.flowDraft.InputFiles = append(d.flowDraft.InputFiles, p)
				}
			}
		})
	}()
}

func (d *desk) flowResourceCard() {
	card(func() {
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
				ui.Text(L("编排资源包")).Style(s.FontSize(15), s.FontWeight(s.Bold))
				ui.Text(L("只保存执行内容，可导出给别人复用")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
			})
			pill(flowScriptLabel(d.flowDraft.ScriptType), s.Palette.Accent)
		})
		summary := fmt.Sprintf(L("%d 个输入文件 · "), len(d.flowDraft.InputFiles))
		if len(d.flowDraft.ArtifactPaths) == 0 {
			summary += L("只执行，不收集结果")
		} else {
			summary += fmt.Sprintf(L("%d 个结果路径"), len(d.flowDraft.ArtifactPaths))
		}
		ui.Text(summary).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		ui.Text(L("执行身份：")+flowRunAsLabel(d.flowDraft.RunAs)).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if strings.TrimSpace(d.flowDraft.Description) != "" {
			ui.Text(d.flowDraft.Description).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.MaxLines(3))
		}
		divider()
		ui.Row().Style(s.Gap(8)).Children(func() {
			labeledIconButton(iconDownload, L("导出编排包")).OnClick(func() {
				d.exportCurrentFlow()
			})
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … }) (left as it is: the if has an init, an else, or leaves the function)
			if primaryIconButton(iconPlay, L("创建任务")).Clicked() {
				if d.flowDraft.ID == "" {
					d.toastErr(L("请先保存编排包"))
					return
				}
				d.newTaskForFlow(d.flowDraft.ID)
			}
		})
		ui.Text(L("导出包含脚本、说明、执行身份、输入文件和结果路径；不包含主机选择。")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.MaxLines(3))
	})
}

func (d *desk) flowUsedByCard() {
	card(func() {
		tasks := d.flowTasks(d.flowDraft.ID)
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
				ui.Text(L("引用此编排包的任务")).Style(s.FontSize(15), s.FontWeight(s.Bold))
				ui.Textf(L("%d 个任务保存了各自的主机选择"), len(tasks)).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
			})
			// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Badge(fmt.Sprintf("%d", len(tasks))).Style(s.Background(s.Palette.Accent.Alpha(0.1)), s.TextColor(s.Palette.Accent))
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(tasks) == 0 {
			ui.Text(L("还没有任务引用这个编排包。创建任务后，选择主机即可重复运行。")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.MaxLines(3))
			return
		}
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, task := range tasks {
			task := task
			row := ui.Row().Style(s.Padding(8, 9), s.Gap(6), s.Align(s.Center), s.Radius(7), s.Background(s.Palette.Background)).Children(func() {
				ui.Icon(iconPlay).Style(s.Width(12), s.Height(12), s.TextColor(s.Palette.TextMuted))
				ui.Column().Style(s.Gap(1), s.Grow(1)).Children(func() {
					ui.Text(task.Name).Style(s.FontSize(11), s.FontWeight(s.Bold), s.SingleLine(true))
					ui.Textf(L("%d 台 · %s"), d.taskTargetCount(task), taskLastRunText(task)).Style(s.FontSize(9), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
				})
			})
			// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
			if row.Hovered() {
				// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
				row.Background(s.Palette.SurfaceHover)
			}
			row.OnClick(func() {
				d.openTask(task.ID)
			})
		}
	})
}
