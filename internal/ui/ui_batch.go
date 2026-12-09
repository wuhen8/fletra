package ui

import (
	"context"
	"encoding/base64"
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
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
	d.batchList = ui.ListState{}
	d.batchStarted = time.Now()
	if kind == "exec" {
		d.batchRunID = "batch-" + nextExecLogID()
	} else {
		d.batchRunID = ""
	}
}

func (d *desk) batchView(c *ui.Context) {
	t := c.Theme()
	if len(d.batchOrder) == 0 && !d.batchRunning {
		d.batchEmpty(c)
		return
	}
	ui.Column(c).Fill().Padding(18, 22, 16, 22).Gap(12).Children(func() {
		ui.Row(c).Gap(10).AlignItems(ui.Center).Children(func() {
			seg := ui.Segmented(c, &d.batchTab, L("批量登录"), L("批量执行"), L("批量上传")).Label(L("批量操作"))
			seg.Disabled(d.batchRunning)
			d.batchGroupPicker(c, 180)
			ui.Row(c).Grow(1)
			ui.Textf(c, L("%d 台主机"), len(d.batchOrder)).FontSize(11).TextColor(t.TextMuted)
		})

		switch d.batchTab {
		case 1:
			d.batchExecForm(c)
		case 2:
			d.batchUploadForm(c)
		default:
			d.batchLoginForm(c)
		}

		card(c, func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, L("结果")).FontSize(14).Bold()
				if d.batchTotal > 0 {
					ui.Textf(c, "%d / %d", d.batchDone, d.batchTotal).FontSize(11).TextColor(t.TextMuted)
				}
				ui.Row(c).Grow(1)
				if d.batchRunning {
					ui.Text(c, L("进行中")).FontSize(11).TextColor(t.Warning)
				}
			})
			if d.batchTotal > 0 {
				v := float64(d.batchDone) / float64(d.batchTotal)
				if d.batchRunning && v < 0.02 {
					v = -1
				}
				ui.Progress(c, v).Label(d.batchProgressLabel())
			}
			if len(d.batchOrder) == 0 {
				ui.Text(c, L("没有可显示的结果。")).FontSize(11).TextColor(t.TextMuted)
				return
			}
			d.batchList.Key = func(i int) any { return d.batchOrder[i] }
			d.batchList.Label = func(i int) string { return hostSummaryOr(d, d.batchOrder[i]).Name }
			d.batchList.FollowEnd = true
			ui.List(c, &d.batchList, len(d.batchOrder), func(i int) {
				d.batchRow(c, d.batchOrder[i])
			}).Grow(1).Gap(8).Padding(2)
		}).Grow(1)
	})
}

func (d *desk) batchEmpty(c *ui.Context) {
	t := c.Theme()
	ui.Column(c).Fill().Padding(24).Children(func() {
		ui.Column(c).Fill().AlignItems(ui.Center).Justify(ui.Center).Gap(12).Children(func() {
			ui.Row(c).Size(52, 52).Radius(26).Background(t.Accent.Alpha(0.1)).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Icon(c, iconLayers).Size(25, 25).TextColor(t.Accent)
			})
			ui.Text(c, L("先选择要操作的主机")).FontSize(18).Bold()
			ui.Text(c, L("在左侧用 ⌘/Ctrl 点击选择主机或分组后，再使用批量登录、批量执行或批量上传。")).FontSize(12).TextColor(t.TextMuted)
			ui.Row(c).Gap(8).AlignItems(ui.End).Children(func() {
				d.batchGroupPicker(c, 200)
				if primaryIconButton(c, iconCheck, L("全选所有主机")).Clicked() {
					for _, h := range d.hosts {
						d.selection.Add(h.ID)
					}
					d.prepareBatch(d.selectedIDs(), d.batchKind)
				}
				if ui.Button(c, L("返回总览")).Clicked() {
					d.goOverview()
				}
			})
		})
	})
}

func (d *desk) batchGroupPicker(c *ui.Context, width float32) {
	groups := d.hostGroups()
	opts := []string{L("按分组加入…")}
	opts = append(opts, groups...)
	choice := d.batchGroupPick
	if choice == "" || !containsOption(opts, choice) {
		choice = opts[0]
	}
	if ui.Select(c, &choice, opts).Label(L("分组")).Width(width).Disabled(d.batchRunning).Changed() {
		if choice == opts[0] {
			return
		}
		d.batchGroupPick = choice
		n := d.selectGroup(choice)
		if n == 0 {
			d.toastErr(L("该分组没有主机"))
			return
		}
		d.toast(fmt.Sprintf(L("已加入分组「%s」的 %d 台主机"), choice, n))
		kind := d.batchKind
		if kind == "" {
			kind = "login"
		}
		d.prepareBatch(d.selectedIDs(), kind)
	}
}

func containsOption(list []string, value string) bool {
	for _, v := range list {
		if v == value {
			return true
		}
	}
	return false
}

func (d *desk) batchLoginForm(c *ui.Context) {
	t := c.Theme()
	card(c, func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Gap(2).Grow(1).Children(func() {
				ui.Text(c, L("批量登录")).FontSize(14).Bold()
				ui.Text(c, L("每台主机按自己的认证配置登录；未单独指定的密码或密钥自动回退到默认凭据（若已设置）。")).
					FontSize(11).TextColor(t.TextMuted)
			})
			if !d.batchRunning {
				if primaryIconButton(c, iconPlug, L("开始批量登录")).Clicked() {
					d.startBatchLogin()
				}
			} else {
				if ui.Button(c, L("停止")).Clicked() {
					d.stopBatch()
				}
			}
		})
		ui.Row(c).Gap(12).AlignItems(ui.End).Children(func() {
			opt := authModeChoiceLabel(d.batchAuthMode)
			ui.Field(c, L("本次认证方式"), func() {
				if ui.Select(c, &opt, []string{L("按主机配置"), L("自动（已配置凭据）"), L("仅密码"), L("仅密钥")}).Label(L("本次认证方式")).Changed() {
					d.batchAuthMode = authModeChoice(opt)
				}
			}).Width(220)
			ui.Field(c, L("本次密码（可选）"), func() {
				ui.TextInput(c, &d.batchPassword).Height(34).Password().
					Placeholder(L("输入一个密码，统一用于这批主机")).Label(L("本次密码"))
			}).Grow(1)
		})
		ui.Text(c, L("本次密码只用于这次批量登录，不会写入任何主机或凭据库；留空则使用每台主机已保存的密码或默认凭据。")).
			FontSize(10).TextColor(t.TextMuted)
		d.selectionChips(c)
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

func (d *desk) batchExecForm(c *ui.Context) {
	t := c.Theme()
	card(c, func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Gap(2).Grow(1).Children(func() {
				ui.Text(c, L("批量执行")).FontSize(14).Bold()
				ui.Text(c, L("同一条 Shell 命令在每台主机上并行执行，输出按主机分开显示。")).
					FontSize(11).TextColor(t.TextMuted)
			})
			if !d.batchRunning {
				if primaryIconButton(c, iconPlay, L("运行命令")).Clicked() {
					d.startBatchExec()
				}
			} else {
				if ui.Button(c, L("停止")).Clicked() {
					d.stopBatch()
				}
			}
		})
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, L("执行身份")).FontSize(11).TextColor(t.TextMuted)
			mode := L("普通用户执行")
			if d.batchExecAs == ExecAsRoot {
				mode = L("root 执行")
			}
			if ui.Select(c, &mode, []string{L("普通用户执行"), L("root 执行")}).Label(L("批量执行身份")).Width(180).Changed() {
				if mode == L("root 执行") {
					d.batchExecAs = ExecAsRoot
				} else {
					d.batchExecAs = ExecAsUser
				}
			}
			ui.Row(c).Grow(1)
			ui.Text(c, L("登录用户是 root 时直接执行；普通用户需要已保存 root 执行密码，用 su 提权")).FontSize(10).TextColor(t.TextMuted)
		})
		ui.TextArea(c, &d.execCommand).Height(86).Placeholder(L("例如：uname -a && df -h")).
			Label(L("命令")).Font("monospace")
		if groups := d.hostGroups(); len(groups) > 0 && !d.batchRunning {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, L("按分组选择")).FontSize(11).TextColor(t.TextMuted)
				opt := d.groupPick
				placeholder := L("选择分组")
				if opt == "" {
					opt = placeholder
				}
				if ui.Select(c, &opt, append([]string{placeholder}, groups...)).Label(L("按分组选择")).Width(180).Changed() {
					if opt == placeholder {
						d.groupPick = ""
					} else {
						d.groupPick = opt
						d.selectGroup(opt)
						d.prepareBatch(d.selectedIDs(), "exec")
						d.toast(fmt.Sprintf(L("已选中分组「%s」，可直接运行"), opt))
					}
				}
				if ui.Button(c, L("选中整组")).Clicked() {
					if d.groupPick == "" {
						d.toastErr(L("请先选择分组"))
					} else {
						d.selectGroup(d.groupPick)
						d.prepareBatch(d.selectedIDs(), "exec")
					}
				}
				ui.Row(c).Grow(1)
				ui.Textf(c, L("当前 %d 台"), len(d.batchOrder)).FontSize(10).TextColor(t.TextMuted)
			})
		}
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Textf(c, L("将在 %d 台主机上运行"), len(d.batchOrder)).FontSize(10).TextColor(t.TextMuted)
			ui.Row(c).Grow(1)
			if ui.Button(c, L("填入示例")).Clicked() {
				d.execCommand = "uname -a && uptime"
			}
		})
		d.selectionChips(c)
	})
}

func (d *desk) batchUploadForm(c *ui.Context) {
	t := c.Theme()
	card(c, func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Gap(2).Grow(1).Children(func() {
				ui.Text(c, L("批量上传")).FontSize(14).Bold()
				ui.Text(c, L("把同一批本地文件或整个目录上传到每台主机的远端目录。")).
					FontSize(11).TextColor(t.TextMuted)
			})
			if !d.batchRunning {
				if primaryIconButton(c, iconUpload, L("开始上传")).Clicked() {
					d.startBatchUpload()
				}
			} else {
				if ui.Button(c, L("停止")).Clicked() {
					d.stopBatch()
				}
			}
		})
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, L("远端目录")).FontSize(11).TextColor(t.TextMuted).Width(64)
			ui.TextInput(c, &d.uploadDir).Height(34).Placeholder(".").Label(L("远端目录")).Font("monospace").Grow(1)
		})
		ui.Checkbox(c, &d.batchOverwrite, L("覆盖远端同名文件")).Disabled(d.batchRunning)
		ui.Text(c, L("不勾选时，远端已存在同名目标的主机会停止上传并标错，不会覆盖。")).
			FontSize(10).TextColor(t.TextMuted)
		ui.Row(c).Gap(6).Children(func() {
			if labeledIconButton(c, iconUpload, L("选择文件")).Clicked() {
				d.pickBatchUploadPaths(false)
			}
			if labeledIconButton(c, iconFolder, L("选择文件夹")).Clicked() {
				d.pickBatchUploadPaths(true)
			}
			if len(d.uploadPaths) > 0 {
				if ui.Button(c, L("清空")).Clicked() {
					d.uploadPaths = nil
				}
			}
			ui.Row(c).Grow(1)
			ui.Textf(c, L("%d 个本地路径"), len(d.uploadPaths)).FontSize(10).TextColor(t.TextMuted)
		})
		if len(d.uploadPaths) == 0 {
			ui.Text(c, L("尚未选择本地文件。")).FontSize(11).TextColor(t.TextMuted)
		} else {
			ui.Scroll(c).MaxHeight(96).Children(func() {
				ui.Column(c).Gap(4).Children(func() {
					for i, p := range d.uploadPaths {
						idx := i
						ui.Row(c).Gap(6).AlignItems(ui.Center).Padding(4, 6).Radius(6).
							Background(t.Background).Children(func() {
							ui.Icon(c, iconFile).Size(13, 13).TextColor(t.TextMuted)
							ui.Text(c, p).FontSize(10).TextColor(t.TextMuted).Grow(1).SingleLine()
							if iconButtonSmall(c, iconX, L("移除")).Clicked() {
								d.uploadPaths = append(d.uploadPaths[:idx], d.uploadPaths[idx+1:]...)
							}
						})
					}
				})
			})
		}
		d.selectionChips(c)
	})
}

func (d *desk) selectionChips(c *ui.Context) {
	t := c.Theme()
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
	ui.Text(c, strings.Join(names, " · ")).FontSize(10).TextColor(t.TextMuted).SingleLine()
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

func (d *desk) batchRow(c *ui.Context, id string) {
	t := c.Theme()
	h := hostSummaryOr(d, id)
	bs := d.batch[id]
	if bs == nil {
		bs = &batchHostState{ID: id, Status: "waiting"}
	}
	el := cardFlat(c, func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			statusDot(c, bs.Status, 8)
			ui.Column(c).Gap(1).Grow(1).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Text(c, h.Name).FontSize(12).Bold().SingleLine()
					if bs.Status != "waiting" {
						sc := statusColor(c, bs.Status)
						if bs.Status == "exit" && bs.ExitCode != 0 {
							sc = t.Danger
						}
						pill(c, batchStatusText(bs), sc)
					}
				})
				ui.Text(c, hostLogin(h)).FontSize(10).TextColor(t.TextMuted).SingleLine()
			})
			if bs.Auth != "" {
				ui.Text(c, bs.Auth).FontSize(10).TextColor(t.TextMuted)
			}
			if bs.LatencyMs > 0 {
				ui.Textf(c, "%d ms", bs.LatencyMs).FontSize(10).TextColor(t.TextMuted)
			}
			if ui.Button(c, L("打开")).Clicked() {
				d.openHost(id)
			}
			if !d.batchRunning {
				if iconButton(c, iconTrash, L("删除这台主机")).Clicked() {
					d.confirmDeleteHosts([]string{id})
				}
			}
		})

		switch d.batchKind {
		case "login":
			if bs.Err != "" {
				ui.Text(c, bs.Err).FontSize(11).TextColor(t.Danger).Selectable()
			} else if bs.Status == "ok" {
				ui.Text(c, L("认证成功")+ternary(bs.ServerVersion != "", " · "+bs.ServerVersion, "")).FontSize(11).TextColor(t.Success)
			}
			if bs.HostKeyChanged {
				if ui.Button(c, L("信任新指纹并重试")).Clicked() {
					d.trustHost(id)
					d.startBatchLoginOne(id)
				}
			}
		case "exec":
			if bs.Output != "" {
				ui.Scroll(c).Height(150).Padding(8).Radius(6).Background(t.Background).Children(func() {
					ui.Text(c, bs.Output).Font("monospace").FontSize(11).LineHeight(1.5).Selectable()
				})
			} else if bs.StdErr != "" {
				ui.Scroll(c).Height(76).Padding(8).Radius(6).Background(t.Danger.Alpha(0.06)).Children(func() {
					ui.Text(c, bs.StdErr).Font("monospace").FontSize(11).TextColor(t.Danger).Selectable()
				})
			} else if bs.Status == "running" || bs.Status == "queued" {
				ui.Text(c, L("等待命令输出…")).FontSize(10).TextColor(t.TextMuted)
			}
			if bs.StdErr != "" && bs.Output != "" {
				ui.Text(c, bs.StdErr).Font("monospace").FontSize(10).TextColor(t.Danger).Selectable()
			}
			if bs.Status == "exit" || bs.Status == "error" {
				ui.Row(c).Gap(8).Children(func() {
					if bs.Status == "exit" {
						ui.Textf(c, L("退出码 %d · %d ms"), bs.ExitCode, bs.LatencyMs).FontSize(10).TextColor(t.TextMuted)
					}
					if bs.Err != "" {
						ui.Text(c, bs.Err).FontSize(10).TextColor(t.Danger).Grow(1)
					}
				})
			}
		case "upload":
			label := bs.File
			if label == "" {
				label = L("等待开始")
			}
			ui.Progress(c, bs.Progress).Label(fmt.Sprintf("%s · %d/%d", label, bs.Index, bs.Total))
			if bs.Size > 0 {
				ui.Textf(c, "%s / %s", formatSize(bs.Sent), formatSize(bs.Size)).FontSize(10).TextColor(t.TextMuted)
			}
			if bs.Err != "" {
				ui.Text(c, bs.Err).FontSize(10).TextColor(t.Danger).Selectable()
			}
		}
	})
	if !d.batchRunning {
		targets := []string{id}
		multi := d.selection.Has(id) && d.selection.Len() > 1
		if multi {
			targets = d.selectedIDs()
		}
		el.PopoverMenu(func(m *ui.Menu) {
			if m.Item(L("连接")).Chosen() {
				if h, ok := d.host(id); ok {
					d.openHostPrimary(h)
				}
			}
			deleteLabel := L("删除")
			if hostproto.IsAgent(hostSummaryOr(d, id).Protocol) && len(targets) == 1 {
				deleteLabel = L("隐藏")
			}
			if m.Item(deleteLabel).Chosen() {
				d.confirmDeleteHosts(targets)
			}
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

func (d *desk) resetBatchProgress(id string, status string) {
	bs := d.batch[id]
	if bs == nil {
		return
	}
	if bs.Status != "waiting" {
		bs.Status = status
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
