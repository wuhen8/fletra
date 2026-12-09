package ui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo"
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

func (d *desk) flowSidebar(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Width(leftSidebarWidth).FillHeight().Children(func() {
		ui.Row(c).Padding(12, 10, 8, 10).Gap(5).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Gap(3).Grow(1).Children(func() {
				ui.Text(c, L("编排")).FontSize(16).Bold()
				ui.Text(c, L("脚本 · 输入 · 结果")).FontSize(9).TextColor(t.TextMuted)
			})
			if iconButtonSmall(c, iconChevronLeft, L("收起左侧列表")).Clicked() {
				d.leftCollapsed = true
			}
		})
		ui.TextInput(c, &d.flowSearch).Height(32).Placeholder(L("搜索编排名称、说明")).Label(L("搜索编排")).Padding(0, 12, 4, 10)

		ui.Row(c).Padding(12, 3).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, L("资源包")).FontSize(10).Bold().TextColor(t.TextMuted).Grow(1)
			ui.Textf(c, L("%d 个"), len(d.flows)).FontSize(11).TextColor(t.TextMuted)
			if iconButton(c, iconUpload, L("导入编排包")).Clicked() {
				d.importFlowPackage()
			}
			if iconButton(c, iconPlus, L("新建编排")).Clicked() {
				d.newFlow()
			}
		})

		saved := d.filteredFlows()
		if len(saved) == 0 {
			ui.Column(c).Padding(24, 28).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Row(c).Size(40, 40).Radius(20).Background(t.Accent.Alpha(0.1)).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					ui.Icon(c, iconLayers).Size(20, 20).TextColor(t.Accent)
				})
				ui.Text(c, L("还没有编排包")).FontSize(13).Bold()
				ui.Text(c, ternary(strings.TrimSpace(d.flowSearch) != "", L("没有匹配的编排包"), L("把脚本、输入文件和结果路径保存成可复用资源包"))).FontSize(10).TextColor(t.TextMuted).TextAlign(ui.Center)
			})
		} else {
			d.flowList.Key = func(i int) any { return saved[i].ID }
			d.flowList.Label = func(i int) string { return saved[i].Name }
			ui.List(c, &d.flowList, len(saved), func(i int) {
				d.flowSidebarRow(c, saved[i])
			}).Grow(1).Gap(6).Padding(10, 12)
		}

		divider(c)
		ui.Column(c).Padding(12).Gap(7).Children(func() {
			ui.Row(c).Gap(7).Children(func() {
				if primaryIconButton(c, iconPlus, L("新建编排")).Grow(1).Clicked() {
					d.newFlow()
				}
				if labeledIconButton(c, iconUpload, L("导入")).Clicked() {
					d.importFlowPackage()
				}
			})
			ui.Text(c, L("编排只保存执行内容；主机选择和运行记录放在「任务」中。")).FontSize(10).TextColor(t.TextMuted).MaxLines(2)
		})
	})
}

func (d *desk) flowSidebarRow(c *ui.Context, o OrchestrationConfig) {
	t := c.Theme()
	active := d.currentFlow == o.ID && d.screen == screenFlow
	used := len(d.flowTasks(o.ID))
	row := ui.Column(c).Padding(10).Gap(4).Radius(8).Background(t.Background).Border(1, t.Border).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, iconLayers).Size(13, 13).TextColor(ternary(active, t.Accent, t.TextMuted))
			ui.Text(c, o.Name).FontSize(11).Bold().Grow(1).SingleLine()
		})
		ui.Text(c, fmt.Sprintf(L("%s · %d 个输入 · %d 个任务"), flowScriptLabel(o.ScriptType), len(o.InputFiles), used)).FontSize(10).TextColor(t.TextMuted).SingleLine()
		ui.Text(c, L("更新于 ")+formatWhen(o.UpdatedAt)).FontSize(10).TextColor(t.TextMuted).SingleLine()
	})
	if active {
		row.Background(t.Accent.Alpha(0.12)).Border(1, t.Accent.Alpha(0.4))
	} else if row.Hovered() {
		row.Background(t.SurfaceHover)
	}
	if row.Clicked() {
		d.openFlow(o.ID)
	}
	row.PopoverMenu(func(m *ui.Menu) {
		if m.Item(L("打开编排包")).Chosen() {
			d.openFlow(o.ID)
		}
		if m.Item(L("创建任务")).Chosen() {
			d.newTaskForFlow(o.ID)
		}
		if m.Item(L("导出编排包")).Chosen() {
			d.exportFlowByID(o.ID)
		}
		m.Separator()
		if m.Item(L("删除编排包")).Chosen() {
			d.deleteFlow(o.ID)
		}
	})
}

func flowLastStatusKey(v string) string {
	switch v {
	case "success":
		return "done"
	case "partial":
		return "error"
	case "stopped":
		return "stopped"
	default:
		return "waiting"
	}
}

func (d *desk) flowView(c *ui.Context) {
	ui.Row(c).Grow(1).FillWidth().FillHeight().Clip().Padding(16, 20, 18, 20).Gap(12).Children(func() {
		ui.Scroll(c).Grow(1).FillHeight().TrackScroll(&d.flowScroll).Children(func() {
			ui.Column(c).Gap(12).Children(func() {
				d.flowSettingsCard(c)
				d.flowScriptCard(c)
				d.flowIOCard(c)
			})
		})
		ui.Column(c).Width(352).FillHeight().Children(func() {
			ui.Scroll(c).Grow(1).FillHeight().TrackScroll(&d.flowRightScroll).Children(func() {
				ui.Column(c).Gap(12).Children(func() {
					d.flowResourceCard(c)
					d.flowUsedByCard(c)
				})
			})
		})
	})
}

func (d *desk) flowSettingsCard(c *ui.Context) {
	t := c.Theme()
	card(c, func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Gap(2).Grow(1).Children(func() {
				ui.Text(c, L("编排设置")).FontSize(15).Bold()
				ui.Text(c, L("名称、脚本类型和执行身份；保存后作为资源包被任务引用")).FontSize(10).TextColor(t.TextMuted)
			})
			if d.flowDraft.ID != "" {
				ui.Badge(c, L("已保存")).Background(t.Success.Alpha(0.1)).TextColor(t.Success)
			}
		})
		ui.Row(c).Gap(10).AlignItems(ui.End).Children(func() {
			ui.Field(c, L("名称"), func() {
				ui.TextInput(c, &d.flowDraft.Name).Height(34).Placeholder(L("例如：巡检 Web 节点")).Label(L("编排名称"))
			}).Grow(1)
			ui.Field(c, L("脚本类型"), func() {
				label := flowScriptLabel(d.flowDraft.ScriptType)
				sel := ui.Select(c, &label, []string{"Shell", "Python"}).Label(L("脚本类型")).Width(126)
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
			}).Width(126)
			ui.Field(c, L("执行身份"), func() {
				label := flowRunAsLabel(d.flowDraft.RunAs)
				sel := ui.Select(c, &label, []string{L("普通用户"), L("root 执行")}).Label(L("执行身份")).Width(136)
				if sel.Changed() {
					d.flowDraft.RunAs = flowRunAsFromLabel(label)
				}
			}).Width(136)
		})
		ui.Field(c, L("说明（可选）"), func() {
			ui.TextArea(c, &d.flowDraft.Description).Height(58).Placeholder(L("写清这条编排做什么、结果会放在哪里")).Label(L("编排说明"))
		})
		ui.Text(c, L("编排包只包含执行内容，不保存主机选择、并发数或运行结果。")).FontSize(10).TextColor(t.TextMuted)
	})
}

func (d *desk) flowScriptCard(c *ui.Context) {
	t := c.Theme()
	card(c, func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Gap(2).Grow(1).Children(func() {
				ui.Text(c, L("脚本")).FontSize(15).Bold()
				ui.Text(c, L("手写脚本，输入文件已提前放入本次工作目录")).FontSize(10).TextColor(t.TextMuted)
			})
			pill(c, flowScriptLabel(d.flowDraft.ScriptType), t.Accent)
			if ui.Button(c, L("填入示例")).Clicked() {
				d.flowDraft.Script = defaultFlowScript(d.flowDraft.ScriptType)
			}
		})
		ui.TextArea(c, &d.flowDraft.Script).Height(258).Label(L("编排脚本")).Font("monospace").
			Placeholder(ternary(d.flowDraft.ScriptType == FlowPython, L("填写 Python 3 脚本"), L("填写 POSIX Shell 脚本")))
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, L("运行时注入 FLETRA_WORKDIR / FLETRA_RUN_ID / FLETRA_HOST_NAME；加密变量以 FLETRA_SECRET_变量名 环境变量引用")).FontSize(10).TextColor(t.TextMuted).Grow(1).MaxLines(2)
			if ui.Button(c, L("管理加密变量")).Clicked() {
				d.openSettings()
				d.settingsTab = "secrets"
			}
		})
		ui.Text(c, L("加密变量只写入本次工作目录的 0600 临时文件，脚本结束后立即删除，不会进入结果物或任务日志。")).FontSize(9).TextColor(t.TextMuted)
	})
}

func (d *desk) flowIOCard(c *ui.Context) {
	t := c.Theme()
	card(c, func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, L("传入文件与结果")).FontSize(15).Bold().Grow(1)
		})
		ui.Field(c, L("远端工作目录"), func() {
			ui.TextInput(c, &d.flowDraft.RemoteDir).Height(34).Placeholder("/tmp/fletra-orchestrate").
				Label(L("远端工作目录")).Font("monospace")
		}).Description(L("每次运行会在该目录下创建一个独立子目录；留空使用 /tmp/fletra-orchestrate。"))
		divider(c)
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Gap(2).Grow(1).Children(func() {
				ui.Text(c, L("输入文件")).FontSize(12).Bold()
				ui.Text(c, L("上传到每台主机的本次工作目录；目录会保留原层级")).FontSize(10).TextColor(t.TextMuted)
			})
			if labeledIconButton(c, iconUpload, L("选择文件")).Clicked() {
				d.pickFlowInputFiles(false)
			}
			if labeledIconButton(c, iconFolder, L("选择文件夹")).Clicked() {
				d.pickFlowInputFiles(true)
			}
		})
		if len(d.flowDraft.InputFiles) == 0 {
			ui.Text(c, L("尚未选择输入文件，脚本仍可直接运行。")).FontSize(10).TextColor(t.TextMuted)
		} else {
			ui.Scroll(c).MaxHeight(104).Children(func() {
				ui.Column(c).Gap(4).Children(func() {
					for i, p := range d.flowDraft.InputFiles {
						idx := i
						ui.Row(c).Gap(6).AlignItems(ui.Center).Padding(4, 6).Radius(6).Background(t.Background).Children(func() {
							ui.Icon(c, iconFile).Size(12, 12).TextColor(t.TextMuted)
							ui.Text(c, p).Font("monospace").FontSize(10).TextColor(t.TextMuted).Grow(1).SingleLine()
							if iconButtonSmall(c, iconX, L("移除输入文件")).Clicked() {
								d.flowDraft.InputFiles = append(d.flowDraft.InputFiles[:idx], d.flowDraft.InputFiles[idx+1:]...)
							}
						})
					}
				})
			})
		}
		divider(c)
		ui.Field(c, L("输出文件或目录（可选，每行一个）"), func() {
			ui.TextArea(c, &d.flowArtifactText).Height(78).Font("monospace").
				Placeholder(L("留空只执行\n示例：./dist/app.zip\n      ./reports/release.tar.gz"))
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

func (d *desk) flowResourceCard(c *ui.Context) {
	t := c.Theme()
	card(c, func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Gap(2).Grow(1).Children(func() {
				ui.Text(c, L("编排资源包")).FontSize(15).Bold()
				ui.Text(c, L("只保存执行内容，可导出给别人复用")).FontSize(10).TextColor(t.TextMuted)
			})
			pill(c, flowScriptLabel(d.flowDraft.ScriptType), t.Accent)
		})
		summary := fmt.Sprintf(L("%d 个输入文件 · "), len(d.flowDraft.InputFiles))
		if len(d.flowDraft.ArtifactPaths) == 0 {
			summary += L("只执行，不收集结果")
		} else {
			summary += fmt.Sprintf(L("%d 个结果路径"), len(d.flowDraft.ArtifactPaths))
		}
		ui.Text(c, summary).FontSize(11).TextColor(t.TextMuted)
		ui.Text(c, L("执行身份：")+flowRunAsLabel(d.flowDraft.RunAs)).FontSize(10).TextColor(t.TextMuted)
		if strings.TrimSpace(d.flowDraft.Description) != "" {
			ui.Text(c, d.flowDraft.Description).FontSize(10).TextColor(t.TextMuted).MaxLines(3)
		}
		divider(c)
		ui.Row(c).Gap(8).Children(func() {
			if labeledIconButton(c, iconDownload, L("导出编排包")).Clicked() {
				d.exportCurrentFlow()
			}
			if primaryIconButton(c, iconPlay, L("创建任务")).Clicked() {
				if d.flowDraft.ID == "" {
					d.toastErr(L("请先保存编排包"))
					return
				}
				d.newTaskForFlow(d.flowDraft.ID)
			}
		})
		ui.Text(c, L("导出包含脚本、说明、执行身份、输入文件和结果路径；不包含主机选择。")).FontSize(10).TextColor(t.TextMuted).MaxLines(3)
	})
}

func (d *desk) flowUsedByCard(c *ui.Context) {
	t := c.Theme()
	card(c, func() {
		tasks := d.flowTasks(d.flowDraft.ID)
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Gap(2).Grow(1).Children(func() {
				ui.Text(c, L("引用此编排包的任务")).FontSize(15).Bold()
				ui.Textf(c, L("%d 个任务保存了各自的主机选择"), len(tasks)).FontSize(10).TextColor(t.TextMuted)
			})
			ui.Badge(c, fmt.Sprintf("%d", len(tasks))).Background(t.Accent.Alpha(0.1)).TextColor(t.Accent)
		})
		if len(tasks) == 0 {
			ui.Text(c, L("还没有任务引用这个编排包。创建任务后，选择主机即可重复运行。")).FontSize(10).TextColor(t.TextMuted).MaxLines(3)
			return
		}
		for _, task := range tasks {
			task := task
			row := ui.Row(c).Padding(8, 9).Gap(6).AlignItems(ui.Center).Radius(7).Background(t.Background).Children(func() {
				ui.Icon(c, iconPlay).Size(12, 12).TextColor(t.TextMuted)
				ui.Column(c).Gap(1).Grow(1).Children(func() {
					ui.Text(c, task.Name).FontSize(11).Bold().SingleLine()
					ui.Textf(c, L("%d 台 · %s"), d.taskTargetCount(task), taskLastRunText(task)).FontSize(9).TextColor(t.TextMuted).SingleLine()
				})
			})
			if row.Hovered() {
				row.Background(t.SurfaceHover)
			}
			if row.Clicked() {
				d.openTask(task.ID)
			}
		}
	})
}
