package ui

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
)

func (d *desk) hostExecFor(id string) *hostExecState {
	st := d.hostExec[id]
	if st == nil {
		st = &hostExecState{}
		d.hostExec[id] = st
	}
	return st
}

func (d *desk) hostExecTab(c *ui.Context, h HostSummary) {
	t := c.Theme()
	st := d.hostExecFor(h.ID)
	ui.Column(c).Fill().Gap(10).Children(func() {
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Column(c).Gap(2).Grow(1).Children(func() {
				ui.Text(c, L("单独 SSH 执行")).FontSize(14).Bold()
				ui.Text(c, L("命令在这台主机上执行，完成后自动写入执行日志。")).
					FontSize(11).TextColor(t.TextMuted)
			})
			pill(c, hostLogin(h), t.Accent)
			if st.Running {
				if ui.Button(c, L("停止")).Clicked() {
					if st.Cancel != nil {
						st.Cancel()
					}
					d.toast(L("已请求停止命令"))
				}
			} else {
				if primaryIconButton(c, iconPlay, L("运行命令")).Clicked() {
					d.startHostExec(h)
				}
			}
		})
		ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
			ui.Text(c, L("执行身份")).FontSize(11).TextColor(t.TextMuted)
			mode := L("普通用户执行")
			if st.RunAs == ExecAsRoot {
				mode = L("root 执行")
			}
			if ui.Select(c, &mode, []string{L("普通用户执行"), L("root 执行")}).Label(L("执行身份")).Width(180).Changed() {
				if mode == L("root 执行") {
					st.RunAs = ExecAsRoot
				} else {
					st.RunAs = ExecAsUser
				}
			}
			ui.Row(c).Grow(1)
			ui.Text(c, L("root 执行使用主机保存的 root 用户和密码建立独立连接")).FontSize(10).TextColor(t.TextMuted)
		})

		card(c, func() {
			ui.Text(c, L("命令")).FontSize(11).Bold()
			ui.TextArea(c, &st.Command).Height(96).Placeholder(L("例如：uname -a && df -h")).
				Label(L("要在当前主机执行的命令")).Font("monospace")
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				if ui.Button(c, L("填入示例")).Clicked() {
					st.Command = "uname -a && uptime"
				}
				if ui.Button(c, L("清空输出")).Clicked() {
					st.Stdout, st.Stderr, st.Err = "", "", ""
					st.ExitCode = 0
					st.Started = time.Time{}
				}
				ui.Row(c).Grow(1)
				ui.Text(c, L("开启执行日志后，会保存命令、输出、退出码和耗时")).FontSize(10).TextColor(t.TextMuted)
			})
		})

		card(c, func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Text(c, L("输出")).FontSize(14).Bold()
				if st.Running {
					pill(c, L("运行中"), t.Warning)
					ui.Spinner(c)
				} else if !st.Started.IsZero() {
					if st.Err != "" {
						pill(c, L("失败"), t.Danger)
					} else if st.ExitCode == 0 {
						pill(c, L("完成"), t.Success)
					} else {
						pill(c, fmt.Sprintf(L("退出码 %d"), st.ExitCode), t.Danger)
					}
					ui.Textf(c, "%d ms", st.DurationMs).FontSize(10).TextColor(t.TextMuted)
				}
				ui.Row(c).Grow(1)
			})
			if st.Err != "" {
				ui.Text(c, st.Err).FontSize(11).TextColor(t.Danger).Selectable()
			}
			if st.Stdout == "" && st.Stderr == "" && !st.Running {
				if st.Err == "" {
					ui.Column(c).Padding(24).Gap(6).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
						ui.Icon(c, iconTerminal).Size(22, 22).TextColor(t.TextMuted)
						ui.Text(c, L("还没有输出")).FontSize(12).Bold()
						ui.Text(c, L("输入命令并点击「运行命令」")).FontSize(10).TextColor(t.TextMuted)
					})
				}
			} else {
				ui.Scroll(c).Height(300).Padding(10).Radius(8).Background(t.Background).Children(func() {
					ui.Column(c).Gap(4).Children(func() {
						if st.Stdout != "" {
							ui.Text(c, st.Stdout).Font("monospace").FontSize(11).LineHeight(1.45).Selectable()
						}
						if st.Stderr != "" {
							ui.Text(c, st.Stderr).Font("monospace").FontSize(11).TextColor(t.Danger).LineHeight(1.45).Selectable()
						}
					})
				})
			}
		}).Grow(1)
	})
}

func (d *desk) startHostExec(h HostSummary) {
	st := d.hostExecFor(h.ID)
	if st.Running {
		return
	}
	cmd := strings.TrimSpace(st.Command)
	if cmd == "" {
		d.toastErr(L("请输入要执行的命令"))
		return
	}
	as := st.RunAs
	if as == "" {
		as = ExecAsUser
	}
	st.Running = true
	st.Stdout, st.Stderr, st.Err = "", "", ""
	st.ExitCode = 0
	st.Started = time.Now()
	ctx, cancel := context.WithCancel(context.Background())
	st.Cancel = cancel
	start := st.Started
	runID := "single-" + nextExecLogID()

	go func() {
		defer d.recoverBackground("ui_exec")
		var mu sync.Mutex
		var out, errOut string
		appendChunk := func(kind string, data []byte) {
			mu.Lock()
			if kind == "stdout" {
				out = appendLimited(out, string(data), 1<<20)
			} else {
				errOut = appendLimited(errOut, string(data), 512<<10)
			}
			mu.Unlock()
			d.update(func() {
				if kind == "stdout" {
					st.Stdout = appendLimited(st.Stdout, string(data), 1<<20)
				} else {
					st.Stderr = appendLimited(st.Stderr, string(data), 512<<10)
				}
			})
		}

		var code int
		var runErr error
		client, cleanup, err := d.app.ExecClient(ctx, h.ID, as)
		if err != nil {
			runErr = err
		} else {
			code, runErr = client.Run(ctx, cmd, appendChunk, start, nil)
			cleanup()
		}

		d.update(func() {
			st.Running = false
			st.Cancel = nil
			st.ExitCode = code
			st.DurationMs = time.Since(start).Milliseconds()
			if runErr != nil {
				st.Err = runErr.Error()
			}
		})
		mu.Lock()
		finishedOut, finishedErr := out, errOut
		mu.Unlock()
		status := "exit"
		if ctx.Err() != nil {
			status = "stopped"
		} else if runErr != nil {
			status = "error"
		}
		errText := ""
		if runErr != nil {
			errText = runErr.Error()
		}
		entry := ExecLogEntry{
			ID:         nextExecLogID(),
			RunID:      runID,
			Kind:       "single",
			RunAs:      as,
			HostID:     h.ID,
			HostName:   h.Name,
			Group:      h.Group,
			Address:    hostLogin(h),
			Username:   execLogUsername(h, as),
			Command:    d.app.RedactSecrets(cmd),
			Stdout:     d.app.RedactSecrets(finishedOut),
			Stderr:     d.app.RedactSecrets(finishedErr),
			ExitCode:   code,
			Status:     status,
			Error:      d.app.RedactSecrets(errText),
			StartedAt:  start,
			DurationMs: time.Since(start).Milliseconds(),
		}
		if err := d.app.AppendExecLog(entry); err != nil {
			d.update(func() { d.toastErr(L("保存执行日志失败：") + err.Error()) })
		}
	}()
}

func valueOrDefault(v, fallback string) string {
	if v == "" {
		return fallback
	}
	return v
}
