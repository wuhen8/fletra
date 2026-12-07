package main

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo/ui"
)

// pastePromptState is a multiline paste waiting for confirmation. The text is
// editable so the user can drop a line, fix a comment, or remove a trailing
// newline before anything reaches the shell.
type pastePromptState struct {
	Open           bool
	Text           string
	Target         *termState
	FenceRemoved   bool
	TrailingLine   bool
	OriginalLength int
}

func hasMultilinePaste(text string) bool {
	return strings.ContainsAny(text, "\r\n")
}

// pastePromptText unwraps a clipboard-sized fenced code block. Only a block
// that is the entire clipboard is unwrapped; a fence inside a larger script
// stays untouched because stripping it would change the script.
func pastePromptText(raw string) (string, bool) {
	normalized := strings.ReplaceAll(raw, "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\r", "\n")
	trimmed := strings.TrimSpace(normalized)
	lines := strings.Split(trimmed, "\n")
	if len(lines) < 3 {
		return raw, false
	}
	if !strings.HasPrefix(strings.TrimSpace(lines[0]), "```") {
		return raw, false
	}
	if strings.TrimSpace(lines[len(lines)-1]) != "```" {
		return raw, false
	}
	for _, line := range lines[1 : len(lines)-1] {
		if strings.HasPrefix(strings.TrimSpace(line), "```") {
			return raw, false
		}
	}
	inner := strings.Join(lines[1:len(lines)-1], "\n")
	inner = strings.TrimRight(inner, "\n")
	return inner, true
}

func pasteTextTrailingNewline(text string) bool {
	return strings.HasSuffix(text, "\n") || strings.HasSuffix(text, "\r")
}

func pasteLineCount(text string) int {
	normalized := strings.ReplaceAll(text, "\r\n", "\n")
	normalized = strings.ReplaceAll(normalized, "\r", "\n")
	if normalized == "" {
		return 0
	}
	return strings.Count(normalized, "\n") + 1
}

func (d *desk) openPastePrompt(ts *termState, raw string) {
	text, fenced := pastePromptText(raw)
	d.pastePrompt = pastePromptState{
		Open:           true,
		Text:           text,
		Target:         ts,
		FenceRemoved:   fenced,
		TrailingLine:   pasteTextTrailingNewline(text),
		OriginalLength: len(raw),
	}
}

func (d *desk) closePastePrompt() {
	d.pastePrompt.Open = false
	d.pastePrompt.Text = ""
	d.pastePrompt.Target = nil
}

func (d *desk) pastePromptView(c *ui.Context) {
	p := &d.pastePrompt
	if !p.Open {
		return
	}
	t := c.Theme()
	lines := pasteLineCount(p.Text)
	subtitle := fmt.Sprintf(L("%d 行 · %d 字符"), lines, len(p.Text))
	if p.FenceRemoved {
		subtitle += " · " + L("已去掉代码围栏")
	}
	if p.OriginalLength > 0 && len(p.Text) != p.OriginalLength {
		subtitle += " · " + L("可编辑后粘贴")
	}
	modalCard(c, modalOptions{
		Open:        &p.Open,
		Width:       760,
		Title:       L("粘贴多行文本"),
		Subtitle:    subtitle,
		Description: L("粘贴前确认多行文本"),
	}, func() {
		if p.TrailingLine {
			ui.Row(c).Gap(7).AlignItems(ui.Center).Padding(9, 10).Radius(8).Background(t.Warning.Alpha(0.08)).Border(1, t.Warning.Alpha(0.22)).Children(func() {
				ui.Icon(c, iconAlert).Size(14, 14).TextColor(t.Warning)
				ui.Text(c, L("末尾有换行，粘贴后最后一行可能立即执行。")).FontSize(10).TextColor(t.Text).Grow(1)
			})
		} else {
			ui.Text(c, L("每一行都会直接发送到终端。确认这是要执行的命令，不是误复制的日志。")).FontSize(10).TextColor(t.TextMuted)
		}
		ui.TextArea(c, &p.Text).Height(260).Font("monospace").Label(L("待粘贴内容")).AutoFocus()
		ui.Text(c, L("可以直接修改内容；清空后不会发送任何字符。")).FontSize(10).TextColor(t.TextMuted)
	}, func() {
		alwaysAsk := !d.settings.SkipMultilinePasteConfirm
		ui.Checkbox(c, &alwaysAsk, L("粘贴多行时先确认"))
		if alwaysAsk == d.settings.SkipMultilinePasteConfirm {
			d.settings.SkipMultilinePasteConfirm = !alwaysAsk
			d.saveSettings(true)
		}
		ui.Row(c).Grow(1)
		modalCancelButton(c, d.closePastePrompt)
		if ui.PrimaryButton(c, L("粘贴")).Clicked() {
			d.confirmPastePrompt()
		}
	})
}

func (d *desk) confirmPastePrompt() {
	p := d.pastePrompt
	text := p.Text
	d.closePastePrompt()
	if strings.TrimSpace(text) == "" {
		return
	}
	if p.Target == nil || !d.terminalStateOpen(p.Target) {
		d.toastErr(L("目标终端已关闭，未粘贴。"))
		return
	}
	p.Target.wantFocus = true
	d.writeTerm(p.Target, pasteBytes(p.Target, text))
}

func (d *desk) terminalStateOpen(ts *termState) bool {
	if ts == nil {
		return false
	}
	for _, t := range d.terms {
		if t == ts {
			return true
		}
	}
	for _, ls := range d.locals {
		if ls != nil && ls.Term == ts {
			return true
		}
	}
	return false
}
