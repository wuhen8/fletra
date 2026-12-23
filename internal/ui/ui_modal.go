package ui

import (
	"fmt"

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

// modalCard registers the latest content of a form dialog. The main window's
// persistent DialogBase layers read it from modalSlots, so rebuilding the
// page behind a dialog never remounts the dialog or drops field focus.
func (d *desk) modalCard(o modalOptions, body func(), footer func()) {
	if !*o.Open {
		return
	}
	if d.directDialogs {
		// A detached tab paints its own dialogs: there is no shared host in
		// that window, so declare the frame directly here.
		open := bindBool(o.Open)
		modalCardFrame(o, open, d.scrollState(fmt.Sprintf("modal:%p", o.Open)), func() {
			ui.Dynamic(func() {
				d.buildRegion(func() {
					d.ver.Get()
					d.modalBodyVer.Get()
					body()
				})
			})
		}, func() {
			ui.Dynamic(func() {
				d.buildRegion(func() {
					d.ver.Get()
					if footer != nil {
						footer()
					}
				})
			})
		})
		return
	}
	d.ensureModalHost()
	slot := d.modalSlots[o.Open]
	if slot == nil {
		slot = &modalSlot{}
		d.modalSlots[o.Open] = slot
	}
	slot.opts, slot.body, slot.footer = o, body, footer
	d.modalCloses[o.Open] = o.OnClose
	if sig := d.modalOpens[o.Open]; sig == nil || !sig.Peek() {
		d.requestDialogSync()
	}
}

// closeModal turns a dialog's flag off and closes its layer in the same
// event. A footer button that only wrote the flag left the layer on screen
// until some later input rebuilt the view, which reads as a dead button.
func (d *desk) closeModal(p *bool) {
	if p == nil {
		return
	}
	d.closeSelectPopups()
	*p = false
	if sig := d.modalOpens[p]; sig != nil && sig.Peek() {
		sig.Set(false)
	}
	delete(d.modalSlots, p)
	delete(d.alertSlots, p)
}

// syncModalSignals closes layers whose dialog flag was turned off outside
// closeModal, such as a footer button writing its pointer directly.
func (d *desk) syncModalSignals() {
	for p, sig := range d.modalOpens {
		if *p {
			continue
		}
		if sig.Peek() {
			sig.Set(false)
		}
		delete(d.modalSlots, p)
		delete(d.alertSlots, p)
	}
}

// modalCardFrame draws the shared dialog frame and calls body and footer to
// fill the two content slots. The footer starts on the left, so a caller that
// has a hint line adds a growing text first and then the buttons; without
// one, add a growing spacer so the buttons stay right aligned.
func modalCardFrame(o modalOptions, open *ui.Signal[bool], scroll *ui.ScrollState, body func(), footer func()) {
	ui.DialogBase(open, func(backdrop, panel ui.Element) {
		modalCardLayer(o, open, scroll, body, footer, backdrop, panel)
	})
}

func modalCardLayer(o modalOptions, open *ui.Signal[bool], scroll *ui.ScrollState, body func(), footer func(), backdrop, panel ui.Element) {
	w := o.Width
	if w <= 0 {
		w = modalDefaultWidth
	}
	viewportH := float32(0)
	if c := ui.Current(); c != nil {
		viewportH = c.Size().Get().Height
	}
	bodyMax := viewportH*0.94 - 210
	if bodyMax < 72 {
		bodyMax = 72
	}
	backdrop.Style(s.Background(s.RGBA(8, 9, 12, 0.54)))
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
				iconButton(iconX, L("关闭")).OnClick(func() {
					*o.Open = false
					if o.OnClose != nil {
						o.OnClose()
					}
					open.Set(false)
				})
			})
			ui.ScrollView().TrackScroll(scroll).Style(s.Width(s.Fill), s.MaxHeight(bodyMax), s.Shrink(1), s.MinHeight(0)).Children(func() {
				ui.Column().Style(s.Width(s.Fill), s.Padding(22, 22, 18, 22), s.Gap(12)).Children(body)
			})
			divider()
			ui.Row().Style(s.Width(s.Fill), s.Padding(16, 22, 18, 22), s.Gap(8), s.Align(s.Center)).Children(footer)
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

// alertCard registers the alert variant with the dialog host. The caller
// runs the action from the buttons themselves.
func (d *desk) alertCard(o alertOptions) bool {
	if !*o.Open {
		return false
	}
	if d.directDialogs {
		d.alertCardFrame(o, bindBool(o.Open), true)
		return false
	}
	d.ensureModalHost()
	slot := d.alertSlots[o.Open]
	if slot == nil {
		slot = &alertSlot{}
		d.alertSlots[o.Open] = slot
	}
	slot.opts = o
	d.modalCloses[o.Open] = o.OnCancel
	if sig := d.modalOpens[o.Open]; sig == nil || !sig.Peek() {
		d.requestDialogSync()
	}
	return false
}

// alertCardFrame draws the alert variant in a layer declared by its caller.
func (d *desk) alertCardFrame(o alertOptions, open *ui.Signal[bool], direct bool) {
	var resolved bool
	if direct {
		// In a window without the main dialog host, Escape or a backdrop
		// press only clears this local signal. Mirror it into the caller's
		// flag and run the cancel path so stale actions do not survive.
		ui.Watch(func() bool { return open.Get() }, func(v, old bool) {
			if v || old == v || resolved {
				return
			}
			resolved = true
			*o.Open = false
			if o.OnCancel != nil {
				o.OnCancel()
			}
		})
	}
	ui.DialogBase(open, func(backdrop, panel ui.Element) {
		if direct {
			d.alertCardLayer(o, open, &resolved, backdrop, panel)
			return
		}
		d.alertCardLayer(o, open, nil, backdrop, panel)
	})
}

func (d *desk) alertCardLayer(o alertOptions, open *ui.Signal[bool], resolved *bool, backdrop, panel ui.Element) {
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
	backdrop.Style(s.Background(s.RGBA(7, 8, 11, 0.64)))
	panel.Style(
		s.Width(w), s.MaxWidth(s.Percent(94)), s.MaxHeight(s.Percent(94)), s.Radius(24),
		s.Background(s.Palette.Surface.Alpha(0.88)), s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(0.75)),
		s.Shadow(s.BoxShadow{Y: 28, Blur: 72, Color: s.RGBA(12, 10, 16, 0.38)}),
	).Role(ui.RoleDialog).Label(o.Title).Description(o.Message)
	panel.Children(func() {
		ui.Column().Style(s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Padding(30, 28, 24, 28), s.Gap(12), s.Align(s.Center)).Children(func() {
				ui.Row().Style(s.Width(54), s.Height(54), s.Radius(27), s.Background(o.BadgeColor.Alpha(0.12)), s.BorderWidth(1), s.BorderColor(o.BadgeColor.Alpha(0.34)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Icon(iconAlert).Style(s.Width(24), s.Height(24), s.TextColor(o.BadgeColor))
				})
				ui.Text(o.Title).Style(s.FontSize(20), s.FontWeight(s.Bold), s.TextAlign(s.Center), s.MaxWidth(392), s.MaxLines(3))
				if o.Message != "" {
					ui.Text(o.Message).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center), s.MaxWidth(420), s.MaxLines(4))
				}
				if o.Body != nil {
					ui.Dynamic(func() {
						d.buildRegion(func() {
							d.ver.Get()
							o.Body()
						})
					})
				}
				if o.CheckboxLabel != "" && o.Checkbox != nil {
					ui.Row().Style(s.Width(s.Fill), s.Justify(s.Center), s.Padding(2, 0, 0, 0)).Children(func() {
						ui.Checkbox(bindBool(o.Checkbox), o.CheckboxLabel)
					})
				}
			})
			divider()
			ui.Row().Style(s.Width(s.Fill), s.Height(52)).Children(func() {
				// The footer buttons each fill half the card, so focus
				// drawn on open reads as a stray border around one half
				// of the split footer. AutoFocus with NoRing keeps the
				// keyboard focus and Enter/Space handling without the
				// ring; Tab still shows where the keyboard focus moved.
				cancel := ui.Button(cancelLabel).Style(s.Grow(1), s.Height(52), s.Padding(0), s.Background(s.Transparent), s.BorderWidth(0), s.BorderColor(s.Transparent), s.TextColor(s.Palette.
					TextMuted), s.Align(s.Center), s.Justify(s.Center), s.Radius(0, 0, 0, 24))
				if o.FocusCancel {
					cancel.AutoFocus(ui.FocusOptions{NoRing: true})
				}
				cancel.Style(s.Hover(s.Background(s.Palette.SurfaceHover.Alpha(0.62))))
				cancel.OnClick(func() {
					if resolved != nil {
						*resolved = true
					}
					*o.Open = false
					open.Set(false)
					if o.OnCancel != nil {
						o.OnCancel()
					}
				})
				ui.Box().Style(s.Width(1), s.Height(52), s.Background(s.Palette.Border.Alpha(0.9)))
				confirm := ui.Button(o.ConfirmLabel).Style(s.Grow(1), s.Height(52), s.Padding(0), s.Background(s.Transparent), s.BorderWidth(0), s.BorderColor(s.Transparent), s.TextColor(accent), s.FontWeight(s.Bold), s.Align(s.Center), s.Justify(s.Center), s.Radius(0, 0, 24, 0))
				if !o.FocusCancel {
					confirm.AutoFocus(ui.FocusOptions{NoRing: true})
				}
				confirm.Style(s.Hover(s.Background(accent.Alpha(0.09))))
				confirm.OnClick(func() {
					if resolved != nil {
						*resolved = true
					}
					*o.Open = false
					open.Set(false)
					if o.OnConfirm != nil {
						o.OnConfirm()
					}
				})
			})
		})
	})
}
