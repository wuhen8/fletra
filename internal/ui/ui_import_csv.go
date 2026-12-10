package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wuhen8/fletra/internal/hostimport"
)

const csvHostTemplate = "\ufeff名称,IP地址,端口,用户名,普通密码,普通用户密钥,认证凭据,分组,root执行密码,是否信任\n" +
	"示例-生产Web,192.0.2.10,22,deploy,,/home/deploy/.ssh/id_ed25519,,生产,root密码,yes\n" +
	"示例-测试DB,192.0.2.11,2222,root,,,测试运维,,,,no\n"

// openCSVImportForGroup opens the same CSV/TSV wizard with a group preset,
// used by the sidebar's group context menu.
func (d *desk) openCSVImportForGroup(group string) {
	d.csvGroup = group
	d.csvPath = ""
	d.csvData = hostimport.HostImport{}
	d.csvSel = map[int]bool{}
	d.csvErr = ""
	d.openCSVImport()
}

func (d *desk) openCSVImport() {
	d.csvModal = true
	d.csvErr = ""
	d.csvData = hostimport.HostImport{}
	d.csvSel = map[int]bool{}

	if d.csvPath != "" {
		d.loadCSV()
	}
}

func (d *desk) loadCSV() {
	d.csvErr = ""
	d.csvData = hostimport.HostImport{}
	d.csvSel = map[int]bool{}
	if strings.TrimSpace(d.csvPath) == "" {
		d.csvErr = L("请选择 CSV/TSV 文件")
		return
	}
	data, err := hostimport.ParseHostCSVFile(d.csvPath, d.csvGroup)
	if err != nil {
		d.csvErr = err.Error()
		return
	}
	d.csvData = data
	for i := range d.csvData.Hosts {
		h := &d.csvData.Hosts[i]
		if h.Err != "" || strings.TrimSpace(h.Credential) == "" {
			continue
		}
		h.CredentialID, h.Err = d.matchCredentialName(h.Credential)
	}
	for i, h := range d.csvData.Hosts {
		if h.Err == "" && !d.csvHostExists(h) {
			d.csvSel[i] = true
		}
	}
}

func (d *desk) matchCredentialName(name string) (string, string) {
	name = strings.TrimSpace(name)
	var matches []CredentialView
	for _, cv := range d.credentials {
		if strings.EqualFold(strings.TrimSpace(cv.Name), name) {
			matches = append(matches, cv)
		}
	}
	switch len(matches) {
	case 0:
		return "", L("凭据不存在：%s（无法登录）", name)
	case 1:
		return matches[0].ID, ""
	default:
		return "", L("凭据名称重复，请先在凭据库中去重：%s（无法登录）", name)
	}
}

func csvHostKey(address string, port int, credentialID, username string) string {
	if credentialID != "" {
		return fmt.Sprintf("%s:%d:cred:%s", address, port, credentialID)
	}
	return fmt.Sprintf("%s:%d:user:%s", address, port, username)
}

func (d *desk) csvHostExists(h hostimport.ImportedHost) bool {
	for _, existing := range d.hosts {
		if existing.Name == h.Name {
			return true
		}
		if csvHostKey(existing.Address, existing.Port, existing.CredentialID, existing.Username) ==
			csvHostKey(h.Address, h.Port, h.CredentialID, h.Username) {
			return true
		}
	}
	return false
}

func (d *desk) pickCSV() {
	go func() {
		defer d.recoverBackground("ui_import_csv")
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: d.win,
			Title:  L("选择 CSV / TSV 主机清单"),
			Filters: []mygo.FileFilter{
				{Name: L("主机清单"), Extensions: []string{"csv", "tsv", "txt"}},
			},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		d.update(func() {
			d.csvPath = paths[0]
			d.loadCSV()
		})
	}()
}

func (d *desk) csvImportView() {
	if !d.csvModal {
		return
	}

	modalCard(modalOptions{
		Open:     &d.csvModal,
		Width:    820,
		Title:    L("批量导入主机"),
		Subtitle: L("支持 CSV / TSV；可一次写入主机地址、端口、用户名、密码/密钥或凭据名称、root 执行密码与分组。"),
	}, func() {
		ui.Row().Style(s.Gap(8), s.Align(s.End)).Children(func() {
			ui.Field(L("主机清单文件"), func() {
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep d.csvPath in a *ui.Signal and pass it
				ui.TextInput(bindStr(&d.csvPath)).Placeholder("/path/to/hosts.csv").Style(s.Height(34)).Label(L("主机清单文件"))
			}).Style(s.Grow(1))
			ui.Button(L("浏览…")).OnClick(func() {
				d.pickCSV()
			})
			ui.Button(L("下载模板")).OnClick(func() {
				d.saveCSVTemplate()
			})
			ui.Button(L("读取")).OnClick(func() {
				d.loadCSV()
			})
		})

		ui.Row().Style(s.Gap(10), s.Align(s.End)).Children(func() {
			ui.Field(L("默认分组"), func() {
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep d.csvGroup in a *ui.Signal and pass it
				ui.TextInput(bindStr(&d.csvGroup)).Placeholder(L("未分组")).Style(s.Height(34)).Label(L("默认分组"))
			}).Style(s.Width(260))
		})
		ui.Text(L("空分组使用上面的默认值。用户名为 root 时直接以 root 执行；普通用户需要 root 执行时，由编排用 root 执行密码 su 提权。认证凭据按名称匹配；列顺序不限，按表头识别。「是否信任」填 yes/是/true 时，该主机首次连接会自动接受并保存指纹；不填或 no 时仍需首次确认。")).
			Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.MaxLines(3))

		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if d.csvErr != "" {
			ui.Text(d.csvErr).Style(s.FontSize(11), s.TextColor(s.Palette.Danger)).Selectable()
		}
		// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		for _, w := range d.csvData.Warnings {
			ui.Text(L("提示：")+w).Style(s.FontSize(10), s.TextColor(s.Palette.Warning)).Selectable()
		}

		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(d.csvData.Hosts) > 0 {
			ui.ScrollView().Style(s.Height(400)).Children(func() {
				ui.Column().Style(s.Gap(6)).Children(func() {
					shown := len(d.csvData.Hosts)
					if shown > 400 {
						shown = 400
					}
					for i := 0; i < shown; i++ {
						d.csvHostRow(i, d.csvData.Hosts[i])
					}
					if len(d.csvData.Hosts) > shown {
						ui.Textf(L("仅预览前 %d 行，导入时仍会处理全部 %d 行"), shown, len(d.csvData.Hosts)).
							Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
					}
				})
			})
		} else if d.csvErr == "" {
			ui.Text(L("选择文件后点击「读取」，这里会显示预览。")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
		}

	}, func() {
		valid, autoTrust := 0, 0
		for i, h := range d.csvData.Hosts {
			if d.csvSel[i] && h.Err == "" && !d.csvHostExists(h) {
				valid++
				if h.AutoTrust {
					autoTrust++
				}
			}
		}
		ui.Textf(L("已选择 %d / %d 台；同名或同地址同用户主机默认跳过。"), valid, len(d.csvData.Hosts)).
			Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.Grow(1))
		if autoTrust > 0 {
			ui.Textf(L("其中 %d 台首次连接将自动信任指纹"), autoTrust).Style(s.FontSize(10), s.TextColor(s.Palette.Warning), s.SingleLine(true))
		}
		// TODO(mygo 1.0): this handler changes d.csvSel[i], which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		ui.Button(L("全选可导入")).OnClick(func() {
			for i, h := range d.csvData.Hosts {
				if h.Err == "" && !d.csvHostExists(h) {
					d.csvSel[i] = true
				}
			}
		})
		modalCancelButton(func() { d.csvModal = false })
		btn := ui.PrimaryButton(fmt.Sprintf(L("导入 %d 台"), valid))
		btn.Disabled(valid == 0)
		btn.OnClick(func() {
			d.importCSVHosts()
		})
	})
}

func (d *desk) csvHostRow(idx int, h hostimport.ImportedHost) {
	exists := d.csvHostExists(h)
	on := d.csvSel[idx]
	row := ui.Row().Style(s.Padding(9, 10), s.Gap(10), s.Align(s.Center), s.Radius(8), s.Background(s.Palette.
		Background), s.BorderWidth(1), s.BorderColor(s.Palette.
		Border)).Children(func() {
		// TODO(mygo 1.0): ui.Checkbox takes a signal in 1.0, not a pointer: keep on in a *ui.Signal and pass it
		cb := ui.Checkbox(bindBool(&on), "").Label(L("导入 ") + h.Name).Disabled(h.Err != "" || exists)
		// TODO(mygo 1.0): Changed() is gone: .OnChange(fn) runs after the user changes the widget's value; ui.Watch or ui.Effect on its signal follow the app's writes too
		{
			d.csvSel[idx] = on
		}
		ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
			ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				ui.Text(h.Name).Style(s.FontSize(12), s.FontWeight(s.Bold))
				if h.Group != "" {
					// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Badge(h.Group).Style(s.Background(s.Palette.Accent.Alpha(0.12)), s.TextColor(s.Palette.Accent))
				}
				if h.Password != "" {
					// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Badge(L("普通密码")).Style(s.Background(s.Palette.Accent.Alpha(0.1)), s.TextColor(s.Palette.TextMuted))
				}
				if h.RootPassword != "" {
					// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Badge(L("root 执行密码")).Style(s.Background(s.Palette.Accent.Alpha(0.1)), s.TextColor(s.Palette.TextMuted))
				}
				if h.KeyPath != "" {
					// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Badge(L("密钥")).Style(s.Background(s.Palette.Accent.Alpha(0.1)), s.TextColor(s.Palette.TextMuted))
				}
				if h.Credential != "" {
					// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Badge(L("凭据 ")+h.Credential).Style(s.Background(s.Palette.Accent.Alpha(0.1)), s.TextColor(s.Palette.Accent))
				}
				if h.AutoTrust {
					// TODO(mygo 1.0): .Background(s.Palette.Warning.Alpha(0.12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Badge(L("自动信任首次指纹")).Style(s.Background(s.Palette.Warning.Alpha(0.12)), s.TextColor(s.Palette.Warning))
				}
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if exists {
					// TODO(mygo 1.0): .Background(s.Palette.Warning.Alpha(0.12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Badge(L("已存在")).Style(s.Background(s.Palette.Warning.Alpha(0.12)), s.TextColor(s.Palette.Warning))
				}
			})
			ui.Textf("%s:%d · %s", h.Address, h.Port, valueOr(h.Username, L("默认用户"))).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
			parts := []string{}
			if h.Username == "root" {
				parts = append(parts, L("root 直接执行"))
			} else if h.RootPassword != "" {
				parts = append(parts, L("root 执行走 su"))
			}
			if h.ProxyJump != "" {
				parts = append(parts, L("跳板机 ")+h.ProxyJump)
			}
			if len(parts) > 0 {
				ui.Text(strings.Join(parts, " · ")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
			}
			if h.Err != "" {
				ui.Text(L("第 ")+fmt.Sprint(h.Row)+L(" 行：")+h.Err).Style(s.FontSize(10), s.TextColor(s.Palette.Danger))
			}
		})
	})
	_ = row
}

func (d *desk) importCSVHosts() {
	added, skipped, failed, noRoot := 0, 0, 0, 0
	var firstErr string
	seenName := map[string]bool{}
	seenAddr := map[string]bool{}
	for _, existing := range d.hosts {
		seenName[existing.Name] = true
		seenAddr[csvHostKey(existing.Address, existing.Port, existing.CredentialID, existing.Username)] = true
	}
	for i, h := range d.csvData.Hosts {
		if !d.csvSel[i] || h.Err != "" {
			continue
		}
		addrKey := csvHostKey(h.Address, h.Port, h.CredentialID, h.Username)
		if seenName[h.Name] || seenAddr[addrKey] {
			skipped++
			continue
		}
		in := HostInput{
			Name:                    h.Name,
			Address:                 h.Address,
			Port:                    h.Port,
			Group:                   h.Group,
			RootPassword:            h.RootPassword,
			RootPasswordChanged:     h.RootPassword != "",
			AuthMode:                AuthAuto,
			ProxyJump:               h.ProxyJump,
			AutoTrustHostKey:        h.AutoTrust,
			AutoTrustHostKeyChanged: true,
			Source:                  "csv",
		}
		if h.CredentialID != "" {
			in.CredentialID = h.CredentialID
		} else {
			in.Username = h.Username
			in.Password = h.Password
			in.PasswordChanged = h.Password != ""
			in.KeyPath = h.KeyPath
		}
		_, err := NewHosts(d.app).Save(in)
		if err != nil {
			failed++
			if firstErr == "" {
				firstErr = err.Error()
			}
			continue
		}
		if h.Group != "" {
			_ = d.app.Store.AddGroup(h.Group)
		}
		if h.Username != "root" && h.RootPassword == "" {
			noRoot++
		}
		seenName[h.Name] = true
		seenAddr[addrKey] = true
		added++
	}
	d.reloadHosts()
	if added > 0 {
		d.csvModal = false
	}
	msg := fmt.Sprintf(L("已导入 %d 台主机"), added)
	if skipped > 0 {
		msg += fmt.Sprintf(L("，跳过 %d 台已存在"), skipped)
	}
	if failed > 0 {
		msg += fmt.Sprintf(L("，%d 台失败"), failed)
	}
	if noRoot > 0 {
		msg += fmt.Sprintf(L("；%d 台未填写 root 执行密码，暂不能 root 执行"), noRoot)
	}
	if firstErr != "" {
		d.toastErr(msg + "：" + firstErr)
	} else {
		d.toast(msg)
	}
}

func (d *desk) saveCSVTemplate() {
	dir := ""
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		candidate := filepath.Join(home, "Downloads")
		if info, statErr := os.Stat(candidate); statErr == nil && info.IsDir() {
			dir = candidate
		} else {
			dir = home
		}
	}
	if dir == "" {
		dir = d.app.Dir
	}
	if err := os.MkdirAll(dir, 0o755); err != nil {
		d.toastErr(L("下载模板失败：") + err.Error())
		return
	}
	path := filepath.Join(dir, "fletra-hosts-template.csv")
	for i := 2; ; i++ {
		if _, err := os.Stat(path); os.IsNotExist(err) {
			break
		}
		path = filepath.Join(dir, fmt.Sprintf("fletra-hosts-template-%d.csv", i))
	}
	if err := os.WriteFile(path, []byte(csvHostTemplate), 0o644); err != nil {
		d.toastErr(L("下载模板失败：") + err.Error())
		return
	}
	d.toast(L("CSV 模板已下载到 ") + path)
}
