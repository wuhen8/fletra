package ui

import (
	"image"
	"image/color"
	"strconv"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/wuhen8/fletra/internal/term"
)

func (ts *termState) bitmapFor(id uint32) *ui.Bitmap {
	if ts.emu == nil {
		return nil
	}
	img := ts.emu.Image(id)
	if img == nil || img.Source == nil {
		return nil
	}
	now := time.Now()
	frame := img.FrameNumber(now)
	if bmp, ok := ts.images[id]; ok && ts.imageFrames[id] == frame && ts.imageVersions[id] == img.Version {
		return bmp
	}
	if ts.images == nil || len(ts.images) > 64 {
		ts.images = map[uint32]*ui.Bitmap{}
		ts.imageFrames = map[uint32]int{}
		ts.imageVersions = map[uint32]uint64{}
	}
	if ts.imageFrames == nil {
		ts.imageFrames = map[uint32]int{}
	}
	if ts.imageVersions == nil {
		ts.imageVersions = map[uint32]uint64{}
	}
	bmp := ui.NewBitmap(img.FrameAt(now))
	ts.images[id] = bmp
	ts.imageFrames[id] = frame
	ts.imageVersions[id] = img.Version
	return bmp
}

// invalidateFrame forces the next draw to repaint every cached row. The row
// canvases outlive the window's GPU surface, so after the window returns from
// being hidden, occluded or switched away, their textures may no longer hold
// the pixels they held when frameValid was set.
func (ts *termState) invalidateFrame() {
	if ts != nil {
		ts.frameForceDirty = true
	}
}

// frameCacheBytes estimates the pixel memory held by the row canvases. It is
// the terminal's visible bitmap once, not an extra copy per row.
func (ts *termState) frameCacheBytes() int64 {
	if ts == nil || len(ts.frameRows) == 0 || ts.frameRowPixW <= 0 || ts.frameRowPixH <= 0 {
		return 0
	}
	return int64(ts.frameRowPixW) * int64(ts.frameRowPixH) * 4 * int64(len(ts.frameRows))
}

// releaseFrameCache frees the row canvases of a terminal that is no longer
// visible. The next activation rebuilds them from the emulator snapshot; the
// emulator and scrollback are untouched.
func (ts *termState) releaseFrameCache() {
	if ts == nil {
		return
	}
	ts.frameRows = nil
	ts.frameDirty = nil
	ts.frameValid = false
	ts.frameForceDirty = false
	ts.frameSnapshot = term.Snapshot{}
	ts.frameDrawnAt = time.Time{}
}

// rotateTerminalRows moves the row canvases with a viewport shift. A
// positive shift shows later lines: the first rows leave and the last rows
// enter. Reversing three ranges rotates in place, so a wheel event allocates
// nothing.
func rotateTerminalRows(rows []*ui.Canvas, shift int) {
	n := len(rows)
	if n < 2 || shift == 0 {
		return
	}
	if shift >= n || shift <= -n {
		for i := range rows {
			rows[i] = nil
		}
		return
	}
	if shift < 0 {
		shift += n
	}
	reverse := func(a []*ui.Canvas) {
		for i, j := 0, len(a)-1; i < j; i, j = i+1, j-1 {
			a[i], a[j] = a[j], a[i]
		}
	}
	reverse(rows[:shift])
	reverse(rows[shift:])
	reverse(rows)
}

// paintTerminalRow paints one row into a row canvas. Coordinates are canvas
// pixels: the caller passes a device-scaled cell grid so retina text stays
// sharp when the canvas is composited back into the window.
func paintTerminalRow(p *ui.Painter, ts *termState, appearance terminalAppearance, line, history, cols int, cellW, cellH, fontSize, probeH float32, fg, bg, selBg s.Color) {
	p.Fill(ui.Rect{W: float32(cols) * cellW, H: cellH}, bg, 0)

	// Backgrounds.
	runStart, runColor := -1, s.Color{}
	flushBg := func(end int) {
		if runStart >= 0 && end > runStart {
			p.Fill(ui.Rect{
				X: float32(runStart) * cellW,
				Y: 0,
				W: float32(end-runStart) * cellW,
				H: cellH,
			}, runColor, 0)
		}
		runStart = -1
	}
	for x := 0; x < cols; {
		cell := termCellAt(ts.emu, history, line, x)
		w := 1
		var c s.Color
		if cell != nil {
			if cell.Width > 1 {
				w = cell.Width
			}
			_, c = termCellColors(cell.Style, fg, bg)
		}
		if ts.selected(line, x) {
			c = selBg
		}
		if hit, selected := ts.searchAt(line, x); hit {
			if selected {
				c = searchSelectedBg
			} else {
				c = searchBg
			}
		}
		if c == bg {
			flushBg(x)
		} else if runStart < 0 {
			runStart, runColor = x, c
		} else if c != runColor {
			flushBg(x)
			runStart, runColor = x, c
		}
		x += w
	}
	flushBg(cols)

	// Text.
	type spanKey struct {
		fg        s.Color
		bold      bool
		italic    bool
		underline bool
		strike    bool
	}
	type run struct {
		x     int
		text  string
		key   spanKey
		style s.Attr
	}
	var runs []run
	var cur *run
	flush := func() {
		if cur != nil && cur.text != "" {
			runs = append(runs, *cur)
		}
		cur = nil
	}
	for x := 0; x < cols; {
		cell := termCellAt(ts.emu, history, line, x)
		w := 1
		text := " "
		key := spanKey{fg: fg}
		if cell != nil {
			if cell.Width > 1 {
				w = cell.Width
			}
			if cell.Content != "" {
				text = cell.Content
			}
			cellFG, _ := termCellColors(cell.Style, fg, bg)
			key.fg = cellFG
			if _, selected := ts.searchAt(line, x); selected {
				key.fg = searchSelectedFg
			}
			key.bold = cell.Style.Attrs&term.AttrBold != 0
			key.italic = cell.Style.Attrs&term.AttrItalic != 0
			key.underline = cell.Style.Underline != 0
			key.strike = cell.Style.Attrs&term.AttrStrikethrough != 0
		}
		if cell != nil && term.IsPlaceholder(cell.Content) {
			flush()
			x += w
			continue
		}
		if cur != nil && cur.key != key {
			flush()
		}
		if w > 1 {
			flush()
			runs = append(runs, run{x: x, text: text, key: key,
				style: termSpanStyle(appearance.font, fontSize, key)})
			x += w
			continue
		}
		if cur == nil {
			cur = &run{x: x, key: key, style: termSpanStyle(appearance.font, fontSize, key)}
		}
		cur.text += text
		x += w
	}
	flush()
	textY := (cellH - probeH) / 2
	for _, rn := range runs {
		p.RichText(float32(rn.x)*cellW, textY, 0, ui.Span{Text: rn.text, Style: rn.style})
	}
}

// termSpanStyle is the look of one run of a terminal row: the appearance's
// font at that size, the run's color, and the cell's bold, italic, underline
// and strike through.
func termSpanStyle(font string, size float32, key struct {
	fg        s.Color
	bold      bool
	italic    bool
	underline bool
	strike    bool
}) s.Attr {
	attrs := []s.Attr{s.Font(font), s.FontSize(size), s.TextColor(key.fg)}
	if key.bold {
		attrs = append(attrs, s.FontWeight(s.Bold))
	}
	if key.italic {
		attrs = append(attrs, s.Italic(true))
	}
	if key.underline {
		attrs = append(attrs, s.Underline(true))
	}
	if key.strike {
		attrs = append(attrs, s.Strikethrough(true))
	}
	return s.Of(attrs...)
}

// drawTerminal paints the VT screen into r with a monospaced cell grid. The
// grid follows the window: the emulator and the remote PTY are resized to the
// columns and rows that fit. Scrollback lines are shown above the live screen
// when ts.scroll is non-zero.
// drawTerminalLocked serializes painting with windowless updates. A real
// window paints on the UI thread, but tests and screenshots render from the
// test goroutine while a local shell can still deliver output through
// desk.update.
func (d *desk) drawTerminalLocked(p *ui.Painter, r ui.Rect, ts *termState, focused bool) {
	d.uiMu.Lock()
	defer d.uiMu.Unlock()
	drawTerminal(p, r, ts, focused, d.terminalAppearance())
}

func drawTerminal(p *ui.Painter, r ui.Rect, ts *termState, focused bool, appearance terminalAppearance) {
	imagesChanged := false
	if ts.emu != nil {
		imagesChanged = ts.emu.PumpImages()
		if imagesChanged || ts.emu.PendingImages() || ts.emu.HasAnimations() {
			p.AnimationFrameRate(30)
		}
	}
	bg := appearance.bg
	fg := appearance.fg
	if ts.emu != nil && (!ts.defaultsSet || ts.defaultFG != appearance.fg || ts.defaultBG != appearance.bg || ts.defaultCursor != appearance.cursor) {
		ts.emu.SetDefaultColors(uiColorRGBA(appearance.fg), uiColorRGBA(appearance.bg), uiColorRGBA(appearance.cursor))
		ts.defaultsSet, ts.defaultFG, ts.defaultBG, ts.defaultCursor = true, appearance.fg, appearance.bg, appearance.cursor
	}
	if ts.emu != nil && ts.emu.ReverseVideo() {
		bg, fg = fg, bg
	}
	cursor := appearance.cursor
	selBg := appearance.selection
	p.Fill(r, bg, 0)

	ts.reportFocus(focused)

	inner := ui.Rect{X: r.X + appearance.padding, Y: r.Y + appearance.padding, W: r.W - appearance.padding*2, H: r.H - appearance.padding*2}
	if inner.W < 2 || inner.H < 2 {
		inner = r
	}
	probe := p.ShapeText("M", s.Of(s.Font(appearance.font), s.FontSize(appearance.size)), 0)
	cellW, probeH := probe.Width, probe.Height
	if cellW < 1 {
		cellW = 8
	}
	lineHeight := appearance.lineHeight
	if lineHeight < 1 {
		lineHeight = 1.22
	}
	cellH := probeH * lineHeight
	if cellH < 1 {
		cellH = 18
	}
	cols := int(inner.W / cellW)
	rows := int(inner.H / cellH)
	if cols < 1 {
		cols = 1
	}
	if rows < 1 {
		rows = 1
	}
	ts.emu.SetCellPixels(int(cellW), int(cellH))
	if cols != ts.emu.Width() || rows != ts.emu.Height() {
		ts.resizeEmulator(cols, rows)
	}
	ts.requestSize(cols, rows)
	history := ts.syncScrollback()
	if ts.search.active && ts.search.lastLen != history+rows {
		ts.rebuildSearch()
	}
	// Anchor the grid to the left edge. Centering the sub-cell remainder
	// moved every glyph by a pixel or two whenever a docked panel changed the
	// column count; the terminal then looked like it was being squeezed from
	// the left even though its box had not moved. Left-aligned cells are also
	// what Terminal.app, iTerm2 and Motty do.
	offX := inner.X
	offY := inner.Y + (inner.H-float32(rows)*cellH)/2
	ts.geom = termGeom{
		cellW: cellW, cellH: cellH,
		offX: offX, offY: offY,
		localX: offX - r.X, localY: offY - r.Y,
		cols: cols, rows: rows, history: history, scroll: ts.scroll,
	}
	if ts.geom.offX < inner.X {
		ts.geom.offX = inner.X
		ts.geom.localX = inner.X - r.X
	}
	if ts.geom.offY < inner.Y {
		ts.geom.offY = inner.Y
		ts.geom.localY = inner.Y - r.Y
	}
	ts.caret = ui.Rect{
		X: ts.geom.localX,
		Y: ts.geom.localY + float32(rows-1)*cellH,
		W: cellW,
		H: cellH,
	}
	top := history - ts.scroll
	scale := p.Scale()
	if scale <= 0 {
		scale = 1
	}
	fontPx := appearance.size * scale
	probePx := probeH * scale
	cellWPx := cellW * scale
	cellHPx := cellH * scale
	rowPixW := int(float32(cols)*cellWPx + 0.5)
	rowPixH := int(cellHPx + 0.5)
	if rowPixW < 1 {
		rowPixW = 1
	}
	if rowPixH < 1 {
		rowPixH = 1
	}
	geometryChanged := !ts.frameValid || ts.frameScale != scale || ts.frameRowPixW != rowPixW ||
		ts.frameRowPixH != rowPixH || len(ts.frameRows) != rows
	if geometryChanged {
		ts.frameRows = make([]*ui.Canvas, rows)
	}
	selChanged := ts.sel.active != ts.frameSelection.active ||
		ts.sel.dragging != ts.frameSelection.dragging ||
		ts.sel.block != ts.frameSelection.block ||
		ts.sel.anchor != ts.frameSelection.anchor ||
		ts.sel.focus != ts.frameSelection.focus
	searchKey := ""
	if ts.search.active {
		searchKey = ts.search.query + "\x00" + strconv.Itoa(ts.search.index) + "\x00" +
			strconv.Itoa(ts.search.selectedID) + "\x00" + strconv.Itoa(len(ts.search.matches))
		if ts.search.regex {
			searchKey += "\x00re"
		}
		if ts.search.caseSensitive {
			searchKey += "\x00cs"
		}
	}
	searchChanged := ts.search.active != ts.frameSearch || searchKey != ts.frameSearchKey
	// A long gap between frames means the window was hidden or occluded. The
	// GPU may have dropped the canvases' textures in that time, so repaint the
	// rows once even if the terminal content itself did not change.
	staleFrame := !ts.frameDrawnAt.IsZero() && time.Since(ts.frameDrawnAt) > 3*time.Second
	mustFull := geometryChanged || ts.emu.IsAltScreen() != ts.frameAlt || selChanged || searchChanged ||
		appearance != ts.frameAppearance || ts.emu.ReverseVideo() != ts.frameReverse || imagesChanged ||
		ts.frameForceDirty || staleFrame
	// A wheel or scrollbar move only shifts the visible window over the
	// scrollback. The row canvases already hold their absolute buffer lines,
	// so move the pointers with the window and repaint only the rows that
	// enter at the edges. Repainting every visible row on each wheel event
	// made momentum scrolling crawl on Retina displays.
	scrollShift, scrollFull := 0, false
	if !mustFull && ts.scroll != ts.frameScroll {
		shift := (history - ts.scroll) - (ts.frameHistory - ts.frameScroll)
		if shift > -rows && shift < rows {
			scrollShift = shift
			rotateTerminalRows(ts.frameRows, shift)
		} else {
			scrollFull = true
		}
	}
	dirtyAll := mustFull || scrollFull
	if len(ts.frameDirty) != rows {
		ts.frameDirty = make([]bool, rows)
	}
	dirtyRows := ts.frameDirty
	for i := range dirtyRows {
		dirtyRows[i] = false
	}
	if scrollShift > 0 {
		for i := rows - scrollShift; i < rows; i++ {
			dirtyRows[i] = true
		}
	} else if scrollShift < 0 {
		for i := 0; i < -scrollShift; i++ {
			dirtyRows[i] = true
		}
	}
	anyDirty := dirtyAll || scrollShift != 0
	if dirtyAll {
		for i := range dirtyRows {
			dirtyRows[i] = true
		}
	} else {
		for _, d := range ts.emu.DiffMain(ts.frameSnapshot) {
			if d.Row >= 0 && d.Row < rows {
				dirtyRows[d.Row] = true
				anyDirty = true
			}
		}
	}
	for y := 0; y < rows; y++ {
		cv := ts.frameRows[y]
		if cv == nil {
			cv = ui.NewCanvas(rowPixW, rowPixH)
			ts.frameRows[y] = cv
			dirtyRows[y] = true
		}
		if !dirtyRows[y] {
			continue
		}
		anyDirty = true
		line := top + y
		cv.Draw(p, func(cp *ui.Painter) {
			paintTerminalRow(cp, ts, appearance, line, history, cols, cellWPx, cellHPx, fontPx, probePx, fg, bg, selBg)
		})
	}
	for y, cv := range ts.frameRows {
		if cv == nil {
			continue
		}
		p.ImageRegion(cv.Bitmap(),
			ui.Rect{W: float32(rowPixW), H: float32(rowPixH)},
			ui.Rect{X: ts.geom.offX, Y: ts.geom.offY + float32(y)*cellH, W: float32(cols) * cellW, H: cellH},
			ui.ImageOptions{})
	}
	ts.frameValid = true
	ts.frameForceDirty = false
	ts.frameDrawnAt = time.Now()
	ts.frameLastUsed = ts.frameDrawnAt
	ts.frameScale = scale
	ts.frameRowPixW = rowPixW
	ts.frameRowPixH = rowPixH
	if anyDirty {
		ts.frameSnapshot = ts.emu.SnapshotActive()
	}
	ts.frameScroll = ts.scroll
	ts.frameHistory = history
	ts.frameAlt = ts.emu.IsAltScreen()
	ts.frameSelection = ts.sel
	ts.frameSearch = ts.search.active
	ts.frameSearchKey = searchKey
	ts.frameAppearance = appearance
	ts.frameReverse = ts.emu.ReverseVideo()

	type imageDraw struct {
		img   *term.Image
		place term.ImagePlacement
		rect  ui.Rect
	}
	var imageDraws []imageDraw
	for _, place := range ts.emu.Placements() {
		img := ts.emu.Image(place.ImageID)
		if img == nil || img.Source == nil {
			continue
		}
		line, ok := ts.emu.ImageRow(place.LineID)
		if !ok {
			continue
		}
		y := line - top
		if y+place.HeightCells <= 0 || y >= rows {
			continue
		}
		cols := place.WidthCells
		if cols < 1 {
			cols = img.Cols
		}
		rowsN := place.HeightCells
		if rowsN < 1 {
			rowsN = img.Rows
		}
		imageDraws = append(imageDraws, imageDraw{img: img, place: place, rect: ui.Rect{
			X: ts.geom.offX + float32(place.Column)*cellW,
			Y: ts.geom.offY + float32(y)*cellH,
			W: float32(cols) * cellW,
			H: float32(rowsN) * cellH,
		}})
	}

	for _, draw := range imageDraws {
		bmp := ts.bitmapFor(draw.img.ID)
		if bmp == nil {
			continue
		}
		src := draw.place.Source
		if src.Dx() <= 0 || src.Dy() <= 0 {
			src = image.Rect(0, 0, draw.img.Width, draw.img.Height)
		}
		srcRect := ui.Rect{X: float32(src.Min.X), Y: float32(src.Min.Y), W: float32(src.Dx()), H: float32(src.Dy())}
		p.ImageRegion(bmp, srcRect, draw.rect, ui.ImageOptions{})
	}

	// Kitty Unicode placeholders: the image is not a physical placement; each
	// U+10EEEE cell names an image id (foreground colour) and a row/column
	// (combining diacritics). Draw the corresponding slice under the cell.
	type placeholderState struct {
		valid    bool
		fg       color.Color
		row, col int
		msb      int
	}
	sameColor := func(a, b color.Color) bool {
		if a == nil || b == nil {
			return a == nil && b == nil
		}
		ar, ag, ab, aa := a.RGBA()
		br, bg, bb, ba := b.RGBA()
		return ar == br && ag == bg && ab == bb && aa == ba
	}
	for y := 0; y < rows; y++ {
		prev := placeholderState{}
		for x := 0; x < cols; {
			cell := termCellAt(ts.emu, history, top+y, x)
			w := 1
			if cell != nil && cell.Width > 1 {
				w = cell.Width
			}
			if cell == nil || !term.IsPlaceholder(cell.Content) {
				prev = placeholderState{}
				x += w
				continue
			}
			row, col, msb, ok := term.PlaceholderCell(cell.Content)
			if !ok {
				x += w
				continue
			}
			id, ok := ts.emu.ImageIDForPlaceholder(cell.Style.Fg)
			if !ok || id == 0 {
				x += w
				continue
			}
			same := prev.valid && sameColor(prev.fg, cell.Style.Fg)
			if row < 0 {
				if same {
					row = prev.row
				} else {
					row = 0
				}
			}
			if col < 0 {
				if same && prev.col >= 0 {
					col = prev.col + 1
				} else {
					col = 0
				}
			}
			if msb < 0 {
				if same {
					msb = prev.msb
				} else {
					msb = 0
				}
			}
			prev = placeholderState{valid: true, fg: cell.Style.Fg, row: row, col: col, msb: msb}
			if row < 0 || col < 0 {
				x += w
				continue
			}
			full := id | uint32(msb)<<24
			img := ts.emu.ImageByProtocol(full)
			if img == nil || img.Source == nil {
				x += w
				continue
			}
			v := ts.emu.VirtualPlacementFor(full, 0)
			if v == nil || v.Columns <= 0 || v.Rows <= 0 || row >= v.Rows || col >= v.Columns {
				x += w
				continue
			}
			bmp := ts.bitmapFor(img.ID)
			if bmp == nil {
				x += w
				continue
			}
			sw := float32(img.Width) / float32(v.Columns)
			sh := float32(img.Height) / float32(v.Rows)
			src := ui.Rect{X: float32(col) * sw, Y: float32(row) * sh, W: sw, H: sh}
			dst := ui.Rect{
				X: ts.geom.offX + float32(x)*cellW,
				Y: ts.geom.offY + float32(y)*cellH,
				W: float32(w) * cellW,
				H: cellH,
			}
			p.ImageRegion(bmp, src, dst, ui.ImageOptions{})
			x += w
		}
	}

	if ts.scroll == 0 && !ts.emu.CursorHidden() {
		pos := ts.emu.CursorPosition()
		if pos.X >= 0 && pos.X < cols && pos.Y >= 0 && pos.Y < rows {
			rect := ui.Rect{
				X: ts.geom.offX + float32(pos.X)*cellW,
				Y: ts.geom.offY + float32(pos.Y)*cellH,
				W: cellW,
				H: cellH,
			}
			ts.caret = ui.Rect{
				X: rect.X - r.X, Y: rect.Y - r.Y,
				W: cellW, H: cellH,
			}
			a := float32(0.55)
			if focused {
				a = 0.8
			}
			cursorStyle := appearance.cursorStyle
			style := ts.emu.CursorStyle()
			blink := style == 1 || style == 3 || style == 5
			switch style {
			case 1, 2:
				cursorStyle = "block"
			case 3, 4:
				cursorStyle = "underline"
			case 5, 6:
				cursorStyle = "bar"
			}
			show := true
			if blink {
				p.AnimationFrameRate(2)
				show = p.Now().UnixMilli()/500%2 != 0
			}
			if show {
				switch cursorStyle {
				case "bar":
					w := cellW * 0.14
					if w < 2 {
						w = 2
					}
					p.Fill(ui.Rect{X: rect.X, Y: rect.Y, W: w, H: rect.H}, cursor.Alpha(a), 0)
				case "underline":
					h := cellH * 0.12
					if h < 2 {
						h = 2
					}
					p.Fill(ui.Rect{X: rect.X, Y: rect.Y + rect.H - h, W: rect.W, H: h}, cursor.Alpha(a), 0)
				default:
					p.Fill(rect, cursor.Alpha(a), 0)
				}
			}
		}
	}

	// Scroll indicator.
	if ts.scroll > 0 {
		labelText := L("回看 ") + itoa(ts.scroll) + L(" 行")
		label := ui.Span{Text: labelText, Style: s.Of(s.Font(appearance.font), s.FontSize(10), s.TextColor(fg))}
		layout := p.ShapeText(labelText, label.Style, 0)
		w, h := layout.Width, layout.Height
		x := inner.X + inner.W - w - 10
		y := inner.Y + 8
		p.Fill(ui.Rect{X: x - 6, Y: y - 3, W: w + 12, H: h + 6}, fg.Alpha(0.14), 4)
		p.RichText(x, y, 0, label)
	}

	// Overlay scrollbar for the main screen's history. The alternate screen
	// has no saved lines, so it gets none.
	ts.barTrack = ui.Rect{}
	if !ts.emu.IsAltScreen() && history > 0 {
		track := ui.Rect{X: inner.X + inner.W - 5, Y: inner.Y, W: 5, H: inner.H}
		ts.barTrack = ui.Rect{X: track.X - r.X, Y: track.Y - r.Y, W: track.W, H: track.H}
		p.Fill(track, fg.Alpha(0.06), 2)
		total := history + rows
		for _, mark := range ts.prompts {
			if mark.line < 0 || mark.line >= total {
				continue
			}
			y := track.Y + track.H*float32(mark.line)/float32(total)
			p.Fill(ui.Rect{X: track.X, Y: y, W: track.W, H: 1}, fg.Alpha(0.20), 0)
		}
		thumb := scrollbarThumb(track, history, ts.scroll, rows)
		col := fg.Alpha(0.30)
		if ts.barDrag {
			col = appearance.cursor.Alpha(0.65)
		}
		p.Fill(thumb, col, 2)
	}
}

// reportFocus sends DECSET 1004 focus notifications when the terminal's
// keyboard focus changes. The UI has no window-level focus event, so this
// fires on tab and pane focus changes.
func (ts *termState) reportFocus(focused bool) {
	if ts.focusKnown && focused == ts.lastFocus {
		return
	}
	ts.focusKnown = true
	ts.lastFocus = focused
	if ts.modes.Focus && ts.shellWriter() != nil {
		seq := []byte("\x1b[O")
		if focused {
			seq = []byte("\x1b[I")
		}
		_ = ts.pushInput(seq)
	}
}

// scrollbarThumb places the thumb so the top of the track is the oldest
// history and the bottom is the live screen.
func scrollbarThumb(track ui.Rect, history, scroll, rows int) ui.Rect {
	total := history + rows
	if total <= 0 {
		return track
	}
	h := track.H * float32(rows) / float32(total)
	minH := float32(18)
	if h < minH {
		h = minH
	}
	if h > track.H {
		h = track.H
	}
	frac := float32(1)
	if history > 0 {
		frac = float32(history-scroll) / float32(history)
	}
	if frac < 0 {
		frac = 0
	}
	if frac > 1 {
		frac = 1
	}
	return ui.Rect{X: track.X, Y: track.Y + (track.H-h)*frac, W: track.W, H: h}
}

// scrollbarPress starts dragging when a click lands on the scrollbar or its
// generous hit margin.
func (ts *termState) scrollbarPress(x, y float32) bool {
	t := ts.barTrack
	if t.W <= 0 || ts.emu == nil || ts.emu.IsAltScreen() {
		return false
	}
	if x < t.X-6 || x > t.X+t.W+6 || y < t.Y || y > t.Y+t.H {
		return false
	}
	ts.barDrag = true
	ts.scrollFromBar(y)
	return true
}

func (ts *termState) scrollFromBar(y float32) {
	t := ts.barTrack
	hist := ts.screenHistory()
	if t.H <= 0 || hist <= 0 {
		return
	}
	thumb := scrollbarThumb(t, hist, ts.scroll, ts.emu.Height())
	rel := y - t.Y - thumb.H/2
	max := t.H - thumb.H
	frac := float32(1)
	if max > 0 {
		frac = rel / max
	}
	if frac < 0 {
		frac = 0
	}
	if frac > 1 {
		frac = 1
	}
	ts.scroll = int(float32(hist)*(1-frac) + 0.5)
	if ts.scroll < 0 {
		ts.scroll = 0
	}
	if ts.scroll > hist {
		ts.scroll = hist
	}
}
