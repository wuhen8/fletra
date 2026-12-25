package ui

import (
	"fmt"
	"strings"

	"github.com/wuhen8/fletra/internal/commandblock"
	"github.com/wuhen8/fletra/internal/secretname"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type commandForm struct {
	ID      string
	Name    string
	Command string
}

func (d *desk) openCommands() {
	d.openCommandForm(commandForm{})
}

func (d *desk) openCommandEdit(id string) bool {
	for _, b := range d.settings.CommandBlocks {
		if b.ID != id {
			continue
		}
		d.openCommandForm(commandForm{ID: b.ID, Name: b.Name, Command: b.Command})
		caret := len([]rune(b.Command))
		d.commandSelStart, d.commandSelEnd = caret, caret
		return true
	}
	return false
}

func (d *desk) openCommandForm(form commandForm) {
	d.commandsModal = true
	d.commandForm = form
	d.commandsErr = ""
	d.commandResetCaret = true
	d.commandBadState = false
	d.closeBlockInsert()
	d.closeModal(&d.blockSecretPicker)
	d.blockSecretQuery = ""
	if form.ID == "" {
		d.commandSelStart, d.commandSelEnd = 0, 0
	}
	d.invalidateModals()
}

func (d *desk) commandsModalView() {
	c := ui.Current()
	if !d.commandsModal {
		return
	}
	t := c.Theme()
	if editor := d.commandEditor; editor != nil && editor.Focused() {
		start, end := editor.TextSelection()
		if start >= 0 && end >= start {
			d.commandSelStart, d.commandSelEnd = start, end
		}
	}
	editing := d.commandForm.ID != ""
	ranges, status, statusColor, invalid := d.commandEditorState(t)
	d.commandRanges = ui.NewSignalFunc(ranges, nil)
	d.commandStatus = ui.NewSignal(status)
	d.commandStatusColor = ui.NewSignal(statusColor)
	d.commandBadState = invalid
	badSig := ui.NewSignal(invalid)
	d.commandBadSig = badSig
	d.modalCard(modalOptions{
		Open:     &d.commandsModal,
		Width:    720,
		Title:    ternary(editing, L("编辑代码块"), L("添加代码块")),
		Subtitle: L("保存一条代码块；可用动作占位符描述回车、等待提示和加密内容"),
		OnClose:  func() { d.closeModal(&d.blockSecretPicker) },
	}, func() {
		ui.Field(L("名称"), func() {
			d.textField(&d.commandForm.Name).Placeholder(L("例如：登录跳板机")).Style(s.Height(34)).Label(L("代码块名称"))
		})
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Text(L("命令与动作")).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted), s.Grow(1))
			ui.PopoverMenuButton(L("插入操作"), func(m *ui.Menu) {
				d.blockInsertMenu(m)
			}, ui.PopoverMenuButtonOptions{Open: d.blockInsertSignal()}).Tooltip(L("插入动作、按键、转义字面量或加密变量"))
		})
		area := d.textAreaField(&d.commandForm.Command)
		area.Placeholder(L("例如：ssh root@10.0.0.1"))
		area.TextRanges(d.commandRanges)
		area.Label(L("命令内容"))
		// The error border follows the validity signal instead of rebuilding
		// the modal body, so typing across the invalid/valid boundary does
		// not replace the focused editor.
		area.Style(s.Height(186), s.Font("monospace"), s.Dynamic(func() s.Attr {
			if badSig.Get() {
				return s.Of(s.BorderWidth(1), s.BorderColor(s.Palette.Danger))
			}
			return s.Attr{}
		}))
		area.OnChange(onBoundChange(func() {
			ranges, status, color, invalid := d.commandEditorState(t)
			d.commandRanges.Set(ranges)
			d.commandStatus.Set(status)
			d.commandStatusColor.Set(color)
			if invalid != d.commandBadState {
				d.commandBadState = invalid
				badSig.Set(invalid)
			}
		}))
		d.commandEditor = area
		if d.commandResetCaret {
			area.SetTextSelection(d.commandSelStart, d.commandSelEnd)
			d.commandResetCaret = false
		}
		ui.Text(L("动作占位符单独成行；换行只排版，不发送回车。加密变量单独一行时作为输入发送，写在命令行内时作为参数替换。")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
		ui.Text(d.commandStatus).Style(s.FontSize(10), s.TextColor(d.commandStatusColor), s.SingleLine(true), s.Height(18)).Tooltip(d.commandStatus)
	}, func() {
		modalSpacer()
		modalCancelButton(d, func() { d.closeModal(&d.commandsModal) })
		ui.PrimaryButton(ternary(editing, L("保存修改"), L("添加"))).OnClick(func() {
			d.saveCommandBlock()
		})
	})
}

// commandEditorState derives the ranges, status text, and border state from
// the current command. Typing updates these through signals, so the dialog
// body is only rebuilt when validity itself flips.
func (d *desk) commandEditorState(t *ui.Theme) ([]ui.TextRange, string, s.Color, bool) {
	formatErr := blockFormatError(d.commandForm.Command)
	ranges, tokenInvalid := blockTokenRanges(d.commandForm.Command, t)
	status := L("格式正常")
	color := s.Palette.TextMuted
	invalid := formatErr != nil || tokenInvalid
	switch {
	case d.commandsErr != "":
		status = d.commandsErr
		color = s.Palette.Danger
	case formatErr != nil:
		status = formatErr.Error()
		color = s.Palette.Danger
	case tokenInvalid:
		status = L("格式错误：请检查标红的占位符")
		color = s.Palette.Danger
	case strings.TrimSpace(d.commandForm.Command) == "":
		status = L("尚未输入命令")
	}
	return ranges, status, color, invalid
}

// blockSecretPickerView is a compact, searchable list for encrypted
// variables. It replaces the old fixed list in the editor and the menu, so
// any number of variables stays inside a scrolling panel.
func (d *desk) blockSecretPickerView() {
	if !d.blockSecretPicker {
		return
	}
	if !d.commandsModal {
		d.closeModal(&d.blockSecretPicker)
		return
	}
	if d.blockSecretListVer == nil {
		d.blockSecretListVer = ui.NewSignal(0)
	}

	names := d.app.SecretVariableNames()
	d.modalCard(modalOptions{
		Open:     &d.blockSecretPicker,
		Width:    440,
		Title:    L("插入加密变量"),
		Subtitle: L("单独一行作为输入发送；写在命令行内作为参数替换"),
	}, func() {
		d.searchField(&d.blockSecretQuery).Placeholder(L("搜索加密变量")).Style(s.Height(32)).Label(L("搜索加密变量")).OnChange(onBoundChange(func() {
			d.bumpSecretList()
		}))
		ui.Dynamic(func() {
			d.blockSecretListVer.Get()
			d.blockSecretListPane()
		})
	}, func() {
		ui.Textf(L("已配置 %d 个加密变量"), len(names)).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.Grow(1))
		ui.Button(L("管理加密变量")).OnClick(func() {
			d.closeModal(&d.blockSecretPicker)
			d.closeModal(&d.commandsModal)
			d.openSettings()
			d.setSettingsTab("secrets")
		})
		modalCancelButton(d, func() { d.closeModal(&d.blockSecretPicker) })
	})
}

// bumpSecretList refreshes the filtered encrypted-variable list without
// rebuilding the search field, so typing keeps its focus and caret.
func (d *desk) bumpSecretList() {
	if d.blockSecretListVer == nil {
		d.blockSecretListVer = ui.NewSignal(0)
	}
	d.blockSecretListVer.Set(d.blockSecretListVer.Get() + 1)
}

func (d *desk) blockSecretListPane() {
	names := d.app.SecretVariableNames()
	query := strings.ToLower(strings.TrimSpace(d.blockSecretQuery))
	filtered := make([]string, 0, len(names))
	for _, name := range names {
		if query == "" || strings.Contains(strings.ToLower(name), query) {
			filtered = append(filtered, name)
		}
	}
	if len(filtered) == 0 {
		ui.Text(ternary(len(names) == 0, L("还没有加密变量"), L("没有匹配的加密变量"))).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		return
	}
	d.scrollPane("ui_commands.go:1").Style(s.Height(260)).Children(func() {
		ui.Column().Style(s.Gap(4)).Children(func() {
			for _, name := range filtered {
				row := ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Padding(7, 9, 7, 9), s.Background(s.Palette.
					SurfaceHover), s.Radius(8)).Children(func() {
					ui.Icon(iconLock).Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.Success))
					ui.Text(name).Style(s.Font("monospace"), s.FontSize(11), s.FontWeight(s.Bold), s.Grow(1), s.SingleLine(true))
					ui.Text(L("插入")).Style(s.FontSize(9), s.TextColor(s.Palette.TextMuted))
				})
				row.Style(s.Hover(s.Background(s.Palette.Accent.Alpha(0.08))))
				row.OnClick(func() {
					d.insertBlockToken("{{secret."+name+"}}", false, true)
					d.closeModal(&d.blockSecretPicker)
				})
			}
		})
	})
}

// blockInsertMenu keeps the action and secret choices in one popover. Its
// length follows the number of configured actions and variables without
// widening the editor panel; long menus scroll in the popover.
func (d *desk) blockInsertMenu(m *ui.Menu) {
	m.Item(L("回车")).OnClick(func() {
		d.insertBlockToken("{{@enter}}", true, false)
	})
	m.Item(L("等待 2s")).OnClick(func() {
		d.insertBlockToken("{{@wait 2s}}", true, false)
	})
	m.Item(L("等待提示（Password）")).OnClick(func() {
		d.insertBlockToken(`{{@expect "Password:" 10s}}`, true, false)
	})
	m.Item(L("可选等待提示")).OnClick(func() {
		d.insertBlockToken(`{{@expect? "Password:" 5s}}`, true, false)
	})
	m.Separator()
	m.Item("Tab").OnClick(func() {
		d.insertBlockToken("{{@key tab}}", true, false)
	})
	m.Item("Esc").OnClick(func() {
		d.insertBlockToken("{{@key esc}}", true, false)
	})
	m.Item("Ctrl+C").OnClick(func() {
		d.insertBlockToken("{{@key ctrl-c}}", true, false)
	})
	m.Separator()
	names := d.app.SecretVariableNames()
	if len(names) == 0 {
		m.Item(L("还没有加密变量")).Disabled(true).Subtitle(L("先在设置中配置"))
	} else {
		m.Item(L("加密变量…")).Subtitle(L("搜索并选择")).Checked(true).OnClick(func() {
			d.blockSecretPicker = true
			d.blockSecretQuery = ""
			d.closeBlockInsert()
			d.invalidateModals()
		})
	}
	m.Separator()
	m.Item(L("插入字面量 {{")).OnClick(func() {
		d.insertBlockToken(`\{{`, false, false)
	})
	m.Item(L("插入字面量 }}")).OnClick(func() {
		d.insertBlockToken(`\}}`, false, false)
	})
}

// insertBlockToken inserts a token at the editor selection. Action tokens
// are kept on their own line so a click cannot accidentally turn surrounding
// text into an inline action, which the parser rejects.
func (d *desk) insertBlockToken(token string, isolate, avoidActionLine bool) {
	text := d.commandForm.Command
	runes := []rune(text)
	start, end := d.commandSelStart, d.commandSelEnd
	if start < 0 || end < start || end > len(runes) {
		start, end = len(runes), len(runes)
	}
	prefix, suffix := "", ""
	lineStart := strings.LastIndex(string(runes[:start]), "\n") + 1
	linePrefix := strings.TrimSpace(string(runes[lineStart:start]))
	if isolate && linePrefix != "" {
		prefix = "\n"
	}
	if isolate {
		lineEnd := end + strings.Index(string(runes[end:])+"\n", "\n")
		if strings.TrimSpace(string(runes[end:lineEnd])) != "" {
			suffix = "\n"
		}
	}
	if avoidActionLine {
		lineEnd := end + strings.Index(string(runes[end:])+"\n", "\n")
		lineSuffix := strings.TrimSpace(string(runes[end:lineEnd]))
		if commandblock.HasUnescapedActionOpen(linePrefix) || commandblock.HasUnescapedActionOpen(lineSuffix) {
			if linePrefix != "" {
				prefix = "\n"
			}
			if lineSuffix != "" {
				suffix = "\n"
			}
		}
	}
	replacement := []rune(prefix + token + suffix)
	out := append([]rune(nil), runes[:start]...)
	out = append(out, replacement...)
	out = append(out, runes[end:]...)
	d.commandForm.Command = string(out)
	caret := start + len(replacement)
	d.commandSelStart, d.commandSelEnd = caret, caret
	d.commandResetCaret = true
	d.commandBadState = false
	if d.commandBadSig != nil {
		d.commandBadSig.Set(false)
	}
	d.closeBlockInsert()
}

// blockInsertSignal keeps the insert menu's open state across the rebuilds
// of the command dialog's body. A signal made inside the build was a new
// one every time, so the popover could not stay open while the body
// around it changed.
func (d *desk) blockInsertSignal() *ui.Signal[bool] {
	if d.blockInsert == nil {
		d.blockInsert = ui.NewSignal(false)
	}
	return d.blockInsert
}

func (d *desk) closeBlockInsert() {
	if d.blockInsert != nil {
		d.blockInsert.Set(false)
	}
}

type blockTokenInfo struct {
	Start, End int
	Action     bool
	Valid      bool
	Reason     string
}

// scanBlockTokens finds action and secret tokens and checks their syntax
// without needing a theme. Escaped braces are skipped, because they are sent
// literally rather than interpreted.
func scanBlockTokens(src string) []blockTokenInfo {
	runes := []rune(src)
	var tokens []blockTokenInfo
	for i := 0; i < len(runes); {
		rest := string(runes[i:])
		switch {
		case strings.HasPrefix(rest, `\{\{`):
			i += 4
			continue
		case strings.HasPrefix(rest, `\{{`):
			i += 3
			continue
		case strings.HasPrefix(rest, `\}\}`):
			i += 4
			continue
		case strings.HasPrefix(rest, `\}}`):
			i += 3
			continue
		}
		action := strings.HasPrefix(rest, "{{@")
		secret := false
		if !action && strings.HasPrefix(rest, "{{") {
			secret = strings.HasPrefix(strings.TrimLeft(rest[2:], " \t"), "secret.")
		}
		if !action && !secret {
			i++
			continue
		}
		closeAt := strings.Index(rest, "}}")
		if closeAt < 0 {
			lineEnd := i + strings.Index(string(runes[i:])+"\n", "\n")
			tokens = append(tokens, blockTokenInfo{Start: i, End: lineEnd, Action: action, Reason: L("占位符没有闭合")})
			break
		}
		tokenLen := len([]rune(rest[:closeAt+2]))
		token := rest[:closeAt+2]
		info := blockTokenInfo{Start: i, End: i + tokenLen, Action: action, Valid: true}
		if action {
			if !blockActionTokenStandalone(runes, i, i+tokenLen) {
				info.Valid = false
				info.Reason = L("动作占位符必须单独占一行：") + token
			} else if err := commandblock.ValidateActionToken(token); err != nil {
				info.Valid = false
				info.Reason = err.Error()
			}
		} else {
			m := secretname.RefPattern.FindStringSubmatchIndex(token)
			if m == nil || m[0] != 0 || m[1] != len(token) {
				info.Valid = false
				info.Reason = L("加密变量格式错误：") + token
			} else {
				name := secretname.Normalize(token[m[2]:m[3]])
				if name == "" || !secretname.NamePattern.MatchString(name) {
					info.Valid = false
					info.Reason = L("加密变量名无效：") + token
				}
			}
		}
		tokens = append(tokens, info)
		i += tokenLen
	}
	return tokens
}

// blockTokenRanges colors valid action tokens and secret references and
// marks malformed ones red. The bool reports whether any token is invalid.
func blockTokenRanges(src string, t *ui.Theme) ([]ui.TextRange, bool) {
	var ranges []ui.TextRange
	invalid := false
	for _, token := range scanBlockTokens(src) {
		color := t.Success
		if token.Action {
			color = t.Accent
		}
		if !token.Valid {
			color = t.Danger
			invalid = true
		}
		ranges = append(ranges, ui.TextRange{Start: token.Start, End: token.End, Color: color, Weight: 600})
	}
	return ranges, invalid
}

func blockActionTokenStandalone(runes []rune, start, end int) bool {
	lineStart := strings.LastIndex(string(runes[:start]), "\n") + 1
	lineEnd := end + strings.Index(string(runes[end:])+"\n", "\n")
	before := strings.TrimSpace(string(runes[lineStart:start]))
	after := strings.TrimSpace(string(runes[end:lineEnd]))
	return before == "" && after == ""
}

func blockFormatError(src string) error {
	if strings.TrimSpace(src) == "" {
		return nil
	}
	if _, _, err := commandblock.Parse(src); err != nil {
		return err
	}
	for _, token := range scanBlockTokens(src) {
		if !token.Valid {
			return fmt.Errorf("%s", token.Reason)
		}
	}
	return nil
}

func (d *desk) saveCommandBlock() {
	name := strings.TrimSpace(d.commandForm.Name)
	command := strings.TrimSpace(d.commandForm.Command)
	if command == "" {
		return
	}
	if err := blockFormatError(command); err != nil {
		d.commandsErr = ""
		return
	}
	if name == "" {
		name = command
		if len([]rune(name)) > 20 {
			name = string([]rune(name)[:20])
		}
	}
	block := CommandBlock{ID: d.commandForm.ID, Name: name, Command: command}
	if block.ID == "" {
		block.ID = newCommandBlockID()
		d.settings.CommandBlocks = append(d.settings.CommandBlocks, block)
	} else {
		found := false
		for i := range d.settings.CommandBlocks {
			if d.settings.CommandBlocks[i].ID == block.ID {
				d.settings.CommandBlocks[i] = block
				found = true
				break
			}
		}
		if !found {
			d.settings.CommandBlocks = append(d.settings.CommandBlocks, block)
		}
	}
	if !d.saveSettings(true) {
		d.commandsErr = d.settingsErr
		d.invalidateModalBody()
		return
	}
	d.commandForm = commandForm{}
	d.commandsErr = ""
	d.closeModal(&d.commandsModal)
	d.toast(L("代码块已保存"))
}

func (d *desk) deleteCommandBlock(id string) {
	blocks := d.settings.CommandBlocks[:0]
	for _, b := range d.settings.CommandBlocks {
		if b.ID != id {
			blocks = append(blocks, b)
		}
	}
	d.settings.CommandBlocks = blocks
	if !d.saveSettings(true) {
		d.commandsErr = d.settingsErr
		d.invalidateModalBody()
		return
	}
	if d.commandForm.ID == id {
		d.commandForm = commandForm{}
		d.closeModal(&d.commandsModal)
	}
	d.commandsErr = ""
	d.toast(L("代码块已删除"))
}
