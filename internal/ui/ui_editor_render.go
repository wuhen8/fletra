package ui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

// editorTabChip is one file tab in the floating editor. The close button is
// built inside the chip so a close does not also activate the tab.
func (d *desk) editorTabChip(ed *remoteEditor, active bool, onActivate, onClose func()) ui.Element {
	attrs := []s.Attr{s.Height(28), s.Padding(0, 7), s.Gap(5), s.Radius(7),
		s.BorderWidth(1), s.BorderColor(s.Palette.Border)}
	if active {
		attrs = append(attrs, s.Background(s.Palette.Accent.Alpha(0.14)), s.BorderColor(s.Palette.Accent.Alpha(0.42)))
	} else {
		attrs = append(attrs, s.Background(s.Palette.Background))
	}
	chip := ui.Row().Style(attrs...)
	chip.Children(func() {
		ui.Icon(iconEdit).Style(s.Width(11), s.Height(11), s.TextColor(ternary(active, s.Palette.Accent, s.Palette.TextMuted)))
		nameAttrs := []s.Attr{s.FontSize(11), s.TextColor(ternary(active, s.Palette.Text, s.Palette.TextMuted)), s.MaxWidth(150), s.SingleLine(true)}
		if active {
			nameAttrs = append(nameAttrs, s.FontWeight(s.Bold))
		}
		ui.Text(ed.Entry.Name).Style(nameAttrs...)
		if st := ed.State; st != nil {
			ui.Dynamic(func() {
				st.Version()
				if st.Buffer.Modified() {
					ui.Box().Style(s.Width(5), s.Height(5), s.Radius(2.5), s.Background(s.Palette.Warning))
				}
			})
		}
		closeBtn := ui.Button("").Label(L("关闭编辑器标签")).Style(s.Width(16), s.Height(16), s.Padding(0), s.Radius(4),
			s.Background(s.Palette.Background.Alpha(0)), s.BorderWidth(0), s.BorderColor(s.Palette.Border.Alpha(0)),
			s.TextColor(s.Palette.TextMuted))
		closeBtn.Children(func() {
			ui.Icon(iconX).Style(s.Width(9), s.Height(9))
		})
		closeBtn.OnClick(onClose)
	})
	chip.OnClick(onActivate)
	return chip
}

func (d *desk) fileEditorView() {
	w := d.editor
	if w == nil || !w.Open || len(w.Tabs) == 0 {
		return
	}
	// A native editor window paints the same panel in its own content. The
	// main window must not paint a second copy over the terminal.
	if w.Win != nil && !w.Win.IsDestroyed() {
		return
	}
	if w.Win != nil {
		w.Win = nil
	}
	d.drawFileEditor()
}

func (d *desk) editorNativeView() {
	if w := d.editor; w != nil {
		applyModernTheme(d.settings.Theme, &w.ThemeKey)
	}
	d.directDialogs = true
	d.drawFileEditor()
	d.confirmView()
	d.directDialogs = false
}

func (d *desk) drawFileEditor() {
	c := ui.Current()
	w := d.editor
	if w == nil || !w.Open || len(w.Tabs) == 0 {
		return
	}
	native := w.Win != nil
	viewW, viewH := float32(1360), float32(855)
	if sz := c.Size().Get(); sz.Width > 0 && sz.Height > 0 {
		viewW, viewH = sz.Width, sz.Height
	}
	winW, winH := editorWindowSize(viewW, viewH)
	if native {
		winW, winH = viewW, viewH
		if winW <= 0 {
			winW = 920
		}
		if winH <= 0 {
			winH = 600
		}
		w.W, w.H = winW, winH
		w.Pos = ui.Point{}
	} else {
		w.W, w.H = winW, winH
		if !w.PosSet {
			// Keep the left of the terminal visible: the editor starts at the
			// right edge, and can still be dragged anywhere.
			w.Pos = ui.Point{X: viewW - winW - 36, Y: 52}
			w.PosSet = true
		}
		w.Pos = d.clampEditorPos(w.Pos, winW, winH, viewW, viewH)
	}
	active := d.activeEditor()

	ui.Overlay(func() {
		windowAttrs := []s.Attr{s.Position(s.Absolute),
			s.Dynamic(func() s.Attr { return s.Left(w.Pos.X) }),
			s.Dynamic(func() s.Attr { return s.Top(w.Pos.Y) }),
			s.Width(winW), s.Height(winH),
			s.Background(s.Palette.Surface)}
		if !native {
			windowAttrs = append(windowAttrs, s.BorderWidth(1), s.BorderColor(s.Palette.Border.Alpha(0.9)), s.Radius(14),
				s.Shadow(s.BoxShadow{Y: 18, Blur: 48, Color: s.RGBA(16, 12, 24, 0.22)}))
		}
		window := ui.Column().Style(windowAttrs...)
		window.Children(func() {
			headerAttrs := []s.Attr{s.Height(42), s.Padding(0, 8), s.Gap(8), s.Align(s.Center),
				s.Background(s.Palette.Background), s.BorderColor(s.Palette.Border), s.BorderWidth(0, 0, 1, 0)}
			if native {
				headerAttrs = append(headerAttrs, s.Cursor(s.CursorDefault))
			} else {
				headerAttrs = append(headerAttrs, s.Cursor(s.CursorMove))
			}
			header := ui.Row().Style(headerAttrs...)
			if !native {
				header.Tooltip(L("拖动顶部空白处移动窗口"))
			}
			header.Draw(func(_ *ui.Painter, r ui.Rect) { w.Header = r })
			// The title bar's children (the icon, the title, the tab strip)
			// take the pointer themselves, so the header never sees a press
			// on them: give the same drag to the parts, and let the title
			// row's decorations pass the pointer through to it.
			dragWindow := func(ev ui.PointerEvent) {
				if native {
					return
				}
				switch ev.Kind {
				case ui.PointerPress:
					if ev.Button != 0 {
						return
					}
					absX, absY := ev.Window.X, ev.Window.Y
					if rectHas(w.CloseButton, absX, absY) {
						return
					}
					for _, chip := range w.ChipRects {
						if rectHas(chip, absX, absY) {
							return
						}
					}
					w.Drag = editorDragState{armed: true, startX: absX, startY: absY, startPos: w.Pos}
				case ui.PointerMove:
					if !w.Drag.armed || ev.Button != 0 {
						return
					}
					dx, dy := ev.Window.X-w.Drag.startX, ev.Window.Y-w.Drag.startY
					if !w.Drag.active && abs32(dx) < 4 && abs32(dy) < 4 {
						return
					}
					w.Drag.active = true
					w.Pos = d.clampEditorPos(ui.Point{
						X: w.Drag.startPos.X + dx,
						Y: w.Drag.startPos.Y + dy,
					}, w.W, w.H, viewW, viewH)
					if d.rootEl.Valid() {
						d.rootEl.Repaint()
					}
				case ui.PointerRelease:
					w.Drag = editorDragState{}
				}
			}
			header.Children(func() {
				strip := d.scrollPane("ui_files.go:1").Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX), s.Grow(1), s.Height(34))
				strip.Draw(func(_ *ui.Painter, r ui.Rect) { w.TabStrip = r })
				strip.Children(func() {
					w.ChipRects = w.ChipRects[:0]
					for i := 0; i < len(w.Tabs); i++ {
						i := i
						ed := w.Tabs[i]
						chip := d.editorTabChip(ed, i == w.Active, func() {
							w.Active = i
							w.Open = true
							w.FocusPending = true
							d.syncEditorWindowTitle()
							d.invalidateEditor()
						}, func() {
							d.closeFileEditor(ed)
						})
						chip.Draw(func(_ *ui.Painter, r ui.Rect) {
							w.ChipRects = append(w.ChipRects, r)
						})
					}
				})
				closeWindow := iconButton(iconX, L("关闭编辑器窗口"))
				closeWindow.Draw(func(_ *ui.Painter, r ui.Rect) { w.CloseButton = r })
				closeWindow.OnClick(func() {
					d.closeEditorWindow()
				})
			})
			// A press anywhere on the title bar that is not a tab chip or the
			// close button drags the in-app fallback window. The native window
			// moves with the system title bar, and the layer must not observe
			// its pointer input as if it were the main window's.
			if !native {
				drag := ui.Box().Style(s.Position(s.Absolute), s.Left(0), s.Top(0), s.Width(winW), s.Height(42))
				drag.HitTest(func(x, y float32, _ ui.Rect) bool {
					ax, ay := x, y
					if w.Header.W > 0 && (ay < w.Header.Y || ay > w.Header.Y+w.Header.H) {
						return false
					}
					if rectHas(w.CloseButton, ax, ay) {
						return false
					}
					for _, chip := range w.ChipRects {
						if rectHas(chip, ax, ay) {
							return false
						}
					}
					return true
				})
				drag.OnPointer(dragWindow)
				drag.ObserveInput(d.afterInput)
			}
			ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Padding(10, 12, 8, 12), s.Gap(8)).Children(func() {
				if active == nil {
					return
				}
				ui.Row().Style(s.Height(24), s.Gap(7), s.Align(s.Center)).Children(func() {
					ui.Text(active.Entry.Name).Style(s.FontSize(13), s.FontWeight(s.Bold), s.SingleLine(true))
					ui.Text(active.Entry.Path).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.Font("monospace"), s.Grow(1), s.SingleLine(true))
					if active.State != nil {
						if lang := active.State.Buffer.Language(); lang != nil {
							pill(lang.Name, s.Palette.Accent)
						}
						st := active.State
						ui.Dynamic(func() {
							st.Version()
							if st.Buffer.Modified() {
								pill(L("未保存"), s.Palette.Warning)
							}
						})
					}
					if active.Saving {
						ui.Text(L("保存中…")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
					}
				})
				if active.Err != "" {
					ui.Row().Style(s.Padding(7, 9), s.Gap(7), s.Align(s.Center), s.Radius(7), s.Background(s.Palette.
						Danger.Alpha(0.08)), s.BorderWidth(1), s.BorderColor(s.Palette.
						Danger.Alpha(0.25))).Children(func() {
						ui.Icon(iconAlert).Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.Danger))
						ui.Text(active.Err).Style(s.FontSize(10), s.TextColor(s.Palette.Danger), s.Grow(1), s.MaxLines(2))
					})
				}
				if active.Loading {
					ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Text(L("正在读取远端文件…")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					})
				} else if active.State != nil {
					refocus := w.FocusPending || active.State.Focused()
					edView := editor.View(active.State).Style(s.Grow(1), s.Width(s.Fill))
					if refocus {
						edView.AutoFocus()
						w.FocusPending = false
					}
				} else if active.Err == "" {
					ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Text(L("文件尚未打开")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					})
				}
				ui.Row().Style(s.Height(30), s.Gap(7), s.Align(s.Center)).Children(func() {
					ui.Text(L("拖动标题栏移动窗口 · ⌘/Ctrl+S 保存 · ⌘/Ctrl+R 重新加载 · ⌘/Ctrl+F 查找 · 保存会直接覆盖远端文件。")).
						Style(s.FontSize(9), s.TextColor(s.Palette.TextMuted), s.Grow(1), s.SingleLine(true))
					ui.Button(L("重新加载")).Tooltip(L("重新加载远端文件（⌘/Ctrl+R）")).OnClick(func() {
						d.reloadFileEditor(active)
					})
					ui.PrimaryButton(L("保存")).Tooltip(L("保存到远端（⌘/Ctrl+S）")).OnClick(func() {
						d.saveFileEditor(active)
					})
				})
			})
			window.OnShortcut(ui.Cmd, ui.KeyS, func() { d.saveFileEditor(active) })
			window.OnShortcut(ui.Cmd, ui.KeyR, func() { d.reloadFileEditor(active) })
		})
	})
}
