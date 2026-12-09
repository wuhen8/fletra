package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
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

func (d *desk) csvImportView(c *ui.Context) {
	if !d.csvModal {
		return
	}
	t := c.Theme()
	modalCard(c, modalOptions{
		Open:     &d.csvModal,
		Width:    820,
		Title:    L("批量导入主机"),
		Subtitle: L("支持 CSV / TSV；可一次写入主机地址、端口、用户名、密码/密钥或凭据名称、root 执行密码与分组。"),
	}, func() {
		ui.Row(c).Gap(8).AlignItems(ui.End).Children(func() {
			ui.Field(c, L("主机清单文件"), func() {
				ui.TextInput(c, &d.csvPath).Height(34).Placeholder("/path/to/hosts.csv").Label(L("主机清单文件"))
			}).Grow(1)
			if ui.Button(c, L("浏览…")).Clicked() {
				d.pickCSV()
			}
			if ui.Button(c, L("下载模板")).Clicked() {
				d.saveCSVTemplate()
			}
			if ui.Button(c, L("读取")).Clicked() {
				d.loadCSV()
			}
		})

		ui.Row(c).Gap(10).AlignItems(ui.End).Children(func() {
			ui.Field(c, L("默认分组"), func() {
				ui.TextInput(c, &d.csvGroup).Height(34).Placeholder(L("未分组")).Label(L("默认分组"))
			}).Width(260)
		})
		ui.Text(c, L("空分组使用上面的默认值。用户名为 root 时直接以 root 执行；普通用户需要 root 执行时，由编排用 root 执行密码 su 提权。认证凭据按名称匹配；列顺序不限，按表头识别。「是否信任」填 yes/是/true 时，该主机首次连接会自动接受并保存指纹；不填或 no 时仍需首次确认。")).
			FontSize(10).TextColor(t.TextMuted).MaxLines(3)

		if d.csvErr != "" {
			ui.Text(c, d.csvErr).FontSize(11).TextColor(t.Danger).Selectable()
		}
		for _, w := range d.csvData.Warnings {
			ui.Text(c, L("提示：")+w).FontSize(10).TextColor(t.Warning).Selectable()
		}

		if len(d.csvData.Hosts) > 0 {
			ui.Scroll(c).Height(400).Children(func() {
				ui.Column(c).Gap(6).Children(func() {
					shown := len(d.csvData.Hosts)
					if shown > 400 {
						shown = 400
					}
					for i := 0; i < shown; i++ {
						d.csvHostRow(c, i, d.csvData.Hosts[i])
					}
					if len(d.csvData.Hosts) > shown {
						ui.Textf(c, L("仅预览前 %d 行，导入时仍会处理全部 %d 行"), shown, len(d.csvData.Hosts)).
							FontSize(10).TextColor(t.TextMuted)
					}
				})
			})
		} else if d.csvErr == "" {
			ui.Text(c, L("选择文件后点击「读取」，这里会显示预览。")).FontSize(12).TextColor(t.TextMuted)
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
		ui.Textf(c, L("已选择 %d / %d 台；同名或同地址同用户主机默认跳过。"), valid, len(d.csvData.Hosts)).
			FontSize(10).TextColor(t.TextMuted).Grow(1)
		if autoTrust > 0 {
			ui.Textf(c, L("其中 %d 台首次连接将自动信任指纹"), autoTrust).FontSize(10).TextColor(t.Warning).SingleLine()
		}
		if ui.Button(c, L("全选可导入")).Clicked() {
			for i, h := range d.csvData.Hosts {
				if h.Err == "" && !d.csvHostExists(h) {
					d.csvSel[i] = true
				}
			}
		}
		modalCancelButton(c, func() { d.csvModal = false })
		btn := ui.PrimaryButton(c, fmt.Sprintf(L("导入 %d 台"), valid))
		btn.Disabled(valid == 0)
		if btn.Clicked() {
			d.importCSVHosts()
		}
	})
}

func (d *desk) csvHostRow(c *ui.Context, idx int, h hostimport.ImportedHost) {
	t := c.Theme()
	exists := d.csvHostExists(h)
	on := d.csvSel[idx]
	row := ui.Row(c).Padding(9, 10).Gap(10).AlignItems(ui.Center).Radius(8).
		Background(t.Background).Border(1, t.Border).Children(func() {
		cb := ui.Checkbox(c, &on, "").Label(L("导入 ") + h.Name).Disabled(h.Err != "" || exists)
		if cb.Changed() {
			d.csvSel[idx] = on
		}
		ui.Column(c).Gap(2).Grow(1).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, h.Name).FontSize(12).Bold()
				if h.Group != "" {
					ui.Badge(c, h.Group).Background(t.Accent.Alpha(0.12)).TextColor(t.Accent)
				}
				if h.Password != "" {
					ui.Badge(c, L("普通密码")).Background(t.Accent.Alpha(0.1)).TextColor(t.TextMuted)
				}
				if h.RootPassword != "" {
					ui.Badge(c, L("root 执行密码")).Background(t.Accent.Alpha(0.1)).TextColor(t.TextMuted)
				}
				if h.KeyPath != "" {
					ui.Badge(c, L("密钥")).Background(t.Accent.Alpha(0.1)).TextColor(t.TextMuted)
				}
				if h.Credential != "" {
					ui.Badge(c, L("凭据 ")+h.Credential).Background(t.Accent.Alpha(0.1)).TextColor(t.Accent)
				}
				if h.AutoTrust {
					ui.Badge(c, L("自动信任首次指纹")).Background(t.Warning.Alpha(0.12)).TextColor(t.Warning)
				}
				if exists {
					ui.Badge(c, L("已存在")).Background(t.Warning.Alpha(0.12)).TextColor(t.Warning)
				}
			})
			ui.Textf(c, "%s:%d · %s", h.Address, h.Port, valueOr(h.Username, L("默认用户"))).FontSize(10).TextColor(t.TextMuted).SingleLine()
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
				ui.Text(c, strings.Join(parts, " · ")).FontSize(10).TextColor(t.TextMuted).SingleLine()
			}
			if h.Err != "" {
				ui.Text(c, L("第 ")+fmt.Sprint(h.Row)+L(" 行：")+h.Err).FontSize(10).TextColor(t.Danger)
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
