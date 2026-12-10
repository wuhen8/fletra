package ui

import (
	"fmt"
	"strings"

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
	d.blockInsertOpen = false
	d.blockSecretPicker = false
	d.blockSecretQuery = ""
	if form.ID == "" {
		d.commandSelStart, d.commandSelEnd = 0, 0
	}
}

func (d *desk) commandsModalView() {
	c := ui.Current()
	if !d.commandsModal {
		return
	}
	t := c.Theme()
	// TODO(mygo 1.0): c.Resolve(h) is gone: keep the ui.Element itself (.Ref(&el))
	if editor := c.Resolve(d.commandEditor); editor.Valid() && d.commandEditor.Focused() {
		start, end := editor.TextSelection()
		if start >= 0 && end >= start {
			d.commandSelStart, d.commandSelEnd = start, end
		}
	}
	editing := d.commandForm.ID != ""
	formatErr := blockFormatError(d.commandForm.Command)
	tokenRanges, tokenInvalid := blockTokenRanges(d.commandForm.Command, t)
	status := L("格式正常")
	statusColor := s.Palette.TextMuted
	switch {
	case d.commandsErr != "":
		status = d.commandsErr
		statusColor = s.Palette.Danger
	case formatErr != nil:
		status = formatErr.Error()
		statusColor = s.Palette.Danger
	case tokenInvalid:
		status = L("格式错误：请检查标红的占位符")
		statusColor = s.Palette.Danger
	case strings.TrimSpace(d.commandForm.Command) == "":
		status = L("尚未输入命令")
	}
	modalCard(modalOptions{
		Open:     &d.commandsModal,
		Width:    720,
		Title:    ternary(editing, L("编辑代码块"), L("添加代码块")),
		Subtitle: L("保存一条代码块；可用动作占位符描述回车、等待提示和加密内容"),
		OnClose:  func() { d.blockSecretPicker = false },
	}, func() {
		ui.Field(L("名称"), func() {
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep d.commandForm.Name in a *ui.Signal and pass it
			ui.TextInput(&d.commandForm.Name).Placeholder(L("例如：登录跳板机")).Style(s.Height(34)).Label(L("代码块名称"))
		})
		ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
			ui.Text(L("命令与动作")).Style(s.FontSize(11), s.FontWeight(s.Bold), s.TextColor(s.Palette.TextMuted), s.Grow(1))
			ui.PopoverMenuButton(L("插入操作"), func(m *ui.Menu) {
				d.blockInsertMenu(m)
			}, ui.PopoverMenuButtonOptions{Open: &d.blockInsertOpen}).Tooltip(L("插入动作、按键、转义字面量或加密变量"))
		})
		// TODO(mygo 1.0): ui.TextArea takes a signal in 1.0, not a pointer: keep d.commandForm.Command in a *ui.Signal and pass it
		// TODO(mygo 1.0): Bind is gone: keep the element with .Ref(&el)
		area := ui.TextArea(&d.commandForm.Command).
			Placeholder(L("例如：ssh root@10.0.0.1")).
			TextRanges(tokenRanges...).Bind(&d.commandEditor).
			Style(s.Height(186), s.Font("monospace")).Label(L("命令内容"))

		if formatErr != nil || tokenInvalid {
			// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
			area.BorderColor(s.Palette.Danger)
		}
		if d.commandResetCaret {
			area.SetTextSelection(d.commandSelStart, d.commandSelEnd)
			d.commandResetCaret = false
		}
		ui.Text(L("动作占位符单独成行；换行只排版，不发送回车。加密变量单独一行时作为输入发送，写在命令行内时作为参数替换。")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
		ui.Text(status).Style(s.FontSize(10), s.TextColor(statusColor), s.SingleLine(true), s.Height(18)).Tooltip(status)
	}, func() {
		modalSpacer()
		modalCancelButton(func() { d.commandsModal = false })
		ui.PrimaryButton(ternary(editing, L("保存修改"), L("添加"))).OnClick(func() {
			d.saveCommandBlock()
		})
	})
}

// blockSecretPickerView is a compact, searchable list for encrypted
// variables. It replaces the old fixed list in the editor and the menu, so
// any number of variables stays inside a scrolling panel.
func (d *desk) blockSecretPickerView() {
	if !d.blockSecretPicker {
		return
	}
	if !d.commandsModal {
		d.blockSecretPicker = false
		return
	}

	names := d.app.SecretVariableNames()
	query := strings.ToLower(strings.TrimSpace(d.blockSecretQuery))
	filtered := make([]string, 0, len(names))
	for _, name := range names {
		if query == "" || strings.Contains(strings.ToLower(name), query) {
			filtered = append(filtered, name)
		}
	}
	modalCard(modalOptions{
		Open:     &d.blockSecretPicker,
		Width:    440,
		Title:    L("插入加密变量"),
		Subtitle: L("单独一行作为输入发送；写在命令行内作为参数替换"),
	}, func() {
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep d.blockSecretQuery in a *ui.Signal and pass it
		ui.TextInput(&d.blockSecretQuery).Placeholder(L("搜索加密变量")).Style(s.Height(32)).Label(L("搜索加密变量"))
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if len(filtered) == 0 {
			ui.Text(ternary(len(names) == 0, L("还没有加密变量"), L("没有匹配的加密变量"))).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
		} else {
			ui.ScrollView().Style(s.Height(260)).Children(func() {
				ui.Column().Style(s.Gap(4)).Children(func() {
					for _, name := range filtered {
						row := ui.Row().Style(s.Width(s.Fill), s.Gap(8), s.Align(s.Center), s.Padding(7, 9, 7, 9), s.Background(s.Palette.
							SurfaceHover), s.Radius(8)).Children(func() {
							ui.Icon(iconLock).Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.Success))
							ui.Text(name).Style(s.Font("monospace"), s.FontSize(11), s.FontWeight(s.Bold), s.Grow(1), s.SingleLine(true))
							ui.Text(L("插入")).Style(s.FontSize(9), s.TextColor(s.Palette.TextMuted))
						})
						// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
						if row.Hovered() {
							// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
							row.Background(s.Palette.Accent.Alpha(0.08))
						}
						// TODO(mygo 1.0): this handler changes d.blockSecretPicker, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
						row.OnClick(func() {
							d.insertBlockToken("{{secret."+name+"}}", false, true)
							d.blockSecretPicker = false
						})
					}
				})
			})
		}
	}, func() {
		ui.Textf(L("已配置 %d 个加密变量"), len(names)).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.Grow(1))
		// TODO(mygo 1.0): this handler changes d.commandsModal, d.settingsTab, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
		ui.Button(L("管理加密变量")).OnClick(func() {
			d.blockSecretPicker = false
			d.commandsModal = false
			d.openSettings()
			d.settingsTab = "secrets"
		})
		modalCancelButton(func() { d.blockSecretPicker = false })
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
	// TODO(mygo 1.0): Chosen() is gone: run the code in .OnClick(func() { … })
	if len(names) == 0 {
		m.Item(L("还没有加密变量")).Disabled(true).Subtitle(L("先在设置中配置"))
	} else if m.Item(L("加密变量…")).Subtitle(L("搜索并选择")).Chosen() {
		d.blockSecretPicker = true
		d.blockSecretQuery = ""
		d.blockInsertOpen = false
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
		if hasUnescapedActionOpen(linePrefix) || hasUnescapedActionOpen(lineSuffix) {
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
	d.blockInsertOpen = false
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
			} else if _, err := parseBlockActionToken(token); err != nil {
				info.Valid = false
				info.Reason = err.Error()
			}
		} else {
			m := secretRefPattern.FindStringSubmatchIndex(token)
			if m == nil || m[0] != 0 || m[1] != len(token) {
				info.Valid = false
				info.Reason = L("加密变量格式错误：") + token
			} else {
				name := normalizeSecretName(token[m[2]:m[3]])
				if name == "" || !secretNamePattern.MatchString(name) {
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
	if _, _, err := parseInteractiveBlock(src); err != nil {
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
		return
	}
	d.commandForm = commandForm{}
	d.commandsErr = ""
	d.commandsModal = false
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
		return
	}
	if d.commandForm.ID == id {
		d.commandForm = commandForm{}
		d.commandsModal = false
	}
	d.commandsErr = ""
	d.toast(L("代码块已删除"))
}
