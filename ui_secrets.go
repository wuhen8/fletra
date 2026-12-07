package main

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo"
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

func (d *desk) settingsSecretsPanel(c *ui.Context) {
	t := c.Theme()
	card(c, func() {
		settingsCardHeader(c, iconShield, L("加密变量"), L("密码、密钥等敏感内容加密保存；终端和编排脚本只引用变量名"), func() {
			if primaryIconButton(c, iconPlus, L("新增加密变量")).Clicked() {
				d.openSecretForm("add", "")
			}
		})
		ui.Text(c, L("值保存在本机加密保险库。列表默认只显示变量名和掩码；查看明文必须输入保护密码，修改只能整段覆盖，不提供就地编辑。")).FontSize(10).TextColor(t.TextMuted)
		divider(c)
		if d.app.SecretProtectionEnabled() {
			ui.Row(c).Gap(9).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, iconShield).Size(16, 16).TextColor(t.Accent)
				ui.Column(c).Gap(2).Grow(1).Children(func() {
					ui.Text(c, L("保护密码已设置")).FontSize(12).Bold()
					ui.Text(c, L("查看明文、覆盖已有变量时需要输入这个密码。")).FontSize(10).TextColor(t.TextMuted)
				})
				if ui.Button(c, L("修改保护密码")).Clicked() {
					d.openSecretForm("protect", "")
				}
			})
		} else {
			ui.Row(c).Gap(9).AlignItems(ui.Center).Padding(11, 10, 11, 10).
				Background(t.Warning.Alpha(0.08)).Radius(8).Children(func() {
				ui.Icon(c, iconShield).Size(16, 16).TextColor(t.Warning)
				ui.Column(c).Gap(2).Grow(1).Children(func() {
					ui.Text(c, L("还没有设置保护密码")).FontSize(12).Bold().TextColor(t.Warning)
					ui.Text(c, L("设置后才能添加或查看加密变量。密码只用于本机查看门禁，不随主机或编排包导出。")).FontSize(10).TextColor(t.TextMuted)
				})
				if ui.Button(c, L("设置保护密码")).Clicked() {
					d.openSecretForm("protect", "")
				}
			})
		}
		divider(c)
		ui.Text(c, L("终端代码块写作 {{secret.变量名}}；编排脚本使用环境变量 FLETRA_SECRET_变量名。值不会写入代码块或脚本，也不会进入任务日志。")).FontSize(10).TextColor(t.TextMuted)
		names := d.app.SecretVariableNames()
		if len(names) == 0 {
			ui.Text(c, L("还没有加密变量。点右上角「新增加密变量」创建第一条，例如 DEPLOY_TOKEN。")).FontSize(11).TextColor(t.TextMuted)
			return
		}
		for _, name := range names {
			name := name
			ui.Row(c).Padding(10).Gap(9).AlignItems(ui.Center).Radius(8).
				Background(t.Background).Border(1, t.Border).Children(func() {
				ui.Row(c).Size(28, 28).Radius(7).Background(t.Accent.Alpha(0.1)).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					ui.Icon(c, iconKey).Size(15, 15).TextColor(t.Accent)
				})
				ui.Column(c).Gap(3).Grow(1).Children(func() {
					ui.Text(c, name).Font("monospace").FontSize(12).Bold().SingleLine()
					ui.Text(c, L("值：")+"••••••••  ·  "+L("终端 ")+"{{secret."+name+"}}  ·  "+L("编排 ")+secretEnvName(name)).FontSize(9).TextColor(t.TextMuted).SingleLine()
				})
				if ui.Button(c, L("查看")).Clicked() {
					d.openSecretForm("reveal", name)
				}
				if ui.Button(c, L("覆盖")).Clicked() {
					d.openSecretForm("overwrite", name)
				}
				if ui.Button(c, L("删除")).Clicked() {
					if err := d.app.DeleteSecretVariable(name); err != nil {
						d.settingsErr = err.Error()
						return
					}
					d.settings = d.app.store.Settings()
					d.toast(L("加密变量已删除"))
				}
			})
		}
	})
	if d.secretModal {
		d.secretModalView(c)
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

func (d *desk) secretModalView(c *ui.Context) {
	if !d.secretModal {
		return
	}
	t := c.Theme()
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
	modalCard(c, modalOptions{
		Open:     &d.secretModal,
		Width:    520,
		Title:    title,
		Subtitle: subtitle,
	}, func() {
		if f.Mode == "protect" {
			if d.app.SecretProtectionEnabled() {
				ui.Field(c, L("原保护密码"), func() {
					ui.TextInput(c, &f.OldPassword).Height(34).Password().Label(L("原保护密码"))
				})
			}
			ui.Field(c, L("新保护密码"), func() {
				ui.TextInput(c, &f.NewPassword).Height(34).Password().Placeholder(L("至少 6 位")).Label(L("新保护密码"))
			})
			ui.Field(c, L("确认新密码"), func() {
				ui.TextInput(c, &f.Confirm).Height(34).Password().Label(L("确认新密码"))
			})
			ui.Text(c, L("保护密码只保存在本机配置的哈希中，用于查看门禁；忘记后需要清空加密变量重新添加。")).FontSize(10).TextColor(t.TextMuted)
		} else {
			if f.Mode == "add" {
				ui.Field(c, L("变量名"), func() {
					ui.TextInput(c, &f.Name).Height(34).Placeholder(L("例如 DEPLOY_TOKEN")).Label(L("变量名")).Font("monospace")
				}).Description(L("字母开头，只能包含字母、数字和下划线；会自动转成大写。"))
			} else {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, L("变量名")).FontSize(10).TextColor(t.TextMuted).Width(70)
					ui.Text(c, f.Name).Font("monospace").FontSize(12).Bold()
				})
			}
			if f.Mode == "reveal" && f.Revealed != "" {
				ui.Text(c, L("明文（关闭后不再显示）")).FontSize(10).TextColor(t.TextMuted)
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Text(c, f.Revealed).Font("monospace").FontSize(11).Selectable().MaxLines(6).Grow(1)
					if ui.Button(c, L("复制")).Clicked() {
						mygo.Clipboard.WriteText(f.Revealed)
						d.toast(L("已复制到剪贴板"))
					}
				})
			} else if f.Mode == "reveal" || f.Mode == "overwrite" {
				ui.Field(c, L("保护密码"), func() {
					ui.TextInput(c, &f.Password).Height(34).Password().Label(L("保护密码"))
				})
				if f.Mode == "overwrite" {
					ui.Field(c, L("新的加密内容"), func() {
						ui.TextArea(c, &f.Value).Height(90).Placeholder(L("整段覆盖原值")).Label(L("新的加密内容")).Font("monospace")
					})
				}
			} else {
				ui.Field(c, L("加密内容"), func() {
					ui.TextArea(c, &f.Value).Height(90).Placeholder(L("密码、Token 或密钥")).Label(L("加密内容")).Font("monospace")
				})
			}
		}
		if f.Err != "" {
			ui.Text(c, f.Err).FontSize(11).TextColor(t.Danger).Selectable()
		}
	}, func() {
		modalSpacer(c)
		modalCancelButton(c, func() { d.secretModal = false })
		action := L("保存")
		switch f.Mode {
		case "protect":
			action = ternary(d.app.SecretProtectionEnabled(), L("修改密码"), L("设置密码"))
		case "reveal":
			action = L("查看明文")
		case "overwrite":
			action = L("覆盖")
		}
		if ui.PrimaryButton(c, action).Clicked() {
			d.submitSecretForm()
		}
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
		d.settings = d.app.store.Settings()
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
		d.settings = d.app.store.Settings()
		d.secretModal = false
		f.Password, f.Value = "", ""
		d.toast(fmt.Sprintf(L("加密变量 %s 已保存"), normalizeSecretName(f.Name)))
	}
}
