package ui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// modalOptions is the frame shared by the app's form dialogs: one backdrop,
// one card geometry, one header with a title and close button, one footer
// row for the actions. Confirmation dialogs use alertCard below instead, so
// both variants live in this file and nowhere else.
type modalOptions struct {
	Open         *bool
	Width        float32
	Title        string
	Subtitle     string
	SubtitleMono bool
	Description  string // accessibility description, usually the message
	OnClose      func()
}

const modalDefaultWidth float32 = 560

// modalBinding is one open form dialog's layer signal and the cleanup its
// caller wants when the layer is dismissed from outside its footer.
type modalBinding struct {
	open    *ui.Signal[bool]
	onClose func()
}

// modalCard draws the shared form dialog and records the signal that hides
// it. Dialogs closed by a footer button or by a background save write only
// the caller's open flag; the frame's visibility signal would stay true, so
// the card remained on screen until the next input rebuilt the view. Keeping
// every signal here lets viewContent close the layers whose flag turned off.
func (d *desk) modalCard(o modalOptions, body func(), footer func()) {
	if !*o.Open {
		return
	}
	if d.modalSignals == nil {
		d.modalSignals = make(map[*bool]modalBinding)
	}
	if d.modalSlots == nil {
		d.modalSlots = make(map[*bool]*modalSlot)
	}
	slot, ok := d.modalSlots[o.Open]
	if !ok || !slot.open.Get() {
		// Each opening starts with a fresh signal: a layer declares its
		// visibility once, and remaking it every build would close and
		// reopen the dialog (and drop the focus) on each keystroke.
		slot = &modalSlot{open: bindBool(o.Open), seq: d.modalSeq}
		d.modalSeq++
		d.modalSlots[o.Open] = slot
	}
	slot.opts, slot.body, slot.footer = o, body, footer
	d.modalSignals[o.Open] = modalBinding{open: slot.open, onClose: o.OnClose}
}

// closeModal turns a dialog's flag off and closes its layer in the same
// event. A footer button that only wrote the flag left the layer on screen
// until some later input rebuilt the view, which reads as a dead button.
func (d *desk) closeModal(p *bool) {
	if p == nil {
		return
	}
	*p = false
	if b, ok := d.modalSignals[p]; ok {
		b.open.Set(false)
		delete(d.modalSignals, p)
	}
}

// syncModalSignals hides the layers whose dialog flag was turned off since
// the previous build, including flags changed from a background callback.
func (d *desk) syncModalSignals() {
	for p, b := range d.modalSignals {
		if *p {
			// Escape and a press on the backdrop close the DialogBase layer
			// by clearing its signal only. Mirror that into the caller's flag
			// or the next build would see the flag still set and reopen it.
			if !b.open.Get() {
				*p = false
				if b.onClose != nil {
					b.onClose()
				}
				delete(d.modalSignals, p)
			}
			continue
		}
		if b.open.Get() {
			b.open.Set(false)
		}
		delete(d.modalSignals, p)
	}
}

// modalCardFrame draws the shared dialog frame and calls body and footer to
// fill the two content slots. The footer starts on the left, so a caller that
// has a hint line adds a growing text first and then the buttons; without
// one, add a growing spacer so the buttons stay right aligned.
func modalCardFrame(o modalOptions, open *ui.Signal[bool], body func(), footer func()) {
	w := o.Width
	if w <= 0 {
		w = modalDefaultWidth
	}
	ui.DialogBase(open, func(backdrop, panel ui.Element) {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		backdrop.Style(s.Background(s.RGBA(8, 9, 12, 0.54)))
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .MaxHeightPercent is an attribute now: put s.MaxHeight(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .MaxWidthPercent is an attribute now: put s.MaxWidth(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		panel.Style(
			s.Width(w), s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(94)), s.Radius(16),
			s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			s.Shadow(s.BoxShadow{Y: 22, Blur: 60, Color: s.RGBA(12, 10, 16, 0.30)}),
		).Role(ui.RoleDialog).Label(o.Title)
		if o.Description != "" {
			panel.Description(o.Description)
		}
		panel.Children(func() {
			ui.Column().Style(s.Width(s.Fill)).Children(func() {
				ui.Row().Style(s.Width(s.Fill), s.Padding(22, 22, 14, 22), s.Gap(10), s.Align(s.Center)).Children(func() {
					ui.Column().Style(s.Gap(3), s.Grow(1)).Children(func() {
						ui.Text(o.Title).Style(s.FontSize(18), s.FontWeight(s.Bold))
						if o.Subtitle != "" {
							subAttrs := []s.Attr{s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.MaxLines(2)}
							if o.SubtitleMono {
								subAttrs = append(subAttrs, s.Font("monospace"))
							}
							ui.Text(o.Subtitle).Style(subAttrs...)
						}
					})
					// TODO(mygo 1.0): this handler changes *o.Open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					iconButton(iconX, L("关闭")).OnClick(func() {
						*o.Open = false
						if o.OnClose != nil {
							o.OnClose()
						}
						open.Set(false)
					})
				})
				ui.Column().Style(s.Width(s.Fill), s.Padding(22, 22, 18, 22), s.Gap(12)).Children(body)
				divider()
				ui.Row().Style(s.Width(s.Fill), s.Padding(16, 22, 18, 22), s.Gap(8), s.Align(s.Center)).Children(footer)
			})
		})
	})
}

// modalSpacer pushes footer buttons to the end when there is no hint text.
func modalSpacer() {
	ui.Row().Style(s.Grow(1))
}

// modalCancelButton is the secondary action of every footer. A form
// dialog's flag is plain state, so closing it does not touch the layer's
// visibility signal; the sync here closes that layer in the same event
// instead of waiting for a frame that may not come.
func modalCancelButton(d *desk, onClick func()) {
	ui.Button(L("取消")).OnClick(func() {
		onClick()
		d.syncModalSignals()
	})
}

// alertOptions describes a confirmation in the alert variant of the modal
// family: a centered tinted badge and title, a centered message, and a
// two-way split footer. Confirmation dialogs use it so destructive answers
// keep their weight without each dialog inventing its own card.
type alertOptions struct {
	Open          *bool
	Width         float32
	Title         string
	Message       string
	BadgeColor    s.Color
	Danger        bool
	Body          func()
	CheckboxLabel string
	Checkbox      *bool
	CancelLabel   string
	ConfirmLabel  string
	FocusCancel   bool
	// OnCancel and OnConfirm run from the buttons themselves: a caller
	// cannot read the result of alertCard after the view returns, because
	// clicks happen long after the build.
	OnCancel  func()
	OnConfirm func()
}

// alertCard draws the alert variant and reports whether its main button was
// pressed. The caller runs the action after the dialog has closed.
func alertCard(o alertOptions) bool {
	if !*o.Open {
		return false
	}

	w := o.Width
	if w <= 0 {
		w = 480
	}
	accent := s.Palette.Accent
	if o.Danger {
		accent = s.Palette.Danger
	}
	cancelLabel := o.CancelLabel
	if cancelLabel == "" {
		cancelLabel = L("取消")
	}
	confirmed := false
	open := bindBool(o.Open)
	ui.DialogBase(open, func(backdrop, panel ui.Element) {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		backdrop.Style(s.Background(s.RGBA(7, 8, 11, 0.64)))
		// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
		// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .MaxHeightPercent is an attribute now: put s.MaxHeight(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .MaxWidthPercent is an attribute now: put s.MaxWidth(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Width is an attribute now: put s.Width(…) in the element's Style, given a signal or a function of the state
		panel.Style(
			s.Width(w), s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(94)), s.Radius(24),
			s.Background(s.Palette.Surface.Alpha(0.88)), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(0.75)),
			s.Shadow(s.BoxShadow{Y: 28, Blur: 72, Color: s.RGBA(12, 10, 16, 0.38)}),
		).Role(ui.RoleDialog).Label(o.Title).Description(o.Message)
		panel.Children(func() {
			ui.Column().Style(s.Width(s.Fill)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(30, 28, 24, 28), s.Gap(12), s.Align(s.Center)).Children(func() {
					// TODO(mygo 1.0): .Background(o.BadgeColor.Alpha(0.12)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(o.BadgeColor.Alpha(0.34)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(s.Width(54), s.Height(54), s.Radius(27), s.Background(o.BadgeColor.Alpha(0.12)), s.BorderWidth(1), s.BorderColor(o.BadgeColor.Alpha(0.34)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						// TODO(mygo 1.0): .TextColor(o.BadgeColor) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
						ui.Icon(iconAlert).Style(s.Width(24), s.Height(24), s.TextColor(o.BadgeColor))
					})
					ui.Text(o.Title).Style(s.FontSize(20), s.FontWeight(s.Bold), s.TextAlign(s.Center), s.MaxWidth(392), s.MaxLines(3))
					if o.Message != "" {
						ui.Text(o.Message).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center), s.MaxWidth(420), s.MaxLines(4))
					}
					if o.Body != nil {
						o.Body()
					}
					if o.CheckboxLabel != "" && o.Checkbox != nil {
						ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center), s.Padding(2, 0, 0, 0)).Children(func() {
							ui.Checkbox(bindBool(o.Checkbox), o.CheckboxLabel)
						})
					}
				})
				divider()
				ui.Row().Style(s.Width(s.Fill), s.Height(52)).Children(func() {
					// The footer buttons each fill half the card, so the
					// default focus ring reads as a stray border around one
					// half of the split footer. Keep the keyboard focus and
					// its Enter/Space handling, but not the ring.
					cancel := ui.Button(cancelLabel).Style(s.Grow(1), s.Height(52), s.Padding(0), s.Background(s.Transparent), s.BorderWidth(0), s.BorderColor(s.Transparent), s.TextColor(s.Palette.
						TextMuted), s.Align(s.Center), s.Justify(s.Center), s.Radius(0, 0, 0, 24)).
						FocusRing(false)
					if o.FocusCancel {
						cancel.AutoFocus()
					}
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					cancel.Style(s.Hover(s.Background(s.Palette.SurfaceHover.Alpha(0.62))))
					// TODO(mygo 1.0): this handler changes *o.Open, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					cancel.OnClick(func() {
						*o.Open = false
						open.Set(false)
						if o.OnCancel != nil {
							o.OnCancel()
						}
					})
					// TODO(mygo 1.0): .Background(s.Palette.Border.Alpha(0.9)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Box().Style(s.Width(1), s.Height(52), s.Background(s.Palette.Border.Alpha(0.9)))
					confirm := ui.Button(o.ConfirmLabel).Style(s.Grow(1), s.Height(52), s.Padding(0), s.Background(s.Transparent), s.BorderWidth(0), s.BorderColor(s.Transparent), s.TextColor(accent), s.FontWeight(s.Bold), s.Align(s.Center), s.Justify(s.Center), s.Radius(0, 0, 24, 0)).
						FocusRing(false)
					if !o.FocusCancel {
						confirm.AutoFocus()
					}
					// TODO(mygo 1.0): Hovered() is gone: style the hover with s.Hover(…), or follow it with .OnHover(func(in bool) { … })
					confirm.Style(s.Hover(s.Background(accent.Alpha(0.09))))
					// TODO(mygo 1.0): this handler changes confirmed, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
					confirm.OnClick(func() {
						confirmed = true
						*o.Open = false
						open.Set(false)
						if o.OnConfirm != nil {
							o.OnConfirm()
						}
					})
				})
			})
		})
	})
	return confirmed
}
