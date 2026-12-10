package ui

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wuhen8/fletra/internal/auth"
	"github.com/wuhen8/fletra/internal/hostproto"
)

func (d *desk) openBatch(tab int) {
	d.screen = screenBatch
	d.ensureBatchTab()
	if d.batchRunning {
		return
	}
	d.batchTab = tab
	d.batchKind = []string{"login", "exec", "upload"}[tab]
	d.prepareBatch(d.selectedIDs(), d.batchKind)
}

func (d *desk) prepareBatch(ids []string, kind string) {
	d.batchKind = kind
	trimmed := d.sshOnlyIDs(ids)
	if len(trimmed) != len(ids) {
		d.toast(L("Telnet、串口、FTP 与 Agent 主机不参与批量操作"))
	}
	ids = trimmed
	d.batchOrder = append([]string(nil), ids...)
	d.batch = map[string]*batchHostState{}
	for _, id := range ids {
		d.batch[id] = &batchHostState{ID: id, Status: "waiting"}
	}
	d.batchDone = 0
	d.batchTotal = len(ids)
	// TODO(mygo 1.0): listState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
	d.batchList = listState{}
	d.batchStarted = time.Now()
	if kind == "exec" {
		d.batchRunID = "batch-" + nextExecLogID()
	} else {
		d.batchRunID = ""
	}
}

func (d *desk) batchView() {
	if len(d.batchOrder) == 0 && !d.batchRunning {
		d.batchEmpty()
		return
	}
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(18, 22, 16, 22), style.Gap(12)).Children(func() {
		ui.Row().Style(style.Gap(10), style.Align(style.Center)).Children(func() {
			// TODO(mygo 1.0): ui.Segmented takes a signal in 1.0, not a pointer: keep d.batchTab in a *ui.Signal and pass it
			seg := ui.Segmented(bindInt(&d.batchTab), L("批量登录"), L("批量执行"), L("批量上传")).Label(L("批量操作"))
			seg.Disabled(d.batchRunning)
			seg.OnChange(func() { d.invalidate() })
			d.batchGroupPicker(180)
			ui.Row().Style(style.Grow(1))
			ui.Textf(L("%d 台主机"), len(d.batchOrder)).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
		})

		switch d.batchTab {
		case 1:
			d.batchExecForm()
		case 2:
			d.batchUploadForm()
		default:
			d.batchLoginForm()
		}

		card(func() {
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				ui.Text(L("结果")).Style(style.FontSize(14), style.FontWeight(style.Bold))
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if d.batchTotal > 0 {
					ui.Textf("%d / %d", d.batchDone, d.batchTotal).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
				}
				ui.Row().Style(style.Grow(1))
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if d.batchRunning {
					ui.Text(L("进行中")).Style(style.FontSize(11), style.TextColor(style.Palette.Warning))
				}
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if d.batchTotal > 0 {
				v := float64(d.batchDone) / float64(d.batchTotal)
				if d.batchRunning && v < 0.02 {
					v = -1
				}
				ui.ProgressBar(v).Label(d.batchProgressLabel())
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if len(d.batchOrder) == 0 {
				ui.Text(L("没有可显示的结果。")).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
				return
			}
			d.batchList.Key = func(i int) any { return d.batchOrder[i] }
			d.batchList.Label = func(i int) string { return hostSummaryOr(d, d.batchOrder[i]).Name }
			d.batchList.FollowEnd = true
			// TODO(mygo 1.0): ui.List takes the items and a key in 1.0, not a *ListState: ui.List(items, func(it T) K { … }, func(it T, r ui.ListRow) { … }); what ListState held are the list's methods (.Select, .SelectMany, .FollowEnd, .RowHeight…)
			listView(d, "batch", &d.batchList, len(d.batchOrder), func(i int) {
				d.batchRow(d.batchOrder[i])
			}).Style(style.Grow(1), style.Gap(8), style.Padding(2))
		}).Style(style.Grow(1))
	})
}

func (d *desk) batchEmpty() {
	ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Padding(24)).Children(func() {
		ui.Column().Style(style.Width(style.Fill), style.Height(style.Fill), style.Align(style.Center), style.Justify(style.Center), style.Gap(12)).Children(func() {
			// TODO(mygo 1.0): .Background(style.Palette.Accent.Alpha(0.1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(style.Width(52), style.Height(52), style.Radius(26), style.Background(style.Palette.Accent.Alpha(0.1)), style.Align(style.Center), style.Justify(style.Center)).Children(func() {
				ui.Icon(iconLayers).Style(style.Width(25), style.Height(25), style.TextColor(style.Palette.Accent))
			})
			ui.Text(L("先选择要操作的主机")).Style(style.FontSize(18), style.FontWeight(style.Bold))
			ui.Text(L("在左侧用 ⌘/Ctrl 点击选择主机或分组后，再使用批量登录、批量执行或批量上传。")).Style(style.FontSize(12), style.TextColor(style.Palette.TextMuted))
			ui.Row().Style(style.Gap(8), style.Align(style.End)).Children(func() {
				d.batchGroupPicker(200)
				primaryIconButton(iconCheck, L("全选所有主机")).OnClick(func() {
					for _, h := range d.hosts {
						d.selection.Add(h.ID)
					}
					d.prepareBatch(d.selectedIDs(), d.batchKind)
				})
				ui.Button(L("返回总览")).OnClick(func() {
					d.goOverview()
				})
			})
		})
	})
}

func (d *desk) batchGroupPicker(width float32) {
	groups := d.hostGroups()
	opts := []string{L("按分组加入…")}
	opts = append(opts, groups...)
	choice := d.batchGroupPick
	if choice == "" || !containsOption(opts, choice) {
		choice = opts[0]
	}
	// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep choice in a *ui.Signal and pass it
	// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	selectValue(choice, opts, func(v string) {
		choice = v
		if choice == opts[0] {
			return
		}
		d.batchGroupPick = choice
		n := d.selectGroup(choice)
		if n == 0 {
			d.toastErr(L("该分组没有主机"))
			d.invalidate()
			return
		}
		d.toast(fmt.Sprintf(L("已加入分组「%s」的 %d 台主机"), choice, n))
		kind := d.batchKind
		if kind == "" {
			kind = "login"
		}
		d.prepareBatch(d.selectedIDs(), kind)
		d.invalidate()
	}).Label(L("分组")).Style(style.Width(width)).Disabled(d.batchRunning)
}

func containsOption(list []string, value string) bool {
	for _, v := range list {
		if v == value {
			return true
		}
	}
	return false
}

func (d *desk) batchLoginForm() {
	card(func() {
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Column().Style(style.Gap(2), style.Grow(1)).Children(func() {
				ui.Text(L("批量登录")).Style(style.FontSize(14), style.FontWeight(style.Bold))
				ui.Text(L("每台主机按自己的认证配置登录；未单独指定的密码或密钥自动回退到默认凭据（若已设置）。")).
					Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if !d.batchRunning {
				primaryIconButton(iconPlug, L("开始批量登录")).OnClick(func() {
					d.startBatchLogin()
				})
			} else {
				ui.Button(L("停止")).OnClick(func() {
					d.stopBatch()
				})
			}
		})
		ui.Row().Style(style.Gap(12), style.Align(style.End)).Children(func() {
			opt := authModeChoiceLabel(d.batchAuthMode)
			ui.Field(L("本次认证方式"), func() {
				// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep opt in a *ui.Signal and pass it
				// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				selectValue(opt, []string{L("按主机配置"), L("自动（已配置凭据）"), L("仅密码"), L("仅密钥")}, func(v string) {
					opt = v
					d.batchAuthMode = authModeChoice(opt)
				}).Label(L("本次认证方式"))
			}).Style(style.Width(220))
			ui.Field(L("本次密码（可选）"), func() {
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep d.batchPassword in a *ui.Signal and pass it
				ui.TextInput(bindStr(&d.batchPassword)).Password(true).
					Placeholder(L("输入一个密码，统一用于这批主机")).Style(style.Height(34)).
					Label(L("本次密码"))
			}).Style(style.Grow(1))
		})
		ui.Text(L("本次密码只用于这次批量登录，不会写入任何主机或凭据库；留空则使用每台主机已保存的密码或默认凭据。")).
			Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted))
		d.selectionChips()
	})
}

func authModeChoiceLabel(mode string) string {
	switch mode {
	case AuthPassword:
		return L("仅密码")
	case AuthKey:
		return L("仅密钥")
	case AuthAuto:
		return L("自动（已配置凭据）")
	default:
		return L("按主机配置")
	}
}

func authModeChoice(label string) string {
	switch {
	case labelIs(label, "自动（已配置凭据）"):
		return AuthAuto
	case labelIs(label, "仅密码"):
		return AuthPassword
	case labelIs(label, "仅密钥"):
		return AuthKey
	default:
		return ""
	}
}

func (d *desk) batchExecForm() {
	card(func() {
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Column().Style(style.Gap(2), style.Grow(1)).Children(func() {
				ui.Text(L("批量执行")).Style(style.FontSize(14), style.FontWeight(style.Bold))
				ui.Text(L("同一条 Shell 命令在每台主机上并行执行，输出按主机分开显示。")).
					Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if !d.batchRunning {
				primaryIconButton(iconPlay, L("运行命令")).OnClick(func() {
					d.startBatchExec()
				})
			} else {
				ui.Button(L("停止")).OnClick(func() {
					d.stopBatch()
				})
			}
		})
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Text(L("执行身份")).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
			mode := L("普通用户执行")
			if d.batchExecAs == ExecAsRoot {
				mode = L("root 执行")
			}
			// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep mode in a *ui.Signal and pass it
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			selectValue(mode, []string{L("普通用户执行"), L("root 执行")}, func(v string) {
				mode = v
				if mode == L("root 执行") {
					d.batchExecAs = ExecAsRoot
				} else {
					d.batchExecAs = ExecAsUser
				}
			}).Label(L("批量执行身份")).Style(style.Width(180))
			ui.Row().Style(style.Grow(1))
			ui.Text(L("登录用户是 root 时直接执行；普通用户需要已保存 root 执行密码，用 su 提权")).Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted))
		})
		// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep d.execCommand in a *ui.Signal and pass it
		ui.TextArea(bindStr(&d.execCommand)).Placeholder(L("例如：uname -a && df -h")).Style(style.Height(86), style.Font("monospace")).Label(L("命令"))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if groups := d.hostGroups(); len(groups) > 0 && !d.batchRunning {
			ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
				ui.Text(L("按分组选择")).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
				opt := d.groupPick
				placeholder := L("选择分组")
				if opt == "" {
					opt = placeholder
				}
				// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep opt in a *ui.Signal and pass it
				// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
				selectValue(opt, append([]string{placeholder}, groups...), func(v string) {
					opt = v
					if opt == placeholder {
						d.groupPick = ""
						d.invalidate()
						return
					}
					d.groupPick = opt
					d.selectGroup(opt)
					d.prepareBatch(d.selectedIDs(), "exec")
					d.toast(fmt.Sprintf(L("已选中分组「%s」，可直接运行"), opt))
					d.invalidate()
				}).Label(L("按分组选择")).Style(style.Width(180))
				ui.Button(L("选中整组")).OnClick(func() {
					if d.groupPick == "" {
						d.toastErr(L("请先选择分组"))
					} else {
						d.selectGroup(d.groupPick)
						d.prepareBatch(d.selectedIDs(), "exec")
					}
				})
				ui.Row().Style(style.Grow(1))
				ui.Textf(L("当前 %d 台"), len(d.batchOrder)).Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted))
			})
		}
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Textf(L("将在 %d 台主机上运行"), len(d.batchOrder)).Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted))
			ui.Row().Style(style.Grow(1))
			// TODO(mygo 1.0): this handler changes d.execCommand, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			ui.Button(L("填入示例")).OnClick(func() {
				d.execCommand = "uname -a && uptime"
			})
		})
		d.selectionChips()
	})
}

func (d *desk) batchUploadForm() {
	card(func() {
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Column().Style(style.Gap(2), style.Grow(1)).Children(func() {
				ui.Text(L("批量上传")).Style(style.FontSize(14), style.FontWeight(style.Bold))
				ui.Text(L("把同一批本地文件或整个目录上传到每台主机的远端目录。")).
					Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if !d.batchRunning {
				primaryIconButton(iconUpload, L("开始上传")).OnClick(func() {
					d.startBatchUpload()
				})
			} else {
				ui.Button(L("停止")).OnClick(func() {
					d.stopBatch()
				})
			}
		})
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			ui.Text(L("远端目录")).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted), style.Width(64))
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep d.uploadDir in a *ui.Signal and pass it
			ui.TextInput(bindStr(&d.uploadDir)).Placeholder(".").Style(style.Height(34), style.Font("monospace"), style.Grow(1)).Label(L("远端目录"))
		})
		// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep d.batchOverwrite in a *ui.Signal and pass it
		ui.Checkbox(bindBool(&d.batchOverwrite), L("覆盖远端同名文件")).Disabled(d.batchRunning)
		ui.Text(L("不勾选时，远端已存在同名目标的主机会停止上传并标错，不会覆盖。")).
			Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted))
		ui.Row().Style(style.Gap(6)).Children(func() {
			labeledIconButton(iconUpload, L("选择文件")).OnClick(func() {
				d.pickBatchUploadPaths(false)
			})
			labeledIconButton(iconFolder, L("选择文件夹")).OnClick(func() {
				d.pickBatchUploadPaths(true)
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if len(d.uploadPaths) > 0 {
				// TODO(mygo 1.0): this handler changes d.uploadPaths, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				ui.Button(L("清空")).OnClick(func() {
					d.uploadPaths = nil
				})
			}
			ui.Row().Style(style.Grow(1))
			ui.Textf(L("%d 个本地路径"), len(d.uploadPaths)).Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted))
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(d.uploadPaths) == 0 {
			ui.Text(L("尚未选择本地文件。")).Style(style.FontSize(11), style.TextColor(style.Palette.TextMuted))
		} else {
			d.scrollPane("ui_batch.go:1").Style(style.MaxHeight(96)).Children(func() {
				ui.Column().Style(style.Gap(4)).Children(func() {
					for i, p := range d.uploadPaths {
						idx := i
						ui.Row().Style(style.Gap(6), style.Align(style.Center), style.Padding(4, 6), style.Radius(6), style.Background(style.Palette.
							Background)).Children(func() {
							ui.Icon(iconFile).Style(style.Width(13), style.Height(13), style.TextColor(style.Palette.TextMuted))
							ui.Text(p).Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted), style.Grow(1), style.SingleLine(true))
							iconButtonSmall(iconX, L("移除")).OnClick(func() {
								d.uploadPaths = append(d.uploadPaths[:idx], d.uploadPaths[idx+1:]...)
							})
						})
					}
				})
			})
		}
		d.selectionChips()
	})
}

func (d *desk) selectionChips() {
	hosts := d.selectedHosts()
	if len(hosts) == 0 {
		return
	}
	names := make([]string, 0, len(hosts))
	for i, h := range hosts {
		if i >= 5 {
			names = append(names, fmt.Sprintf(L("等 %d 台"), len(hosts)))
			break
		}
		names = append(names, h.Name)
	}
	ui.Text(strings.Join(names, " · ")).Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
}

func (d *desk) batchProgressLabel() string {
	switch d.batchKind {
	case "exec":
		return L("已完成主机")
	case "upload":
		return L("已上传主机")
	default:
		return L("已登录主机")
	}
}

func (d *desk) batchRow(id string) {
	h := hostSummaryOr(d, id)
	bs := d.batch[id]
	if bs == nil {
		bs = &batchHostState{ID: id, Status: "waiting"}
	}
	el := cardFlat(func() {
		ui.Row().Style(style.Gap(8), style.Align(style.Center)).Children(func() {
			statusDot(bs.Status, 8)
			ui.Column().Style(style.Gap(1), style.Grow(1)).Children(func() {
				ui.Row().Style(style.Gap(6), style.Align(style.Center)).Children(func() {
					ui.Text(h.Name).Style(style.FontSize(12), style.FontWeight(style.Bold), style.SingleLine(true))
					if bs.Status != "waiting" {
						sc := statusColor(bs.Status)
						if bs.Status == "exit" && bs.ExitCode != 0 {
							sc = style.Palette.Danger
						}
						pill(batchStatusText(bs), sc)
					}
				})
				ui.Text(hostLogin(h)).Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted), style.SingleLine(true))
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if bs.Auth != "" {
				ui.Text(bs.Auth).Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted))
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if bs.LatencyMs > 0 {
				ui.Textf("%d ms", bs.LatencyMs).Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted))
			}
			ui.Button(L("打开")).OnClick(func() {
				d.openHost(id)
			})
			if !d.batchRunning {
				iconButton(iconTrash, L("删除这台主机")).OnClick(func() {
					d.confirmDeleteHosts([]string{id})
				})
			}
		})

		// TODO(mygo 1.0): this switch runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		switch d.batchKind {
		case "login":
			if bs.Err != "" {
				ui.Text(bs.Err).Style(style.FontSize(11), style.TextColor(style.Palette.Danger)).Selectable()
			} else if bs.Status == "ok" {
				ui.Text(L("认证成功")+ternary(bs.ServerVersion != "", " · "+bs.ServerVersion, "")).Style(style.FontSize(11), style.TextColor(style.Palette.Success))
			}
			if bs.HostKeyChanged {
				ui.Button(L("信任新指纹并重试")).OnClick(func() {
					d.trustHost(id)
					d.startBatchLoginOne(id)
				})
			}
		case "exec":
			if bs.Output != "" {
				d.scrollPane("ui_batch.go:2").Style(style.Height(150), style.Padding(8), style.Radius(6), style.Background(style.Palette.Background)).Children(func() {
					ui.Text(bs.Output).Style(style.Font("monospace"), style.FontSize(11), style.LineHeight(1.5)).Selectable()
				})
			} else if bs.StdErr != "" {
				// TODO(mygo 1.0): .Background(style.Palette.Danger.Alpha(0.06)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				d.scrollPane("ui_batch.go:3").Style(style.Height(76), style.Padding(8), style.Radius(6), style.Background(style.Palette.Danger.Alpha(0.06))).Children(func() {
					ui.Text(bs.StdErr).Style(style.Font("monospace"), style.FontSize(11), style.TextColor(style.Palette.Danger)).Selectable()
				})
			} else if bs.Status == "running" || bs.Status == "queued" {
				ui.Text(L("等待命令输出…")).Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted))
			}
			if bs.StdErr != "" && bs.Output != "" {
				ui.Text(bs.StdErr).Style(style.Font("monospace"), style.FontSize(10), style.TextColor(style.Palette.Danger)).Selectable()
			}
			if bs.Status == "exit" || bs.Status == "error" {
				ui.Row().Style(style.Gap(8)).Children(func() {
					if bs.Status == "exit" {
						ui.Textf(L("退出码 %d · %d ms"), bs.ExitCode, bs.LatencyMs).Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted))
					}
					if bs.Err != "" {
						ui.Text(bs.Err).Style(style.FontSize(10), style.TextColor(style.Palette.Danger), style.Grow(1))
					}
				})
			}
		case "upload":
			label := bs.File
			if label == "" {
				label = L("等待开始")
			}
			ui.ProgressBar(bs.Progress).Label(fmt.Sprintf("%s · %d/%d", label, bs.Index, bs.Total))
			if bs.Size > 0 {
				ui.Textf("%s / %s", formatSize(bs.Sent), formatSize(bs.Size)).Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted))
			}
			if bs.Err != "" {
				ui.Text(bs.Err).Style(style.FontSize(10), style.TextColor(style.Palette.Danger)).Selectable()
			}
		}
	})
	if !d.batchRunning {
		targets := []string{id}
		multi := d.selection.Has(id) && d.selection.Len() > 1
		if multi {
			targets = d.selectedIDs()
		}
		el.ContextMenu(func(m *ui.Menu) {
			m.Item(L("连接")).OnClick(func() {
				if h, ok := d.host(id); ok {
					d.openHostPrimary(h)
				}
			})
			deleteLabel := L("删除")
			if hostproto.IsAgent(hostSummaryOr(d, id).Protocol) && len(targets) == 1 {
				deleteLabel = L("隐藏")
			}
			m.Item(deleteLabel).OnClick(func() {
				d.confirmDeleteHosts(targets)
			})
		})
	}
}

func batchStatusText(bs *batchHostState) string {
	switch bs.Status {
	case "ok":
		return L("成功")
	case "error":
		return L("失败")
	case "connecting":
		return L("连接中")
	case "queued", "running", "start":
		return L("运行中")
	case "uploading":
		return L("上传中")
	case "done":
		return L("完成")
	case "exit":
		if bs.ExitCode == 0 {
			return L("完成")
		}
		return fmt.Sprintf(L("退出码 %d"), bs.ExitCode)
	case "stopped":
		return L("已停止")
	default:
		return L("等待")
	}
}

func (d *desk) applyConnect(r ConnectResult) {
	bs := d.batch[r.HostID]
	if bs == nil {
		return
	}
	bs.Auth = resultAuthLabel(r)
	bs.LatencyMs = r.LatencyMs
	bs.ServerVersion = r.ServerVersion
	bs.HostKeyChanged = r.HostKeyChanged
	if r.Ok {
		if bs.Status != "ok" && bs.Status != "error" {
			d.batchDone++
		}
		bs.Status = "ok"
		bs.Err = ""
		d.status[r.HostID] = "connected"
		d.connInfo[r.HostID] = r
	} else {
		if bs.Status != "ok" && bs.Status != "error" {
			d.batchDone++
		}
		bs.Status = "error"
		bs.Err = r.Error
		d.status[r.HostID] = "error"
	}
}

func (d *desk) startBatchLogin() {
	ids := d.batchOrder
	if len(ids) == 0 {
		d.toastErr(L("请至少选择一台主机"))
		return
	}
	override := &auth.Override{Mode: d.batchAuthMode, Password: d.batchPassword}
	passwordSet := override.Password != ""
	d.batchPassword = ""
	d.prepareBatch(ids, "login")
	d.batchRunning = true
	for _, id := range ids {
		d.batch[id].Status = "connecting"
		if d.status[id] != "connected" {
			d.status[id] = "connecting"
		}
	}
	ctx, cancel := context.WithCancel(context.Background())
	d.batchCancel = cancel
	go func() {
		defer d.recoverBackground("ui_batch")
		err := NewBatch(d.app).ConnectAll(ctx, ids, override, func(r ConnectResult) error {
			d.update(func() { d.applyConnect(r) })
			return nil
		})
		d.update(func() {
			if passwordSet {
				d.toast(L("批量登录使用本次输入的密码，未写入主机配置"))
			}
			d.finishBatch(err)
		})
	}()
}

func (d *desk) startBatchLoginOne(id string) {
	bs := d.batch[id]
	if bs == nil {
		return
	}
	bs.Err = ""
	bs.HostKeyChanged = false
	bs.Status = "connecting"
	go func() {
		defer d.recoverBackground("ui_batch")
		r := d.app.Hub.Connect(context.Background(), id)
		d.update(func() { d.applyConnect(r) })
	}()
}

func (d *desk) startBatchExec() {
	if strings.TrimSpace(d.execCommand) == "" {
		d.toastErr(L("请输入要执行的命令"))
		return
	}
	ids := d.batchOrder
	if len(ids) == 0 {
		d.toastErr(L("请至少选择一台主机"))
		return
	}
	d.prepareBatch(ids, "exec")
	d.batchRunning = true
	for _, id := range ids {
		d.batch[id].Status = "queued"
	}
	cmd := d.execCommand
	as := d.batchExecAs
	if as == "" {
		as = ExecAsUser
	}
	ctx, cancel := context.WithCancel(context.Background())
	d.batchCancel = cancel
	d.batchRunAs = as
	go func() {
		defer d.recoverBackground("ui_batch")
		err := NewBatch(d.app).ExecAllAs(ctx, ids, cmd, as, func(ev ExecEvent) error {
			d.update(func() {
				bs := d.batch[ev.HostID]
				if bs == nil {
					return
				}
				switch ev.Kind {
				case "stdout":
					bs.Status = "running"
					bs.Output = appendLimited(bs.Output, decodeEventData(ev.Data), 240<<10)
				case "stderr":
					bs.Status = "running"
					bs.StdErr = appendLimited(bs.StdErr, decodeEventData(ev.Data), 120<<10)
				case "exit":
					bs.Status = "exit"
					bs.ExitCode = ev.ExitCode
					bs.LatencyMs = ev.DurationMs
					d.batchDone++
					d.logBatchExec(bs, cmd)
				case "error":
					bs.Status = "error"
					bs.Err = ev.Error
					bs.LatencyMs = ev.DurationMs
					d.batchDone++
					d.logBatchExec(bs, cmd)
				}
			})
			return nil
		})
		d.update(func() { d.finishBatch(err) })
	}()
}

func (d *desk) startBatchUpload() {
	if len(d.uploadPaths) == 0 {
		d.toastErr(L("请选择要上传的本地文件或文件夹"))
		return
	}
	ids := d.batchOrder
	if len(ids) == 0 {
		d.toastErr(L("请至少选择一台主机"))
		return
	}
	d.prepareBatch(ids, "upload")
	d.batchRunning = true
	for _, id := range ids {
		d.batch[id].Status = "uploading"
	}
	dir := d.uploadDir
	paths := append([]string(nil), d.uploadPaths...)
	overwrite := d.batchOverwrite
	ctx, cancel := context.WithCancel(context.Background())
	d.batchCancel = cancel
	go func() {
		defer d.recoverBackground("ui_batch")
		err := NewBatch(d.app).UploadAllWithOverwrite(ctx, ids, dir, paths, overwrite, func(ev UploadEvent) error {
			d.update(func() {
				bs := d.batch[ev.HostID]
				if bs == nil {
					return
				}
				switch ev.Kind {
				case "file":
					bs.File = strings.TrimPrefix(ev.File, "/")
					bs.Index, bs.Total = ev.Index, ev.Total
					bs.Size = ev.Size
					bs.Progress = 0
				case "progress":
					bs.File = strings.TrimPrefix(ev.File, "/")
					bs.Index, bs.Total = ev.Index, ev.Total
					bs.Sent, bs.Size = ev.Sent, ev.Size
					if ev.Size > 0 {
						bs.Progress = float64(ev.Sent) / float64(ev.Size)
					}
				case "done":
					bs.Status = "done"
					bs.Progress = 1
					d.batchDone++
				case "error":
					bs.Status = "error"
					bs.Err = ev.Error
					d.batchDone++
				}
			})
			return nil
		})
		d.update(func() { d.finishBatch(err) })
	}()
}

func (d *desk) stopBatch() {
	if d.batchCancel != nil {
		d.batchCancel()
		d.batchCancel = nil
	}
	d.batchRunning = false
	for _, bs := range d.batch {
		switch bs.Status {
		case "waiting", "connecting", "queued", "running", "uploading":
			bs.Status = "stopped"
		}
	}
	d.toast(L("已停止批量操作"))
}

func (d *desk) finishBatch(err error) {
	d.batchRunning = false
	d.batchCancel = nil
	if err != nil {
		d.toastErr(err.Error())
		return
	}
	ok := 0
	for _, bs := range d.batch {
		switch bs.Status {
		case "ok", "done", "exit":
			ok++
		}
	}
	switch d.batchKind {
	case "login":
		d.toast(fmt.Sprintf(L("批量登录结束：%d / %d 成功"), ok, len(d.batchOrder)))
	case "exec":
		d.toast(fmt.Sprintf(L("批量执行结束：%d / %d 已返回"), ok, len(d.batchOrder)))
	case "upload":
		d.toast(fmt.Sprintf(L("批量上传结束：%d / %d 完成"), ok, len(d.batchOrder)))
	}
}

func (d *desk) logBatchExec(bs *batchHostState, cmd string) {
	if bs == nil || bs.Logged {
		return
	}
	bs.Logged = true
	h := hostSummaryOr(d, bs.ID)
	entry := ExecLogEntry{
		ID:         nextExecLogID(),
		RunID:      d.batchRunID,
		Kind:       "batch",
		RunAs:      valueOrDefault(d.batchRunAs, ExecAsUser),
		HostID:     h.ID,
		HostName:   h.Name,
		Group:      h.Group,
		Address:    hostLogin(h),
		Username:   execLogUsername(h, d.batchRunAs),
		Command:    d.app.RedactSecrets(cmd),
		Stdout:     d.app.RedactSecrets(bs.Output),
		Stderr:     d.app.RedactSecrets(bs.StdErr),
		ExitCode:   bs.ExitCode,
		Status:     bs.Status,
		Error:      d.app.RedactSecrets(bs.Err),
		StartedAt:  d.batchStarted,
		DurationMs: bs.LatencyMs,
	}
	if err := d.app.AppendExecLog(entry); err != nil {
		d.toastErr(L("保存批量执行日志失败：") + err.Error())
	}
}

func appendLimited(dst, add string, limit int) string {
	dst += add
	if len(dst) > limit {
		return dst[len(dst)-limit:]
	}
	return dst
}

func (d *desk) pickBatchUploadPaths(folder bool) {
	go func() {
		defer d.recoverBackground("ui_batch")
		opts := mygo.OpenDialogOptions{Parent: d.win, Title: L("选择要上传的文件"), Multiple: true}
		if folder {
			opts = mygo.OpenDialogOptions{Parent: d.win, Title: L("选择要上传的文件夹"), Directory: true}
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
				for _, old := range d.uploadPaths {
					if old == p {
						exists = true
						break
					}
				}
				if !exists {
					d.uploadPaths = append(d.uploadPaths, p)
				}
			}
		})
	}()
}

func decodeEventData(s string) string {
	data, err := base64.StdEncoding.DecodeString(s)
	if err != nil {
		return ""
	}
	return cleanTerminal(data)
}
