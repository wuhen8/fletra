package ui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// secretForm drives the single modal used for protection password setup,
// adding, overwriting and revealing a secret.
type secretForm struct {
	Mode        string
	Name        string
	Value       string
	OldPassword string
	NewPassword string
	Confirm     string
	Password    string
	Revealed    string
	Err         string
}

func (d *desk) settingsSecretsPanel() {
	card(func() {
		settingsCardHeader(iconShield, L("加密变量"), L("密码、密钥等敏感内容加密保存；终端和编排脚本只引用变量名"), func() {
			primaryIconButton(iconPlus, L("新增加密变量")).OnClick(func() {
				d.openSecretForm("add", "")
			})
		})
		ui.Text(L("值保存在本机加密保险库。列表默认只显示变量名和掩码；查看明文必须输入保护密码，修改只能整段覆盖，不提供就地编辑。")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
		divider()
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if d.app.SecretProtectionEnabled() {
			ui.Row().Style(s.Gap(9), s.Align(s.Center)).Children(func() {
				ui.Icon(iconShield).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.Accent))
				ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
					ui.Text(L("保护密码已设置")).Style(s.FontSize(12), s.FontWeight(s.Bold))
					ui.Text(L("查看明文、覆盖已有变量时需要输入这个密码。")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
				})
				ui.Button(L("修改保护密码")).OnClick(func() {
					d.openSecretForm("protect", "")
				})
			})
		} else {
			// TODO(mygo 1.0): .Background(s.Palette.Warning.Alpha(0.08)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Gap(9), s.Align(s.Center), s.Padding(11, 10, 11, 10), s.Background(s.Palette.
				Warning.Alpha(0.08)), s.Radius(8)).Children(func() {
				ui.Icon(iconShield).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.Warning))
				ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
					ui.Text(L("还没有设置保护密码")).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(s.Palette.Warning))
					ui.Text(L("设置后才能添加或查看加密变量。密码只用于本机查看门禁，不随主机或编排包导出。")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
				})
				ui.Button(L("设置保护密码")).OnClick(func() {
					d.openSecretForm("protect", "")
				})
			})
		}
		divider()
		ui.Text(L("终端代码块写作 {{secret.变量名}}；编排脚本使用环境变量 FLETRA_SECRET_变量名。值不会写入代码块或脚本，也不会进入任务日志。")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
		names := d.app.SecretVariableNames()
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(names) == 0 {
			ui.Text(L("还没有加密变量。点右上角「新增加密变量」创建第一条，例如 DEPLOY_TOKEN。")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			return
		}
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, name := range names {
			name := name
			ui.Row().Style(s.Padding(10), s.Gap(9), s.Align(s.Center), s.Radius(8), s.Background(s.Palette.
				Background), s.BorderWidth(1), s.BorderColor(s.Palette.
				Border)).Children(func() {
				// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(s.Width(28), s.Height(28), s.Radius(7), s.Background(s.Palette.Accent.Alpha(0.1)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Icon(iconKey).Style(s.Width(15), s.Height(15), s.TextColor(s.Palette.Accent))
				})
				ui.Column().Style(s.Gap(3), s.Grow(1)).Children(func() {
					ui.Text(name).Style(s.Font("monospace"), s.FontSize(12), s.FontWeight(s.Bold), s.SingleLine(true))
					ui.Text(L("值：")+"••••••••  ·  "+L("终端 ")+"{{secret."+name+"}}  ·  "+L("编排 ")+secretEnvName(name)).Style(s.FontSize(9), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
				})
				ui.Button(L("查看")).OnClick(func() {
					d.openSecretForm("reveal", name)
				})
				ui.Button(L("覆盖")).OnClick(func() {
					d.openSecretForm("overwrite", name)
				})
				// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … }) (left as it is: the if has an init, an else, or leaves the function)
				if ui.Button(L("删除")).Clicked() {
					if err := d.app.DeleteSecretVariable(name); err != nil {
						d.settingsErr = err.Error()
						return
					}
					d.settings = d.app.Store.Settings()
					d.toast(L("加密变量已删除"))
				}
			})
		}
	})
	if d.secretModal {
		d.secretModalView()
	}
}

func (d *desk) openSecretForm(mode, name string) {
	if mode == "add" && !d.app.SecretProtectionEnabled() {
		d.settingsErr = L("请先设置保护密码")
		d.toastErr(d.settingsErr)
		return
	}
	d.settingsErr = ""
	d.secretForm = secretForm{Mode: mode, Name: name}
	d.secretModal = true
}

func (d *desk) secretModalView() {
	if !d.secretModal {
		return
	}

	f := &d.secretForm
	title, subtitle := L("新增加密变量"), L("加密保存，代码里只出现变量名")
	switch f.Mode {
	case "protect":
		title, subtitle = L("保护密码"), L("查看或覆盖加密变量前需要输入")
	case "overwrite":
		title, subtitle = L("覆盖加密变量"), L("输入保护密码后整段替换，原值不会显示")
		f.Name = normalizeSecretName(f.Name)
	case "reveal":
		title, subtitle = L("查看加密变量"), L("输入保护密码后才显示明文")
		f.Name = normalizeSecretName(f.Name)
	}
	modalCard(modalOptions{
		Open:     &d.secretModal,
		Width:    520,
		Title:    title,
		Subtitle: subtitle,
	}, func() {
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if f.Mode == "protect" {
			if d.app.SecretProtectionEnabled() {
				ui.Field(L("原保护密码"), func() {
					// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep f.OldPassword in a *ui.Signal and pass it
					ui.TextInput(bindStr(&f.OldPassword)).Password(true).Style(s.Height(34)).Label(L("原保护密码"))
				})
			}
			ui.Field(L("新保护密码"), func() {
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep f.NewPassword in a *ui.Signal and pass it
				ui.TextInput(bindStr(&f.NewPassword)).Password(true).Placeholder(L("至少 6 位")).Style(s.Height(34)).Label(L("新保护密码"))
			})
			ui.Field(L("确认新密码"), func() {
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep f.Confirm in a *ui.Signal and pass it
				ui.TextInput(bindStr(&f.Confirm)).Password(true).Style(s.Height(34)).Label(L("确认新密码"))
			})
			ui.Text(L("保护密码只保存在本机配置的哈希中，用于查看门禁；忘记后需要清空加密变量重新添加。")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
		} else {
			if f.Mode == "add" {
				ui.Field(L("变量名"), func() {
					// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep f.Name in a *ui.Signal and pass it
					ui.TextInput(bindStr(&f.Name)).Placeholder(L("例如 DEPLOY_TOKEN")).Style(s.Height(34), s.Font("monospace")).Label(L("变量名"))
				}).Description(L("字母开头，只能包含字母、数字和下划线；会自动转成大写。"))
			} else {
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Text(L("变量名")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.Width(70))
					ui.Text(f.Name).Style(s.Font("monospace"), s.FontSize(12), s.FontWeight(s.Bold))
				})
			}
			if f.Mode == "reveal" && f.Revealed != "" {
				ui.Text(L("明文（关闭后不再显示）")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
				ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Text(f.Revealed).Style(s.Font("monospace"), s.FontSize(11), s.MaxLines(6), s.Grow(1)).Selectable()
					ui.Button(L("复制")).OnClick(func() {
						mygo.Clipboard.WriteText(f.Revealed)
						d.toast(L("已复制到剪贴板"))
					})
				})
			} else if f.Mode == "reveal" || f.Mode == "overwrite" {
				ui.Field(L("保护密码"), func() {
					// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep f.Password in a *ui.Signal and pass it
					ui.TextInput(bindStr(&f.Password)).Password(true).Style(s.Height(34)).Label(L("保护密码"))
				})
				if f.Mode == "overwrite" {
					ui.Field(L("新的加密内容"), func() {
						// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep f.Value in a *ui.Signal and pass it
						ui.TextArea(bindStr(&f.Value)).Placeholder(L("整段覆盖原值")).Style(s.Height(90), s.Font("monospace")).Label(L("新的加密内容"))
					})
				}
			} else {
				ui.Field(L("加密内容"), func() {
					// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep f.Value in a *ui.Signal and pass it
					ui.TextArea(bindStr(&f.Value)).Placeholder(L("密码、Token 或密钥")).Style(s.Height(90), s.Font("monospace")).Label(L("加密内容"))
				})
			}
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if f.Err != "" {
			ui.Text(f.Err).Style(s.FontSize(11), s.TextColor(s.Palette.Danger)).Selectable()
		}
	}, func() {
		modalSpacer()
		modalCancelButton(func() { d.secretModal = false })
		action := L("保存")
		switch f.Mode {
		case "protect":
			action = ternary(d.app.SecretProtectionEnabled(), L("修改密码"), L("设置密码"))
		case "reveal":
			action = L("查看明文")
		case "overwrite":
			action = L("覆盖")
		}
		ui.PrimaryButton(action).OnClick(func() {
			d.submitSecretForm()
		})
	})
}

func (d *desk) submitSecretForm() {
	f := &d.secretForm
	f.Err = ""
	switch f.Mode {
	case "protect":
		if strings.TrimSpace(f.NewPassword) == "" || f.NewPassword != f.Confirm {
			f.Err = L("两次输入的新密码不一致")
			return
		}
		if err := d.app.SetSecretProtectionPassword(f.OldPassword, f.NewPassword); err != nil {
			f.Err = err.Error()
			return
		}
		d.settings = d.app.Store.Settings()
		d.secretModal = false
		f.OldPassword, f.NewPassword, f.Confirm = "", "", ""
		d.toast(L("保护密码已保存"))
		return
	case "reveal":
		if !d.app.VerifySecretProtection(f.Password) {
			f.Err = L("保护密码不正确")
			return
		}
		f.Revealed = d.app.SecretVariableValue(f.Name)
		f.Password = ""
		f.Err = ""
		return
	case "add", "overwrite":
		if f.Mode == "overwrite" && !d.app.VerifySecretProtection(f.Password) {
			f.Err = L("保护密码不正确")
			return
		}
		if err := d.app.SaveSecretVariable(f.Name, f.Value); err != nil {
			f.Err = err.Error()
			return
		}
		d.settings = d.app.Store.Settings()
		d.secretModal = false
		f.Password, f.Value = "", ""
		d.toast(fmt.Sprintf(L("加密变量 %s 已保存"), normalizeSecretName(f.Name)))
	}
}
