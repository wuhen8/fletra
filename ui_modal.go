package main

import (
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

// modalCard draws the shared dialog frame and calls body and footer to fill
// the two content slots. The footer starts on the left, so a caller that has
// a hint line adds a growing text first and then the buttons; without one,
// add a growing spacer so the buttons stay right aligned.
func modalCard(c *ui.Context, o modalOptions, body func(), footer func()) {
	if !*o.Open {
		return
	}
	t := c.Theme()
	w := o.Width
	if w <= 0 {
		w = modalDefaultWidth
	}
	ui.DialogBase(c, o.Open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(8, 9, 12, 0.54))
		panel.Width(w).MaxWidthPercent(94).MaxHeightPercent(94).Radius(16).Background(t.Surface).Border(1, t.Border).
			Shadow(0, 22, 60, 0, ui.RGBA(12, 10, 16, 0.30)).
			Role(ui.RoleDialog).Label(o.Title)
		if o.Description != "" {
			panel.Description(o.Description)
		}
		panel.Children(func() {
			ui.Column(c).FillWidth().Children(func() {
				ui.Row(c).FillWidth().Padding(22, 22, 14, 22).Gap(10).AlignItems(ui.Center).Children(func() {
					ui.Column(c).Gap(3).Grow(1).Children(func() {
						ui.Text(c, o.Title).FontSize(18).Bold()
						if o.Subtitle != "" {
							sub := ui.Text(c, o.Subtitle).FontSize(11).TextColor(t.TextMuted).MaxLines(2)
							if o.SubtitleMono {
								sub.Font("monospace")
							}
						}
					})
					if iconButton(c, iconX, L("关闭")).Clicked() {
						*o.Open = false
					}
				})
				ui.Column(c).FillWidth().Padding(22, 22, 18, 22).Gap(12).Children(body)
				divider(c)
				ui.Row(c).FillWidth().Padding(16, 22, 18, 22).Gap(8).AlignItems(ui.Center).Children(footer)
			})
		})
	})
}

// modalSpacer pushes footer buttons to the end when there is no hint text.
func modalSpacer(c *ui.Context) {
	ui.Row(c).Grow(1)
}

// modalCancelButton is the secondary action of every footer.
func modalCancelButton(c *ui.Context, onClick func()) {
	if ui.Button(c, L("取消")).Clicked() {
		onClick()
	}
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
	BadgeColor    ui.Color
	Danger        bool
	Body          func()
	CheckboxLabel string
	Checkbox      *bool
	CancelLabel   string
	ConfirmLabel  string
	FocusCancel   bool
}

// alertCard draws the alert variant and reports whether its main button was
// pressed. The caller runs the action after the dialog has closed.
func alertCard(c *ui.Context, o alertOptions) bool {
	if !*o.Open {
		return false
	}
	t := c.Theme()
	w := o.Width
	if w <= 0 {
		w = 480
	}
	accent := t.Accent
	if o.Danger {
		accent = t.Danger
	}
	cancelLabel := o.CancelLabel
	if cancelLabel == "" {
		cancelLabel = L("取消")
	}
	confirmed := false
	ui.DialogBase(c, o.Open, func(backdrop, panel ui.Element) {
		backdrop.Background(ui.RGBA(7, 8, 11, 0.64))
		panel.Width(w).MaxWidthPercent(94).MaxHeightPercent(94).Radius(24).
			Background(t.Surface.Alpha(0.88)).Border(1, t.Border.Alpha(0.75)).
			Shadow(0, 28, 72, 0, ui.RGBA(12, 10, 16, 0.38)).
			Role(ui.RoleDialog).Label(o.Title).Description(o.Message)
		panel.Children(func() {
			ui.Column(c).FillWidth().Children(func() {
				ui.Column(c).FillWidth().Padding(30, 28, 24, 28).Gap(12).AlignItems(ui.Center).Children(func() {
					ui.Row(c).Size(54, 54).Radius(27).Background(o.BadgeColor.Alpha(0.12)).
						Border(1, o.BadgeColor.Alpha(0.34)).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
						ui.Icon(c, iconAlert).Size(24, 24).TextColor(o.BadgeColor)
					})
					ui.Text(c, o.Title).FontSize(20).Bold().TextAlign(ui.Center).MaxWidth(392).MaxLines(3)
					if o.Message != "" {
						ui.Text(c, o.Message).FontSize(12).TextColor(t.TextMuted).
							TextAlign(ui.Center).MaxWidth(420).MaxLines(4)
					}
					if o.Body != nil {
						o.Body()
					}
					if o.CheckboxLabel != "" && o.Checkbox != nil {
						ui.Row(c).FillWidth().Justify(ui.Center).Padding(2, 0, 0, 0).Children(func() {
							ui.Checkbox(c, o.Checkbox, o.CheckboxLabel)
						})
					}
				})
				divider(c)
				ui.Row(c).FillWidth().Height(52).Children(func() {
					cancel := ui.Button(c, cancelLabel).Grow(1).Height(52).Padding(0).
						Background(ui.Transparent).Border(0, ui.Transparent).TextColor(t.TextMuted).
						AlignItems(ui.Center).Justify(ui.Center).Radius(0, 0, 0, 24)
					if o.FocusCancel {
						cancel.AutoFocus()
					}
					if cancel.Hovered() {
						cancel.Background(t.SurfaceHover.Alpha(0.62))
					}
					if cancel.Clicked() {
						*o.Open = false
					}
					ui.Box(c).Width(1).Height(52).Background(t.Border.Alpha(0.9))
					confirm := ui.Button(c, o.ConfirmLabel).Grow(1).Height(52).Padding(0).
						Background(ui.Transparent).Border(0, ui.Transparent).TextColor(accent).Bold().
						AlignItems(ui.Center).Justify(ui.Center).Radius(0, 0, 24, 0)
					if !o.FocusCancel {
						confirm.AutoFocus()
					}
					if confirm.Hovered() {
						confirm.Background(accent.Alpha(0.09))
					}
					if confirm.Clicked() {
						confirmed = true
						*o.Open = false
					}
				})
			})
		})
	})
	return confirmed
}
