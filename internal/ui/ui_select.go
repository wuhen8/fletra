package ui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// selectValue builds a drop-down whose open state survives Fletra's view
// rebuilds. MyGo's ui.Select owns a fresh open signal on every build, so a
// rebuild caused by input elsewhere on the page (or by a terminal update)
// tears the popup layer down as soon as the trigger press ends. Keeping the
// open signal in the desk, keyed by a stable field name, lets the rebuilt
// select reattach its options instead of collapsing them.
func (d *desk) selectValue(key, initial string, options []string, apply func(string)) ui.Element {
	open := d.selectOpenSignal(key)
	selected := ui.NewSignal(initial)
	parts := ui.SelectBaseOpen(selected, open)
	themeRadius := float32(6)
	if c := ui.Current(); c != nil {
		if r := c.Theme().Radius; r > 0 {
			themeRadius = r
		}
	}
	trigger := parts.Trigger.Style(
		s.Direction(s.Horizontal), s.Align(s.Center), s.Justify(s.SpaceBetween), s.Gap(6), s.NoShrink(true),
		s.Padding(6, 14), s.Radius(themeRadius),
		s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Hover(s.Background(s.Palette.SurfaceHover)), s.Pressed(s.Background(s.Palette.SurfacePressed)),
		s.MinWidth(140),
	)
	trigger.Children(func() {
		ui.Text(selected).Style(s.SingleLine(true))
		arrow := ui.Box().Style(s.Width(10), s.Height(10), s.NoShrink(true), s.AlignSelf(s.Center))
		arrow.Draw(func(p *ui.Painter, r ui.Rect) {
			var path ui.Path
			path.MoveTo(r.X+r.W*0.1, r.Y+r.H*0.3).LineTo(r.X+r.W*0.5, r.Y+r.H*0.7).LineTo(r.X+r.W*0.9, r.Y+r.H*0.3)
			p.StrokePath(&path, 1.5, s.Palette.TextMuted)
		})
	})
	parts.Popup(func(panel ui.Element) {
		panel.Style(
			s.Padding(4), s.Radius(themeRadius+2), s.MinWidth(160), s.Overflow(s.Scroll),
			s.Background(s.Palette.Background), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			s.Shadow(s.BoxShadow{Y: 6, Blur: 20, Color: s.RGBA(0, 0, 0, 0.16)}),
		)
		for _, o := range options {
			option := o
			item := parts.Item(option).Label(option).Style(
				s.Direction(s.Horizontal), s.Align(s.Center), s.Gap(8), s.Padding(4, 8), s.MinHeight(24), s.Radius(max(themeRadius-1, 0)),
				s.Focused(s.Background(s.Palette.Accent), s.TextColor(s.Palette.AccentText)),
			)
			item.Children(func() {
				ui.Text(func() string {
					if selected.Get() == option {
						return "✓"
					}
					return ""
				}).Style(s.Width(12), s.NoShrink(true))
				ui.Text(option)
			})
		}
	})
	trigger.OnChange(func() { apply(selected.Get()) })
	return trigger
}

func (d *desk) selectOpenSignal(key string) *ui.Signal[bool] {
	if d.selectOpens == nil {
		d.selectOpens = make(map[string]*ui.Signal[bool])
	}
	sig := d.selectOpens[key]
	if sig == nil {
		sig = ui.NewSignal(false)
		d.selectOpens[key] = sig
	}
	return sig
}

// closeSelectPopups drops any transient drop-down state when the page or
// dialog that owns it goes away.
func (d *desk) closeSelectPopups() {
	for _, sig := range d.selectOpens {
		if sig.Peek() {
			sig.Set(false)
		}
	}
}
