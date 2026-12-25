package ui

import (
	"runtime"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wuhen8/fletra/internal/localshell"
	"github.com/wuhen8/fletra/internal/theme"
)

type settingsNavItem struct {
	Key   string
	Label string
	Desc  string
	Icon  *ui.SVG
}

var settingsNavItems = []settingsNavItem{
	{Key: "appearance", Label: "外观", Desc: "主题与界面明暗", Icon: iconSun},
	{Key: "language", Label: "语言", Desc: "界面显示语言", Icon: iconGlobe},
	{Key: "terminal", Label: "终端", Desc: "复制、右键与命令发送", Icon: iconTerminal},
	{Key: "ssh", Label: "SSH 与连接", Desc: "只读同步 SSH 配置", Icon: iconNetwork},
	{Key: "agent", Label: "MQTT Agent", Desc: "自动发现设备与远程命令", Icon: iconActivity},
	{Key: "credentials", Label: "凭据库", Desc: "密码、私钥与证书", Icon: iconKey},
	{Key: "secrets", Label: "加密变量", Desc: "敏感内容与显示密码", Icon: iconShield},
	{Key: "logs", Label: "任务日志", Desc: "任务成功与失败记录", Icon: iconFile},
	{Key: "shortcuts", Label: "快捷键", Desc: "常用操作键盘入口", Icon: iconKeyboard},
	{Key: "about", Label: "关于", Desc: "版本、更新与 GitHub 加速", Icon: iconInfo},
}

func validSettingsTab(tab string) bool {
	for _, item := range settingsNavItems {
		if item.Key == tab {
			return true
		}
	}
	return false
}

func settingsTabMeta(tab string) (string, string) {
	for _, item := range settingsNavItems {
		if item.Key == tab {
			return L(item.Label), L(item.Desc)
		}
	}
	return L("设置"), L("应用偏好")
}

func (d *desk) settingsView() {
	if !validSettingsTab(d.settingsTab) {
		d.setSettingsTab("terminal")
	}
	ui.Row().Style(s.Width(s.Fill), s.Height(s.Fill), s.Grow(1), s.Shrink(1), s.Basis(0), s.MinHeight(0), s.Padding(16, 20, 16, 20), s.Gap(16)).Children(func() {
		d.settingsNav()
		ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Grow(1), s.Shrink(1), s.Basis(0), s.MinHeight(0)).Children(func() {
			ui.Dynamic(func() {
				d.buildRegion(func() {
					d.settingsContentVer.Get()
					d.settingsContent()
				})
			})
		})
	})
}

func (d *desk) settingsContent() {
	d.scrollPane("ui_settings_pages.go:1").Style(s.Grow(1), s.Shrink(1), s.Basis(0), s.MinHeight(0)).Children(func() {
		ui.Column().Style(s.Gap(14), s.Padding(0, 0, 8, 0)).Children(func() {
			title, subtitle := settingsTabMeta(d.settingsTab)
			ui.Column().Style(s.Gap(3)).Children(func() {
				ui.Text(title).Style(s.FontSize(20), s.FontWeight(s.Bold))
				ui.Text(subtitle).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			})
			switch d.settingsTab {
			case "appearance":
				d.settingsAppearancePanel()
			case "language":
				d.settingsLanguagePanel()
			case "ssh":
				d.settingsSSHPanel()
			case "agent":
				d.settingsAgentPanel()
			case "credentials":
				d.settingsCredentialsPanel()
			case "secrets":
				d.settingsSecretsPanel()
			case "logs":
				d.settingsLogPanel()
			case "shortcuts":
				d.settingsShortcutsPanel()
			case "about":
				d.settingsAboutPanel()
			default:
				d.settingsTerminalPanel()
			}
		})
	})
	d.settingsActions()
}

func (d *desk) settingsNavSignal() *ui.Signal[string] {
	if d.settingsNavSel == nil {
		d.settingsNavSel = ui.NewSignal(d.settingsTab)
	}
	return d.settingsNavSel
}

func (d *desk) setSettingsTab(tab string) {
	if !validSettingsTab(tab) {
		tab = "terminal"
	}
	changed := d.settingsTab != tab
	d.settingsTab = tab
	if d.settingsNavSel != nil && d.settingsNavSel.Peek() != tab {
		d.settingsNavSel.Set(tab)
	}
	if changed {
		d.bumpSettingsContent()
	}
}

func (d *desk) syncSettingsNav() {
	if d.settingsNavSel != nil && d.settingsNavSel.Peek() != d.settingsTab {
		d.settingsNavSel.Set(d.settingsTab)
	}
}

// installSettingsNavWatch maps the native list's selection signal onto the
// selected settings page. Only the right content region refreshes, so the
// navigation list keeps its focus, scroll offset and keyboard position.
func (d *desk) installSettingsNavWatch() {
	if d.settingsNavWatched {
		return
	}
	d.settingsNavWatched = true
	sel := d.settingsNavSignal()
	ui.Watch(func() string { return sel.Get() }, func(v, _ string) {
		if !validSettingsTab(v) || v == d.settingsTab {
			return
		}
		d.settingsTab = v
		d.bumpSettingsContent()
	})
}

func (d *desk) bumpSettingsContent() {
	d.ensureViewSignals()
	d.syncTextSignals()
	d.settingsContentVer.Set(d.settingsContentVer.Get() + 1)
}

func (d *desk) settingsNav() {
	ui.Column().Style(s.Width(224), s.NoShrink(true), s.Height(s.Fill), s.MinHeight(0), s.Padding(10), s.Gap(4), s.Radius(14), s.Background(s.Palette.
		Surface), s.BorderWidth(1), s.BorderColor(s.Palette.
		Border)).Children(func() {
		ui.Text(L("设置项")).Style(s.FontSize(10), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted), s.Padding(7, 6, 7, 6))
		list := ui.List(settingsNavItems, func(item settingsNavItem) string { return item.Key }, func(item settingsNavItem, r ui.ListRow) {
			ui.Dynamic(func() {
				d.withViewLock(func() {
					active := r.Selected()
					row := ui.Row().Style(s.Width(s.Fill), s.Padding(9, 10, 9, 10), s.Gap(9), s.Align(s.Center), s.Hover(s.Background(s.Palette.SurfaceHover)))
					row.Tooltip(L(item.Label))
					row.Children(func() {
						ui.Icon(item.Icon).Style(s.Width(16), s.Height(16), s.TextColor(ternary(active, s.Palette.Accent, s.Palette.TextMuted)))
						ui.Column().Style(s.Gap(1), s.Grow(1)).Children(func() {
							ui.Text(L(item.Label)).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(ternary(active, s.Palette.Accent, s.Palette.Text)))
							ui.Text(L(item.Desc)).Style(s.FontSize(9), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
						})
					})
				})
			})
		}).Select(d.settingsNavSignal()).
			RowLabel(func(item settingsNavItem) string { return L(item.Label) }).
			RowStyle(s.Radius(8)).
			KeepAccent().
			SelectionColor(s.Palette.Accent.Alpha(0.10)).
			SelectionTextColor(s.Palette.Text).
			Style(s.Grow(1), s.Shrink(1), s.Basis(0), s.MinHeight(0), s.Gap(2))
		d.settingsNavEl = list.Element
	})
}

func (d *desk) settingsActions() {
	ui.Row().Style(s.Width(s.Fill), s.NoShrink(true), s.Padding(10, 0, 0, 0), s.Gap(8), s.Align(s.Center), s.BorderColor(s.Palette.
		Border), s.BorderWidth(1, 0, 0, 0)).Children(func() {
		if d.settingsErr != "" {
			ui.Text(d.settingsErr).Style(s.FontSize(10), s.TextColor(s.Palette.Danger), s.Grow(1), s.MaxLines(2))
		} else if d.settingsMsg != "" {
			ui.Text(d.settingsMsg).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.Grow(1), s.MaxLines(2))
		} else {
			ui.Text(L("设置保存后立即生效")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.Grow(1))
		}
		ui.Button(L("恢复默认")).OnClick(func() {
			secrets, salt, hash := d.settings.SecretVariables, d.settings.SecretProtectSalt, d.settings.SecretProtectHash
			d.settings = defaultSettings()
			d.settings.SecretVariables, d.settings.SecretProtectSalt, d.settings.SecretProtectHash = secrets, salt, hash
			d.applyThemeSource()
			d.termViewMode = normalizeTerminalView(d.settings.TerminalView)
			d.settingsErr = ""
			d.settingsMsg = ""
			d.updateSeq++
			d.updateState = updateState{}
		})
		primaryIconButton(iconCheck, L("保存设置")).OnClick(func() {
			d.saveSettings(false)
		})
	})
}

func settingsCardHeader(icon *ui.SVG, title, subtitle string, extra func()) {
	ui.Row().Style(s.Gap(9), s.Align(s.Center)).Children(func() {
		ui.Row().Style(s.Width(30), s.Height(30), s.Radius(8), s.Background(s.Palette.Accent.Alpha(0.12)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
			ui.Icon(icon).Style(s.Width(16), s.Height(16), s.TextColor(s.Palette.Accent))
		})
		ui.Column().Style(s.Gap(1), s.Grow(1)).Children(func() {
			ui.Text(title).Style(s.FontSize(15), s.FontWeight(s.Bold))
			ui.Text(subtitle).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
		})
		if extra != nil {
			extra()
		}
	})
}

func (d *desk) settingsAppearancePanel() {
	card(func() {
		settingsCardHeader(iconSun, L("应用主题"), L("亮色、暗色或跟随系统"), nil)
		ui.Field(L("主题模式"), func() {
			choice := ui.NewSignal(theme.ModeIndex(d.settings.Theme))
			segmented := ui.Segmented(choice,
				L("跟随系统"), L("浅色"), L("深色"),
			).FillEqually().Label(L("主题模式"))
			segmented.OnChange(func() {
				d.chooseThemeMode(theme.ModeAt(choice.Get()))
			})
		}).Description(L("选择后立即应用并保存；终端 ANSI 配色仍在「终端」页单独设置。"))
		ui.Text(L("跟随系统会随桌面外观自动切换；固定模式会覆盖系统设置。")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
		divider()
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Text(L("当前主题")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Width(90))
			ui.Text(theme.ModeLabel(d.settings.Theme)).Style(s.FontSize(12), s.FontWeight(s.Bold), s.Grow(1))
		})
	})
}

func (d *desk) settingsLanguagePanel() {
	card(func() {
		settingsCardHeader(iconGlobe, L("界面语言"), L("切换整个应用的语言；保存设置后立即生效"), nil)
		ui.Field(L("语言"), func() {
			label := languageLabel(d.settings.Language)
			opts := make([]string, 0, len(supportedLanguages))
			for _, item := range supportedLanguages {
				opts = append(opts, item.Label)
			}
			d.selectValue("settings.language", label, opts, func(v string) {
				label = v
				d.settings.Language = languageCode(label)
			}).Label(L("界面语言"))
		}).Description(L("当前支持简体中文和 English。语言偏好保存在配置中，下次启动继续使用。"))
		ui.Text(L("新增语言只需增加对应的语言包，不需要修改各个页面。")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
		divider()
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Text(L("当前语言")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Width(90))
			ui.Text(languageLabel(currentLocale())).Style(s.FontSize(12), s.FontWeight(s.Bold), s.Grow(1))
		})
		ui.Text(L("保存设置后，导航、页面、弹窗、提示和错误信息会切换到所选语言。")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
	})
}

func (d *desk) settingsTerminalPanel() {
	card(func() {
		settingsCardHeader(iconSettings, L("终端外观"), L("字体、配色、光标与回滚缓冲；修改立即预览，保存后持久化"), nil)
		ui.Field(L("终端字体"), func() {
			d.textField(&d.settings.TerminalFontFamily).Placeholder("monospace").Style(s.Height(32)).Label(L("终端字体"))
		}).Description(L("填写系统已安装的等宽字体；留空或字体不可用时回退到系统等宽字体。"))
		ui.Field(L("字号"), func() {
			label := terminalFontSizeLabel(d.settings.TerminalFontSize)
			opts := make([]string, 0, len(terminalFontSizes))
			for _, n := range terminalFontSizes {
				opts = append(opts, itoa(n))
			}
			d.selectValue("settings.terminal.font_size", label, opts, func(v string) {
				label = v
				d.settings.TerminalFontSize = terminalFontSizeValue(label)
			}).Label(L("字号"))
		}).Description(L("终端字符大小；修改后列数和行数会按窗口重新计算。"))
		ui.Field(L("行高"), func() {
			label := terminalLineHeightLabel(d.settings.TerminalLineHeight)
			opts := make([]string, 0, len(terminalLineHeights))
			for _, n := range terminalLineHeights {
				opts = append(opts, terminalLineHeightLabel(n))
			}
			d.selectValue("settings.terminal.line_height", label, opts, func(v string) {
				label = v
				d.settings.TerminalLineHeight = terminalLineHeightValue(label)
			}).Label(L("行高"))
		}).Description(L("行高倍数，默认 1.22；调大后每屏显示的行数会减少。"))
		ui.Field(L("内边距"), func() {
			label := terminalPaddingLabel(d.settings.TerminalPadding)
			opts := make([]string, 0, len(terminalPaddings))
			for _, n := range terminalPaddings {
				opts = append(opts, itoa(n))
			}
			d.selectValue("settings.terminal.padding", label, opts, func(v string) {
				label = v
				d.settings.TerminalPadding = terminalPaddingValue(label)
			}).Label(L("内边距"))
		}).Description(L("终端内容与画布边缘之间的留白，单位像素。"))
		ui.Field(L("配色"), func() {
			label := terminalThemeLabel(d.settings.TerminalTheme)
			opts := []string{L("深色"), L("浅色"), "Solarized Dark", "Dracula"}
			d.selectValue("settings.terminal.theme", label, opts, func(v string) {
				label = v
				d.settings.TerminalTheme = terminalThemeValue(label)
			}).Label(L("配色"))
		}).Description(L("配色同时决定背景、默认前景、光标和选区颜色。"))
		ui.Field(L("光标"), func() {
			label := terminalCursorLabel(d.settings.TerminalCursorStyle)
			opts := []string{L("方块"), L("竖线"), L("下划线")}
			d.selectValue("settings.terminal.cursor", label, opts, func(v string) {
				label = v
				d.settings.TerminalCursorStyle = terminalCursorValue(label)
			}).Label(L("光标"))
		}).Description(L("光标形状只影响显示，不改变输入或程序行为。"))
		ui.Checkbox(bindBool(&d.settings.TerminalDisableIME), L("关闭输入法组合（适合 Vim 普通模式）"))
		ui.Text(L("默认不勾选，由系统输入法组合中文再发送；勾选后键盘按键直接发送，不经过输入法。")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
		ui.Field(L("回滚缓冲"), func() {
			label := terminalScrollbackLabel(d.settings.TerminalScrollback)
			opts := make([]string, 0, len(terminalScrollbacks))
			for _, n := range terminalScrollbacks {
				opts = append(opts, terminalScrollbackLabel(n))
			}
			d.selectValue("settings.terminal.scrollback", label, opts, func(v string) {
				label = v
				d.settings.TerminalScrollback = terminalScrollbackValue(label)
			}).Label(L("回滚缓冲"))
		}).Description(L("向上回看保留的最大行数；保存后应用到已打开终端，缓冲越大占用内存越多。"))
		ui.Text(L("修改会实时预览；点击页面底部保存设置后写入配置。")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
	})
	card(func() {
		settingsCardHeader(iconTerminal, L("终端行为"), L("这些偏好应用到 SSH 终端和本地终端"), nil)
		ui.Field(L("默认终端视图"), func() {
			viewLabel := terminalViewLabel(d.settings.TerminalView)
			opts := []string{L("标签视图"), L("平铺视图")}
			d.selectValue("settings.terminal.view", viewLabel, opts, func(v string) {
				viewLabel = v
				if viewLabel == L("平铺视图") {
					d.settings.TerminalView = "tiles"
				} else {
					d.settings.TerminalView = "tabs"
				}
			}).Label(L("默认终端视图"))
		}).Description(L("标签视图一次显示一个主机；平铺视图把所有已打开主机平铺在一个窗口里。"))
		ui.Field(L("本地终端 Shell"), func() {
			label := localShellLabel(d.settings.LocalShell)
			d.selectValue("settings.terminal.local_shell", label, localShellOptions(), func(v string) {
				label = v
				d.settings.LocalShell = localShellValue(label)
			}).Label(L("本地终端 Shell"))
		}).Description(localShellDescription())
		ui.Text(L("同步输入只在平铺视图的终端菜单中提供；标签视图不广播输入；平铺时已打开的所有终端（含本地终端）一起同步。")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
		divider()
		ui.Checkbox(bindBool(&d.settings.AutoCopySelection), L("选中文本后自动复制到剪贴板"))
		ui.Text(L("开启后鼠标抬起即复制并清除选区；关闭后拖选保留高亮，用 ⌘/Ctrl+C 或右键菜单复制。")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
		ui.Field(L("右键行为"), func() {
			rightClick := L("显示终端菜单")
			if d.settings.RightClickPaste {
				rightClick = L("直接粘贴")
			}
			opts := []string{L("显示终端菜单"), L("直接粘贴")}
			d.selectValue("settings.terminal.right_click", rightClick, opts, func(v string) {
				rightClick = v
				d.settings.RightClickPaste = rightClick == L("直接粘贴")
			}).Label(L("终端右键行为"))
		}).Description(L("直接粘贴只在终端已连接时生效；未连接时右键仍会显示菜单。"))
		checkValue(!d.settings.SkipMultilinePasteConfirm, L("粘贴多行文本前先确认"), func(v bool) {
			d.settings.SkipMultilinePasteConfirm = !v
		})
		ui.Text(L("多行内容会先打开预览，可编辑、去掉代码围栏后再发送；单行文本始终直接粘贴。")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
		checkValue(!d.settings.SkipCloseConfirm, L("关闭连接中的终端前先确认"), func(v bool) {
			d.settings.SkipCloseConfirm = !v
		})
		ui.Text(L("关闭确认弹窗里的「下次不再询问」会关闭这项提醒，可随时在这里重新开启。")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
		divider()
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Textf(L("常用命令块：%d 个"), len(d.settings.CommandBlocks)).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.Grow(1))
			ui.Button(L("新建代码块")).OnClick(func() {
				d.openCommands()
			})
		})
	})
	card(func() {
		settingsCardHeader(iconFile, L("终端执行日志"), L("记录单机与批量终端命令，默认关闭"), nil)
		ui.Checkbox(bindBool(&d.settings.LogEnabled), L("启用终端执行日志"))
		ui.Field(L("日志目录"), func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				d.textField(&d.settings.LogDir).Placeholder("~/Fletra/Logs").Style(s.Height(34), s.Grow(1)).Label(L("终端日志目录"))
				ui.Button(L("浏览…")).OnClick(func() {
					d.pickDirectory(&d.settings.LogDir)
				})
			})
		}).Description(L("只记录单机与批量终端命令，不包含任务日志；目录必须可创建。"))
		ui.Field(L("文件名"), func() {
			d.textField(&d.settings.LogFileName).Placeholder("fletra-${date}.log").Style(s.Height(34)).Label(L("终端日志文件名"))
		}).Description(L("支持 ${date}、${time}、${datetime}、${host}、${hostid}、${address}、${group}、${user}、${runas}、${kind}、${runid}。"))
	})
}

func (d *desk) settingsSSHPanel() {
	card(func() {
		settingsCardHeader(iconRefresh, L("SSH 配置同步"), L("启动时自动只读导入到指定分组（默认 ssh_config），不修改原文件"), nil)
		ui.Field(L("配置文件"), func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				d.textField(&d.settings.SSHConfigPath).Placeholder(defaultSSHConfigPath()).Style(s.Height(34), s.Grow(1)).Label(L("SSH 配置文件"))
				ui.Button(L("浏览…")).OnClick(func() {
					d.pickFile(&d.settings.SSHConfigPath, L("选择 SSH 配置文件"))
				})
			})
		})
		ui.Field(L("目标分组"), func() {
			label := groupDisplayName(d.settings.SSHConfigGroup)
			opts := d.hostGroups()
			if !containsSSHGroup(opts, "ssh_config") {
				opts = append(opts, "ssh_config")
			}
			if !containsSSHGroup(opts, label) {
				opts = append(opts, label)
			}
			d.selectValue("settings.ssh.group", label, opts, func(v string) {
				label = v
				d.settings.SSHConfigGroup = label
			}).Label(L("SSH 同步目标分组"))
		}).Description(L("默认同步到「ssh_config」，分组不存在时会自动创建；改选分组后，之前由 SSH 配置同步的主机会跟着移动。"))
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Button(L("立即同步")).OnClick(func() {
				d.syncSSHNow()
			})
			ui.Text(L("同名主机只更新之前由 SSH 配置同步来的条目，手工添加的主机不会被覆盖。")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.Grow(1), s.MaxLines(2))
		})
	})
}

func (d *desk) settingsLogPanel() {
	card(func() {
		settingsCardHeader(iconFile, L("任务日志"), L("按脚本是否实际开始执行分流成功与失败，默认关闭"), nil)
		ui.Text(L("成功日志记录已经连上主机并开始执行脚本的记录，包含主机 IP、开始时间、stdout/stderr 和退出码；脚本退出码非 0、有 stderr 或结果物收集失败仍归成功日志。失败日志只记录还没开始执行的情况，例如密码/密钥错误、网络不通、连接或上传脚本失败。")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
		ui.Checkbox(bindBool(&d.settings.TaskLogEnabled), L("启用任务日志"))
		ui.Field(L("成功日志目录"), func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				d.textField(&d.settings.TaskLogSuccessDir).Placeholder("~/Fletra/Logs/Tasks").Style(s.Height(34), s.Grow(1)).Label(L("成功日志目录"))
				ui.Button(L("浏览…")).OnClick(func() {
					d.pickDirectory(&d.settings.TaskLogSuccessDir)
				})
			})
		})
		ui.Field(L("成功日志文件名"), func() {
			d.textField(&d.settings.TaskLogSuccessName).Placeholder("task-success-${date}.log").Style(s.Height(34)).Label(L("成功日志文件名"))
		})
		ui.Field(L("失败日志目录"), func() {
			ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
				d.textField(&d.settings.TaskLogFailureDir).Placeholder("~/Fletra/Logs/Tasks").Style(s.Height(34), s.Grow(1)).Label(L("失败日志目录"))
				ui.Button(L("浏览…")).OnClick(func() {
					d.pickDirectory(&d.settings.TaskLogFailureDir)
				})
			})
		})
		ui.Field(L("失败日志文件名"), func() {
			d.textField(&d.settings.TaskLogFailureName).Placeholder("task-failure-${date}.log").Style(s.Height(34)).Label(L("失败日志文件名"))
		}).Description(L("支持 ${date}、${time}、${datetime}、${host}、${hostid}、${address}、${group}、${user}、${runas}、${kind}、${runid}、${task}、${taskid}、${flow}、${flowid}、${status}。成功与失败可以放在同一目录，也可以分开。"))
	})
}

func (d *desk) settingsCredentialsPanel() {
	card(func() {
		settingsCardHeader(iconKey, L("凭据库"), L("可添加多个「用户名 + 密码」或「私钥 + 证书 + 可选口令」；主机编辑时选择使用哪一个"), func() {
			primaryIconButton(iconPlus, L("添加凭据")).OnClick(func() {
				d.openCredential(nil)
			})
		})
		ui.Text(L("凭据只保存一份，可被多台主机复用；密码和口令加密保存在本机保险库中。")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
		if d.credErr != "" {
			ui.Text(d.credErr).Style(s.FontSize(11), s.TextColor(s.Palette.Danger)).Selectable()
		}
		if len(d.credentials) == 0 {
			ui.Text(L("还没有凭据。点上方「添加凭据」创建一个，主机就可以直接选择它登录。")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
			return
		}
		for i := range d.credentials {
			cv := d.credentials[i]
			row := ui.Row().Style(s.Padding(10), s.Gap(9), s.Align(s.Center), s.Radius(8), s.Background(s.Palette.
				Background), s.BorderWidth(1), s.BorderColor(s.Palette.
				Border)).Children(func() {
				ui.Row().Style(s.Width(28), s.Height(28), s.Radius(7), s.Background(s.Palette.Accent.Alpha(0.1)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Icon(iconKey).Style(s.Width(15), s.Height(15), s.TextColor(s.Palette.Accent))
				})
				ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
					ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
						ui.Text(cv.Name).Style(s.FontSize(12), s.FontWeight(s.Bold), s.SingleLine(true))
						if cv.IsDefault {
							ui.Badge(L("默认")).Style(s.Background(s.Palette.Accent.Alpha(0.1)), s.TextColor(s.Palette.Accent))
						}
					})
					ui.Textf("%s · %s", cv.Username, cv.AuthLabel).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
					if cv.KeyPath != "" {
						ui.Text(cv.KeyPath).Style(s.Font("monospace"), s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
					}
				})
				if !cv.IsDefault {
					ui.Button(L("设为默认")).OnClick(func() {
						d.setDefaultCredential(cv.ID)
					})
				}
				ui.Button(L("编辑")).OnClick(func() {
					d.openCredential(&cv)
				})
				ui.Button(L("删除")).OnClick(func() {
					d.askDeleteCredential(cv)
				})
			})
			row.Style(s.Hover(s.Background(s.Palette.SurfaceHover)))
		}
	})
}

func (d *desk) settingsShortcutsPanel() {
	card(func() {
		settingsCardHeader(iconKeyboard, L("快捷键"), L("常用操作可以直接用键盘完成"), nil)
		shortcutRow(L("保存"), "⌘/Ctrl+S", L("文件编辑器、主机/凭据弹窗、设置、编排或任务"))
		shortcutRow(L("重连 / 刷新"), "⌘/Ctrl+R", L("断开的终端重连；SFTP 目录、主机概况或文件编辑器重新加载"))
		shortcutRow(L("新建主机"), "⌘/Ctrl+N", L("从任意页面打开新建主机"))
		shortcutRow(L("新建编排"), "⌘/Ctrl+Shift+N", L("从任意页面打开空白编排包"))
		shortcutRow(L("新建任务"), "⌘/Ctrl+Shift+T", L("从任意页面打开新任务"))
		shortcutRow(L("终端内查找"), "⌘+F / Ctrl+Shift+F", L("在终端输出中搜索；Ctrl+F 留给 shell 和 vim"))
		shortcutRow(L("编辑器内查找"), "⌘/Ctrl+F", L("内置文件编辑器"))
		shortcutRow(L("复制终端选区"), "⌘/Ctrl+C", L("终端选中文本后复制；Ctrl+Shift+C 也可复制整屏"))
		shortcutRow(L("粘贴到终端"), "⌘/Ctrl+V", L("直接写入当前终端"))
		shortcutRow(L("多选主机 / 整组"), L("⌘/Ctrl+点击"), L("侧栏主机行与分组行"))
		shortcutRow(L("关闭弹窗"), "Esc", L("有未保存修改时会先确认"))
		ui.Text(L("终端右键行为、选中自动复制和关闭确认在「终端」分类中设置。")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
	})
}

func localShellDescription() string {
	if runtime.GOOS == "windows" {
		return L("新建或重新启动本地终端时生效；自动发现 cmd、Windows PowerShell、PowerShell 7、Git Bash、Nushell 和 WSL 发行版，未安装的 Shell 会回退到系统默认。")
	}
	return L("新建或重新启动本地终端时生效；从 /etc/shells 和常见安装目录发现可用 Shell，系统默认读取 $SHELL，未安装的 Shell 会回退到默认。")
}

func localShellOptions() []string {
	choices := localshell.Choices()
	out := make([]string, 0, len(choices))
	for _, choice := range choices {
		out = append(out, localshell.ChoiceLabel(choice))
	}
	return out
}

func localShellLabel(value string) string {
	value = strings.TrimSpace(value)
	for _, choice := range localshell.Choices() {
		if strings.EqualFold(choice.ID, value) {
			return localshell.ChoiceLabel(choice)
		}
	}
	switch strings.ToLower(value) {
	case "bash", "sh", "zsh", "fish", "nu":
		return strings.ToLower(value)
	case "cmd":
		if runtime.GOOS == "windows" {
			return "Command Prompt"
		}
	case "powershell":
		if runtime.GOOS == "windows" {
			return "Windows PowerShell"
		}
	case "pwsh":
		if runtime.GOOS == "windows" {
			return "PowerShell 7"
		}
	case "git-bash":
		return "Git Bash"
	}
	return L("系统默认")
}

func localShellValue(label string) string {
	label = strings.TrimSpace(label)
	for _, choice := range localshell.Choices() {
		if localshell.ChoiceLabel(choice) == label {
			return choice.ID
		}
	}
	switch label {
	case "bash", "sh", "zsh", "fish", "nu", "git-bash", "cmd", "powershell", "pwsh", "wsl":
		return label
	case "Command Prompt", "命令提示符":
		return "cmd"
	case "Windows PowerShell", "Windows PowerShell 5.1":
		return "powershell"
	case "PowerShell 7", "PowerShell Core":
		return "pwsh"
	case "Git Bash":
		return "git-bash"
	case "Nushell":
		return "nu"
	}
	for _, choice := range localshell.Choices() {
		if strings.HasPrefix(label, "WSL: ") || strings.HasPrefix(label, "WSL：") {
			if choice.Distro != "" && strings.Contains(label, choice.Distro) {
				return choice.ID
			}
		}
	}
	return ""
}
