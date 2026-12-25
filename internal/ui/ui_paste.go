package ui

import (
	"fmt"
	"strings"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/wuhen8/fletra/internal/pastetext"
	"github.com/wuhen8/fletra/internal/termproto"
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

func (d *desk) openPastePrompt(ts *termState, raw string) {
	text, fenced := pastetext.PromptText(raw)
	d.pastePrompt = pastePromptState{
		Open:           true,
		Text:           text,
		Target:         ts,
		FenceRemoved:   fenced,
		TrailingLine:   pastetext.TrailingNewline(text),
		OriginalLength: len(raw),
	}
	// The prompt lives in the shared modal host (or the detached window's
	// direct dialog tree). Without a declaration refresh the host never sees
	// the new slot until some later input rebuilds the view, which made the
	// dialog appear only after clicking the window again.
	d.invalidateModals()
}

func (d *desk) closePastePrompt() {
	d.closeModal(&d.pastePrompt.Open)
	d.pastePrompt.Text = ""
	d.pastePrompt.Target = nil
}

func (d *desk) pastePromptView() {
	p := &d.pastePrompt
	if !p.Open {
		return
	}

	lines := pastetext.LineCount(p.Text)
	subtitle := fmt.Sprintf(L("%d 行 · %d 字符"), lines, len(p.Text))
	if p.FenceRemoved {
		subtitle += " · " + L("已去掉代码围栏")
	}
	if p.OriginalLength > 0 && len(p.Text) != p.OriginalLength {
		subtitle += " · " + L("可编辑后粘贴")
	}
	d.modalCard(modalOptions{
		Open:        &p.Open,
		Width:       760,
		Title:       L("粘贴多行文本"),
		Subtitle:    subtitle,
		Description: L("粘贴前确认多行文本"),
	}, func() {
		if p.TrailingLine {
			ui.Row().Style(s.Gap(7), s.Align(s.Center), s.Padding(9, 10), s.Radius(8), s.Background(s.Palette.Warning.Alpha(0.08)), s.BorderWidth(1), s.BorderColor(s.Palette.Warning.Alpha(0.22))).Children(func() {
				ui.Icon(iconAlert).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.Warning))
				ui.Text(L("末尾有换行，粘贴后最后一行可能立即执行。")).Style(s.FontSize(10), s.TextColor(s.Palette.Text), s.Grow(1))
			})
		} else {
			ui.Text(L("每一行都会直接发送到终端。确认这是要执行的命令，不是误复制的日志。")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
		}
		d.textAreaField(&p.Text).Style(s.Height(260), s.Font("monospace")).Label(L("待粘贴内容")).AutoFocus()
		ui.Text(L("可以直接修改内容；清空后不会发送任何字符。")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
	}, func() {
		checkValue(!d.settings.SkipMultilinePasteConfirm, L("粘贴多行时先确认"), func(v bool) {
			d.settings.SkipMultilinePasteConfirm = !v
			d.saveSettings(true)
		})
		ui.Row().Style(s.Grow(1))
		modalCancelButton(d, d.closePastePrompt)
		ui.PrimaryButton(L("粘贴")).OnClick(func() {
			d.confirmPastePrompt()
		})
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
	d.writeTerm(p.Target, termproto.PasteBytes(text, p.Target != nil && p.Target.modes.Bracketed))
	d.finishTerminalPaste(p.Target)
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
