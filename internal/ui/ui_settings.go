package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wuhen8/fletra/internal/theme"
)

func (d *desk) ensureSettingsTab() {
	d.ensureTab(workTab{ID: "settings", Kind: "settings", Title: L("设置")})
}

func (d *desk) openSettings() {
	d.closeSelectPopups()
	d.ensureSettingsTab()
	d.screen = screenSettings
	d.trimTerminalFrameCaches()
	d.settings = d.app.Store.Settings()
	d.settings.Theme = theme.NormalizeMode(d.settings.Theme)
	d.applyThemeSource()
	if !validSettingsTab(d.settingsTab) {
		d.setSettingsTab("terminal")
	}
	d.termViewMode = normalizeTerminalView(d.settings.TerminalView)
	d.settingsErr = ""
	d.settingsMsg = ""
	d.mqttPassword = ""
	d.mqttClearPassword = false
	d.mqttShowPassword = false
	d.reloadCredentials()
}

// chooseThemeMode previews the appearance immediately and stores just this
// preference, so a theme picked on the settings page survives a restart even
// when the rest of the form is left unsaved.
func (d *desk) chooseThemeMode(mode string) {
	mode = theme.NormalizeMode(mode)
	if d.settings.Theme == mode {
		return
	}
	d.settings.Theme = mode
	// The window's root no longer rebuilds on every view change, so install
	// the new palette here instead of waiting for another root build.
	applyModernTheme(d.settings.Theme, &d.themeKey)
	d.applyThemeSource()
	stored := d.app.Store.Settings()
	if stored.Theme != mode {
		stored.Theme = mode
		if err := d.app.Store.SetSettings(stored); err != nil {
			d.settingsErr = L("保存主题失败：") + err.Error()
			return
		}
	}
	d.settingsMsg = L("主题已切换")
	d.toast(d.settingsMsg)
	// The palette is already installed above; refresh the page that shows
	// the chosen mode, not the whole window.
	d.invalidatePage()
}

func shortcutRow(label, keys, note string) {
	ui.Row().Style(s.Gap(10), s.Align(s.Center)).Children(func() {
		ui.Text(label).Style(s.FontSize(11), s.TextColor(s.Palette.Text), s.Width(128))
		ui.Row().Style(s.Padding(2, 7), s.Radius(5), s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
			ui.Text(keys).Style(s.Font("monospace"), s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
		})
		ui.Text(note).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.SingleLine(true), s.Grow(1))
	})
}

func (d *desk) pickDirectory(target *string) {
	go func() {
		defer d.recoverBackground("ui_settings")
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:            d.win,
			Title:             L("选择日志目录"),
			Directory:         true,
			CreateDirectories: true,
		})
		if err != nil || len(paths) == 0 {
			return
		}
		d.updateSettingsPage(func() { *target = paths[0] })
	}()
}

func (d *desk) pickFile(target *string, title string) {
	go func() {
		defer d.recoverBackground("ui_settings")
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent:          d.win,
			Title:           title,
			Filters:         []mygo.FileFilter{{Name: L("所有文件"), Extensions: []string{"*"}}},
			ShowHiddenFiles: true,
		})
		if err != nil || len(paths) == 0 {
			return
		}
		d.updateSettingsPage(func() { *target = paths[0] })
	}()
}

// saveSettings validates and persists the settings form. It returns false and
// leaves the error on the page when the input cannot be used.
func (d *desk) saveSettings(quiet bool) bool {
	d.settingsErr = ""
	old := d.settings
	v := d.settings
	// The hide list is owned by AgentHub, not by this settings form. A host can
	// be hidden from another tab while this page is open, so never overwrite it
	// with a stale copy.
	v.MQTTIgnoredAgents = d.app.Store.Settings().MQTTIgnoredAgents
	v.LogDir = strings.TrimSpace(v.LogDir)
	v.LogFileName = strings.TrimSpace(v.LogFileName)
	v.TaskLogSuccessDir = strings.TrimSpace(v.TaskLogSuccessDir)
	v.TaskLogSuccessName = strings.TrimSpace(v.TaskLogSuccessName)
	v.TaskLogFailureDir = strings.TrimSpace(v.TaskLogFailureDir)
	v.TaskLogFailureName = strings.TrimSpace(v.TaskLogFailureName)
	v.SSHConfigPath = strings.TrimSpace(v.SSHConfigPath)
	v.SSHConfigGroup = normalizeGroupName(v.SSHConfigGroup)
	v.TerminalView = normalizeTerminalView(v.TerminalView)
	normalizeTerminalSettings(&v)
	v.Language = normalizeLanguage(v.Language)
	v.Theme = theme.NormalizeMode(v.Theme)
	v.MQTTBrokerURL = normalizeBrokerURL(strings.TrimSpace(v.MQTTBrokerURL))
	v.MQTTClientID = strings.TrimSpace(v.MQTTClientID)
	v.MQTTUsername = strings.TrimSpace(v.MQTTUsername)
	v.MQTTCACert = expandHome(strings.TrimSpace(v.MQTTCACert))
	v.MQTTDefaultGroup = normalizeGroupName(strings.TrimSpace(v.MQTTDefaultGroup))
	if v.MQTTDefaultGroup == "" {
		v.MQTTDefaultGroup = "mqtt_agents"
	}
	if v.MQTTCommandTimeoutSec <= 0 {
		v.MQTTCommandTimeoutSec = 30
	}
	if v.MQTTCommandTimeoutSec > 3600 {
		v.MQTTCommandTimeoutSec = 3600
	}
	if v.MQTTEnabled && v.MQTTBrokerURL == "" {
		d.settingsErr = L("启用 MQTT Agent 需要填写 Broker 地址")
		return false
	}
	if v.SSHConfigPath == "" {
		v.SSHConfigPath = defaultSSHConfigPath()
	}
	if v.LogEnabled {
		path, err := d.app.ExecLogFilePath(ExecLogEntry{}, v)
		if err != nil {
			d.settingsErr = err.Error()
			return false
		}
		if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
			d.settingsErr = L("创建日志目录失败：") + err.Error()
			return false
		}
		v.LogDir = expandHome(v.LogDir)
	}
	if v.TaskLogEnabled {
		for _, success := range []bool{true, false} {
			label := L("失败")
			if success {
				label = L("成功")
			}
			path, err := d.app.TaskLogFilePath(ExecLogEntry{}, v, success)
			if err != nil {
				d.settingsErr = L("任务%s日志：%s", label, err.Error())
				return false
			}
			if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
				d.settingsErr = L("创建任务%s日志目录失败：%s", label, err.Error())
				return false
			}
		}
		v.TaskLogSuccessDir = expandHome(v.TaskLogSuccessDir)
		v.TaskLogFailureDir = expandHome(v.TaskLogFailureDir)
	}
	vault := d.app.Store.Vault()
	oldMQTTPassword := vault.Get(mqttPasswordKey())
	passwordChanged := d.mqttClearPassword || strings.TrimSpace(d.mqttPassword) != ""
	if d.mqttClearPassword {
		if err := vault.Delete(mqttPasswordKey()); err != nil {
			d.settingsErr = L("清除 MQTT 密码失败：") + err.Error()
			return false
		}
	} else if strings.TrimSpace(d.mqttPassword) != "" {
		if err := vault.Set(mqttPasswordKey(), d.mqttPassword); err != nil {
			d.settingsErr = L("保存 MQTT 密码失败：") + err.Error()
			return false
		}
	}
	if err := d.app.Store.SetSettings(v); err != nil {
		// Keep the settings file and the vault in agreement: a failed config
		// write must not leave a new broker password behind, and a failed
		// password write must be reported before config changes land.
		if passwordChanged {
			_ = vault.Set(mqttPasswordKey(), oldMQTTPassword)
		}
		d.settingsErr = err.Error()
		return false
	}
	d.mqttPassword = ""
	d.mqttClearPassword = false
	d.mqttShowPassword = false
	oldTermView := d.termViewMode
	d.settings = v
	SetLanguage(v.Language)
	d.applyThemeSource()
	d.invalidateEditor()
	d.termViewMode = normalizeTerminalView(v.TerminalView)
	d.applyTerminalScrollback()
	if oldTermView != d.termViewMode && d.termViewMode != "tiles" && d.screen == screenTerms {
		if d.current != "" {
			d.screen = screenHost
		}
	}
	mqttChanged := passwordChanged ||
		old.MQTTEnabled != v.MQTTEnabled ||
		old.MQTTBrokerURL != v.MQTTBrokerURL ||
		old.MQTTClientID != v.MQTTClientID ||
		old.MQTTUsername != v.MQTTUsername ||
		old.MQTTCACert != v.MQTTCACert ||
		old.MQTTInsecureSkipVerify != v.MQTTInsecureSkipVerify ||
		old.MQTTCommandTimeoutSec != v.MQTTCommandTimeoutSec ||
		old.MQTTDefaultGroup != v.MQTTDefaultGroup
	if mqttChanged {
		d.app.Agents.Restart()
	}
	if !quiet {
		d.toast(L("设置已保存"))
	}
	return true
}

func (d *desk) syncSSHNow() {
	if !d.saveSettings(true) {
		return
	}
	path, group := strings.TrimSpace(d.settings.SSHConfigPath), strings.TrimSpace(d.settings.SSHConfigGroup)
	if path == "" {
		path = defaultSSHConfigPath()
	}
	if group == "" {
		group = "ssh_config"
	}
	d.syncBusy = true
	d.settingsMsg = ""
	go func() {
		defer d.recoverBackground("ui_settings")
		res, err := NewHosts(d.app).SyncSSHConfig(path, group)
		d.updateSettingsPage(func() {
			d.syncBusy = false
			if err != nil {
				d.settingsMsg = L("同步失败：") + err.Error()
				d.toastErr(d.settingsMsg)
				return
			}
			d.reloadHosts()
			d.bumpNavList()
			d.settingsMsg = res.Summary()
			d.toast(d.settingsMsg)
		})
	}()
}

func (d *desk) settingsSummary() string {
	terminal, flow := L("关闭"), L("关闭")
	if d.settings.LogEnabled {
		terminal = L("开启")
	}
	if d.settings.TaskLogEnabled {
		flow = L("开启")
	}
	return fmt.Sprintf(L("日志：终端%s · 任务%s"), terminal, flow)
}

func (d *desk) settingsTerminalSummary() string {
	sync := L("同步输入仅平铺视图")
	if d.settings.SyncTerminalInput {
		sync = L("同步输入已开启（仅平铺视图）")
	}
	return fmt.Sprintf(L("终端：%s · %s · 常用命令 %d 个"), terminalViewLabel(d.settings.TerminalView), sync, len(d.settings.CommandBlocks))
}

func containsSSHGroup(groups []string, want string) bool {
	for _, group := range groups {
		if group == want {
			return true
		}
	}
	return false
}

func (d *desk) settingsSSHSummary() string {
	group := strings.TrimSpace(d.settings.SSHConfigGroup)
	if group == "" {
		group = "ssh_config"
	}
	return fmt.Sprintf(L("SSH 同步：启动时 → %s"), groupDisplayName(group))
}
