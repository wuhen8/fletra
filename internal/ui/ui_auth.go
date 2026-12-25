package ui

import (
	"context"
	"fmt"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wuhen8/fletra/internal/auth"
)

func isAuthError(msg string) bool {
	m := strings.ToLower(msg)
	for _, phrase := range []string{
		"unable to authenticate", "no supported methods remain",
		"permission denied", "authentication failed",
		L("没有可用的凭据"), L("服务器拒绝了"), L("没有配置可回退的密码"), L("密码错误"),
	} {
		if strings.Contains(m, strings.ToLower(phrase)) {
			return true
		}
	}
	return false
}

func (d *desk) openAuthPrompt(hostID, reason string) {
	d.ensureViewSignals()
	d.authHostID = hostID
	d.authPassword = ""
	d.authShowSig.Set(false)
	d.authReadySig.Set(false)
	d.authBusySig.Set(false)
	d.authRemember = false
	d.authErr = reason
	d.authModal = true
	d.invalidateModals()
}

func (d *desk) authModalView() {
	if !d.authModal {
		return
	}

	name := d.authHostID
	if h, ok := d.host(d.authHostID); ok {
		name = h.Name
	}
	d.modalCard(modalOptions{
		Open:     &d.authModal,
		Width:    460,
		Title:    L("SSH 密码"),
		Subtitle: fmt.Sprintf(L("为 %s 输入密码。密码只用于本次登录，可选择保存到这台主机。"), name),
	}, func() {
		ui.Field(L("密码"), func() {
			ui.Row().Style(s.Gap(8)).Children(func() {
				pw := d.textField(&d.authPassword)
				// Enable the Connect button without rebuilding the dialog
				// body: replacing the focused field on every keystroke drops
				// characters when typing quickly.
				pw.OnChange(onBoundChange(func() {
					d.authReadySig.Set(d.authPassword != "")
				}))
				pw.Placeholder(L("输入 SSH 密码"))
				pw.Style(s.Height(34), s.Grow(1)).Label(L("密码"))
				pw.AutoFocus()
				pw.Password(func() bool { return !d.authShowSig.Get() })
				ui.Checkbox(d.authShowSig, L("显示"))
			})
		})
		ui.Checkbox(bindBool(&d.authRemember), L("保存到这台主机（AES-GCM 加密）"))
		if d.authErr != "" {
			ui.Text(d.authErr).Style(s.FontSize(10), s.TextColor(s.Palette.Danger)).Selectable()
		}
	}, func() {
		modalSpacer()
		modalCancelButton(d, func() {
			d.authBusySig.Set(false)
			d.closeModal(&d.authModal)
		})
		btn := ui.PrimaryButton(func() string {
			if d.authBusySig.Get() {
				return L("连接中…")
			}
			return L("连接")
		})
		btn.Disabled(func() bool { return d.authBusySig.Get() || !d.authReadySig.Get() })
		btn.OnClick(func() {
			d.submitAuthPassword()
		})
	})
}

func (d *desk) submitAuthPassword() {
	if d.authBusySig.Get() || d.authPassword == "" {
		return
	}
	hostID, password, remember := d.authHostID, d.authPassword, d.authRemember
	d.authBusySig.Set(true)
	d.authErr = ""
	go func() {
		defer d.recoverBackground("ui_auth")
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		res := d.app.Hub.ConnectWith(ctx, hostID, &auth.Override{Mode: AuthAuto, Password: password})
		if !res.Ok {
			msg := res.Error
			if msg == "" {
				msg = L("连接失败")
			}
			d.updateModal(func() {
				d.authBusySig.Set(false)
				d.authErr = msg
				if ts := d.termFor(hostID); ts != nil {
					ts.connecting.Store(false)
					ts.err = msg
					d.bumpTermConn(ts)
				}
				d.status[hostID] = "error"
				d.bumpHostStatus()
				d.refreshDetachedWindows()
			})
			return
		}
		saveErr := ""
		if remember {
			if err := NewHosts(d.app).SetPassword(hostID, password); err != nil {
				saveErr = L("密码已用于本次连接，但保存失败：") + err.Error()
			}
		}
		d.update(func() {
			d.closeModal(&d.authModal)
			d.authBusySig.Set(false)
			d.authReadySig.Set(false)
			d.authPassword = ""
			if ts := d.termFor(hostID); ts != nil {
				ts.err = ""
			}
			d.status[hostID] = "connecting"
			if saveErr != "" {
				d.toastErr(saveErr)
			}
			d.openTerminal(hostID)
		})
	}()
}
