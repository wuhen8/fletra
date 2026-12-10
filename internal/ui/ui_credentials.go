package ui

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func (d *desk) reloadCredentials() {
	d.credentials = NewCredentials(d.app).List()
}

func (d *desk) credentialByID(id string) *CredentialView {
	for i := range d.credentials {
		if d.credentials[i].ID == id {
			return &d.credentials[i]
		}
	}
	return nil
}

func (d *desk) openCredential(cv *CredentialView) {
	f := credentialForm{AuthMode: AuthPassword}
	if cv != nil {
		mode := cv.AuthMode
		if mode != AuthKey && mode != AuthPassword {
			if cv.KeyPath != "" {
				mode = AuthKey
			} else {
				mode = AuthPassword
			}
		}
		f = credentialForm{
			ID:              cv.ID,
			Name:            cv.Name,
			Username:        cv.Username,
			AuthMode:        mode,
			KeyPath:         cv.KeyPath,
			CertificatePath: cv.CertificatePath,
			HasPassword:     cv.HasPassword,
			HasPassphrase:   cv.HasPassphrase,
		}
	}
	d.credForm = f
	d.credErr = ""
	d.credModal = true
}

func (d *desk) saveCredential() {
	f := &d.credForm
	f.Err = ""
	if strings.TrimSpace(f.Name) == "" {
		f.Err = L("请填写凭据名称")
		return
	}
	passwordChanged := f.Password != "" || f.ClearPassword
	passphraseChanged := f.Passphrase != "" || f.ClearPassphrase
	in := CredentialInput{
		ID:                f.ID,
		Name:              strings.TrimSpace(f.Name),
		Username:          strings.TrimSpace(f.Username),
		AuthMode:          f.AuthMode,
		KeyPath:           strings.TrimSpace(f.KeyPath),
		CertificatePath:   strings.TrimSpace(f.CertificatePath),
		Password:          f.Password,
		PasswordChanged:   passwordChanged,
		Passphrase:        f.Passphrase,
		PassphraseChanged: passphraseChanged,
		ClearPassword:     f.ClearPassword,
		ClearPassphrase:   f.ClearPassphrase,
	}
	go func() {
		defer d.recoverBackground("ui_credentials")
		_, err := NewCredentials(d.app).Save(in)
		d.update(func() {
			if err != nil {
				f.Err = err.Error()
				return
			}
			d.closeModal(&d.credModal)
			d.reloadCredentials()
			d.toast(L("凭据已保存"))
		})
	}()
}

func (d *desk) setDefaultCredential(id string) {
	go func() {
		defer d.recoverBackground("ui_credentials")
		err := NewCredentials(d.app).SetDefault(id)
		d.update(func() {
			if err != nil {
				d.credErr = err.Error()
				return
			}
			d.credErr = ""
			d.settings.DefaultCredentialID = id
			d.reloadCredentials()
			d.toast(L("默认凭据已更新"))
		})
	}()
}

func (d *desk) askDeleteCredential(cv CredentialView) {
	d.confirm = confirmState{
		Danger:  true,
		Open:    true,
		Title:   L("删除凭据「") + cv.Name + "」？",
		Message: L("使用它的主机会解除关联并回退到主机自己的用户名/密钥/密码；此操作不可撤销。"),
		Action: func() {
			go func() {
				defer d.recoverBackground("ui_credentials")
				err := NewCredentials(d.app).Remove(cv.ID)
				d.update(func() {
					if err != nil {
						d.credErr = err.Error()
						return
					}
					d.credErr = ""
					d.reloadCredentials()
					d.reloadHosts()
					d.toast(L("凭据已删除"))
				})
			}()
		},
	}
}

func (d *desk) credentialModalView() {
	if !d.credModal {
		return
	}

	f := &d.credForm
	d.modalCard(modalOptions{
		Open:     &d.credModal,
		Width:    560,
		Title:    ternary(f.ID == "", L("添加凭据"), L("编辑凭据")),
		Subtitle: L("一个凭据可以被多台主机复用；只需填写用户名，再加上密码或私钥（证书可选）。"),
	}, func() {
		// TODO(mygo 1.0): c.OnWindowShortcut is gone: ui.Shortcut(mods, key, fn), for as long as the component is shown
		ui.Shortcut(ui.Cmd, ui.KeyS, func() { d.saveCredential() })
		ui.Row().Style(s.Gap(10)).Children(func() {
			ui.Field(L("名称"), func() {
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep f.Name in a *ui.Signal and pass it
				ui.TextInput(bindStr(&f.Name)).Placeholder(L("生产服务器 / 运维账号")).Style(s.Height(34)).Label(L("名称"))
			}).Style(s.Grow(1))
			ui.Field(L("用户名"), func() {
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep f.Username in a *ui.Signal and pass it
				ui.TextInput(bindStr(&f.Username)).Placeholder("deploy").Style(s.Height(34)).Label(L("用户名"))
			}).Style(s.Grow(1))
		})

		authOpt := authModeLabel(f.AuthMode)
		ui.Field(L("认证方式"), func() {
			// TODO(mygo 1.0): ui.Select takes a signal in 1.0, not a pointer: keep authOpt in a *ui.Signal and pass it
			// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			selectValue(authOpt, []string{L("仅密码"), L("仅密钥")}, func(v string) {
				authOpt = v
				f.AuthMode = authModeFromLabel(authOpt)
				d.invalidate()
			}).Label(L("认证方式"))
		}).Description(L("凭据只保存一种认证方式；密钥登录可再填可选密钥口令。"))

		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if f.AuthMode == AuthKey {
			ui.Field(L("私钥文件"), func() {
				ui.Row().Style(s.Gap(8)).Children(func() {
					// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep f.KeyPath in a *ui.Signal and pass it
					ui.TextInput(bindStr(&f.KeyPath)).Placeholder(L("例如 ~/.ssh/id_ed25519")).Style(s.Height(34), s.Grow(1)).Label(L("私钥文件"))
					ui.Button(L("浏览…")).OnClick(func() {
						d.pickKey(&f.KeyPath)
					})
				})
			})
			ui.Field(L("SSH 证书（可选）"), func() {
				ui.Row().Style(s.Gap(8)).Children(func() {
					// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep f.CertificatePath in a *ui.Signal and pass it
					ui.TextInput(bindStr(&f.CertificatePath)).Placeholder(L("CA 签发的 OpenSSH 证书")).Style(s.Height(34), s.Grow(1)).Label(L("SSH 证书"))
					ui.Button(L("浏览…")).OnClick(func() {
						d.pickCertificate(&f.CertificatePath)
					})
				})
			}).Description(L("证书与私钥配套；留空时自动读取私钥同目录的 -cert.pub。"))
			ui.Field(L("密钥口令（可选）"), func() {
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep f.Passphrase in a *ui.Signal and pass it
				ui.TextInput(bindStr(&f.Passphrase)).Password(true).
					Placeholder(ternary(f.HasPassphrase, L("已保存的口令不会显示；留空表示不修改"), L("私钥没有口令可留空"))).Style(s.Height(34)).
					Label(L("密钥口令"))
			})
			if f.HasPassphrase {
				// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep f.ClearPassphrase in a *ui.Signal and pass it
				ui.Checkbox(bindBool(&f.ClearPassphrase), L("清除已保存的密钥口令"))
			}
		} else {
			ui.Field(L("密码"), func() {
				ui.Row().Style(s.Width(s.Fill), s.Gap(8)).Children(func() {
					// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep f.Password in a *ui.Signal and pass it
					pw := ui.TextInput(bindStr(&f.Password))
					pw.Placeholder(ternary(f.HasPassword, L("已保存的密码不会显示；留空表示不修改"), L("输入登录密码")))
					pw.Style(s.Height(34), s.Grow(1)).Label(L("密码"))
					if !f.ShowPassword {
						pw.Password(true)
					}
					// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep f.ShowPassword in a *ui.Signal and pass it
					ui.Checkbox(bindBool(&f.ShowPassword), L("显示"))
				})
			})
			if f.HasPassword {
				// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep f.ClearPassword in a *ui.Signal and pass it
				ui.Checkbox(bindBool(&f.ClearPassword), L("清除已保存的密码"))
			}
		}

		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if f.Err != "" {
			ui.Text(f.Err).Style(s.FontSize(11), s.TextColor(s.Palette.Danger))
		}
	}, func() {
		modalSpacer()
		modalCancelButton(d, func() { d.closeModal(&d.credModal) })
		ui.PrimaryButton(ternary(f.ID == "", L("添加凭据"), L("保存修改"))).OnClick(func() {
			d.saveCredential()
		})
	})
}

func credentialSummaryText(cv CredentialView) string {
	if cv.AuthLabel == "" {
		return fmt.Sprintf(L("%s · 未配置"), cv.Username)
	}
	return fmt.Sprintf("%s · %s", cv.Username, cv.AuthLabel)
}
