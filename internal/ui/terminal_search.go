package ui

import (
	"fmt"
	"regexp"
	"strings"
	"unicode/utf8"

	"github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

type termSearchState struct {
	active        bool
	regex         bool
	caseSensitive bool
	query         string
	focus         bool
	matches       []termMatch
	byLine        map[int][]termMatch
	index         int
	selectedID    int
	nextID        int
	lastLen       int
}

type termMatch struct {
	line     int
	startCol int
	endCol   int
	id       int
}

func asciiLower(s string) string {
	b := []byte(s)
	for i, c := range b {
		if c >= 'A' && c <= 'Z' {
			b[i] = c + ('a' - 'A')
		}
	}
	return string(b)
}

// termLineParts returns a terminal line's text and the screen column of each
// rune, for search highlighting and URLs.
func termLineParts(ts *termState, line int) (string, []int) {
	if ts == nil || ts.emu == nil {
		return "", nil
	}
	var text strings.Builder
	var cols []int
	width := ts.emu.Width()
	history := ts.screenHistory()
	for x := 0; x < width; {
		cell := termCellAt(ts.emu, history, line, x)
		w := 1
		content := " "
		if cell != nil {
			if cell.Width > 1 {
				w = cell.Width
			}
			if cell.Content != "" {
				content = cell.Content
			}
		}
		for _, r := range content {
			text.WriteRune(r)
			cols = append(cols, x)
		}
		x += w
	}
	// Keep trailing spaces out of highlight ranges for readability; the
	// columns remain valid for every rune that is left.
	out := strings.TrimRight(text.String(), " ")
	if n := utf8.RuneCountInString(out); n < len(cols) {
		cols = cols[:n]
	}
	return out, cols
}

func termLineWrapped(ts *termState, line int) bool {
	if ts == nil || ts.emu == nil {
		return false
	}
	if h := ts.screenHistory(); line < h {
		return ts.emu.ScrollbackWrapped(line)
	}
	return ts.emu.LineWrapped(line - ts.screenHistory())
}

// termLogicalLine joins the physical rows of one soft-wrapped line and returns
// the screen position of every rune, so a match can span the wrap.
func termLogicalLine(ts *termState, line int) (string, []termPos) {
	var text strings.Builder
	var pos []termPos
	for row := line; ; row++ {
		part, cols := termLineParts(ts, row)
		for i, r := range []rune(part) {
			text.WriteRune(r)
			x := 0
			if i < len(cols) {
				x = cols[i]
			}
			pos = append(pos, termPos{line: row, x: x})
		}
		if !termLineWrapped(ts, row) {
			break
		}
	}
	return text.String(), pos
}

func segmentsForMatch(id, start, end int, pos []termPos) []termMatch {
	if start < 0 || end <= start || start >= len(pos) || end > len(pos) {
		return nil
	}
	var out []termMatch
	segStart := start
	for i := start + 1; i <= end; i++ {
		if i == end || pos[i].line != pos[segStart].line {
			out = append(out, termMatch{line: pos[segStart].line, startCol: pos[segStart].x, endCol: pos[i-1].x + 1, id: id})
			segStart = i
		}
	}
	return out
}

func (ts *termState) rebuildSearch() {
	ts.search.matches = nil
	ts.search.byLine = map[int][]termMatch{}
	ts.search.index = 0
	ts.search.selectedID = 0
	if ts == nil || ts.emu == nil || ts.search.query == "" {
		return
	}
	var matcher *regexp.Regexp
	if ts.search.regex {
		pat := ts.search.query
		if !ts.search.caseSensitive {
			pat = "(?i)" + pat
		}
		re, err := regexp.Compile(pat)
		if err != nil {
			ts.search.lastLen = ts.screenHistory() + ts.emu.Height()
			return
		}
		matcher = re
	}
	query := []rune(ts.search.query)
	if !ts.search.caseSensitive {
		query = []rune(asciiLower(ts.search.query))
	}
	history := ts.screenHistory()
	rows := ts.emu.Height()
	for line := 0; line < history+rows && len(ts.search.matches) < 2000; line++ {
		if line > 0 && termLineWrapped(ts, line-1) {
			continue
		}
		text, pos := termLogicalLine(ts, line)
		if text == "" || len(pos) == 0 {
			continue
		}
		add := func(start, end int) {
			ts.search.nextID++
			segs := segmentsForMatch(ts.search.nextID, start, end, pos)
			if len(segs) == 0 {
				return
			}
			ts.search.matches = append(ts.search.matches, segs[0])
			for _, seg := range segs {
				ts.search.byLine[seg.line] = append(ts.search.byLine[seg.line], seg)
			}
		}
		if matcher != nil {
			for _, loc := range matcher.FindAllStringIndex(text, -1) {
				if loc[0] == loc[1] {
					continue
				}
				start := utf8.RuneCountInString(text[:loc[0]])
				end := utf8.RuneCountInString(text[:loc[1]])
				add(start, end)
				if len(ts.search.matches) >= 2000 {
					break
				}
			}
			continue
		}
		if len(query) == 0 {
			continue
		}
		hay := []rune(text)
		if !ts.search.caseSensitive {
			hay = []rune(asciiLower(text))
		}
		for start := 0; start+len(query) <= len(hay); start++ {
			matched := true
			for i := range query {
				if hay[start+i] != query[i] {
					matched = false
					break
				}
			}
			if !matched {
				continue
			}
			add(start, start+len(query))
			start += len(query) - 1
		}
	}
	ts.search.lastLen = history + rows
	if len(ts.search.matches) > 0 {
		ts.selectSearch(len(ts.search.matches)-1, true)
	}
}

func (ts *termState) selectSearch(index int, jump bool) {
	if len(ts.search.matches) == 0 {
		ts.search.index = 0
		ts.search.selectedID = 0
		return
	}
	if index < 0 {
		index = 0
	}
	if index >= len(ts.search.matches) {
		index = len(ts.search.matches) - 1
	}
	ts.search.index = index
	ts.search.selectedID = ts.search.matches[index].id
	if !jump {
		return
	}
	history := ts.screenHistory()
	rows := ts.emu.Height()
	line := ts.search.matches[ts.search.index].line
	scroll := history - line - rows/2
	if scroll < 0 {
		scroll = 0
	}
	if scroll > history {
		scroll = history
	}
	ts.scroll = scroll
	ts.lastHistory = history
}

func (ts *termState) searchStep(back bool) {
	if len(ts.search.matches) == 0 {
		ts.rebuildSearch()
		if len(ts.search.matches) == 0 {
			return
		}
	}
	next := ts.search.index - 1
	if back {
		next = ts.search.index + 1
	}
	if next < 0 {
		next = len(ts.search.matches) - 1
	}
	if next >= len(ts.search.matches) {
		next = 0
	}
	ts.selectSearch(next, true)
}

func (ts *termState) searchAt(line, x int) (bool, bool) {
	if !ts.search.active || len(ts.search.byLine) == 0 {
		return false, false
	}
	for _, m := range ts.search.byLine[line] {
		if x >= m.startCol && x < m.endCol {
			return true, m.id == ts.search.selectedID
		}
	}
	return false, false
}

func (d *desk) openTermSearch(ts *termState) {
	if ts == nil {
		return
	}
	ts.search.active = true
	ts.search.focus = true
	ts.scroll = 0
	ts.lastHistory = ts.screenHistory()
	if ts.search.query != "" {
		ts.rebuildSearch()
	}
}

func (d *desk) closeTermSearch(ts *termState) {
	ts.search.active = false
	ts.search.focus = false
	ts.search.matches = nil
	ts.search.byLine = nil
	ts.search.index = 0
	ts.search.selectedID = 0
	ts.wantFocus = true
}

func (d *desk) termSearchBar(ts *termState) {
	if ts == nil || !ts.search.active {
		return
	}

	ui.Row().Style(style.Gap(6), style.Align(style.Center), style.Padding(5, 8), style.Radius(10), style.Background(style.Palette.
		Surface), style.BorderWidth(1), style.BorderColor(style.Palette.
		Border)).Children(func() {
		ui.Icon(iconSearch).Style(style.Width(14), style.Height(14), style.TextColor(style.Palette.TextMuted))
		// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep ts.search.query in a *ui.Signal and pass it
		input := ui.TextInput(bindStr(&ts.search.query))
		d.trackTextFocus(input.Element)
		input.Placeholder(L("在终端中搜索…")).Style(style.Height(28), style.Grow(1), style.Font("monospace"), style.FontSize(11)).Label(L("终端搜索"))
		input.OnChange(func() {
			ts.rebuildSearch()
		})
		input.OnTextKey(func(k ui.TextKey) bool {
			switch k.Key {
			case ui.KeyEnter:
				ts.searchStep(false)
				return true
			case ui.KeyEscape:
				d.closeTermSearch(ts)
				return true
			}
			return false
		})
		if ts.search.focus {
			input.AutoFocus()
			ts.search.focus = false
		}
		count := 0
		selected := 0
		toggleSearch := func(label, tip string, on *bool) {
			col := style.Palette.TextMuted
			bg := style.Palette.Accent.Alpha(0)
			if *on {
				col = style.Palette.Accent
				bg = style.Palette.Accent.Alpha(0.12)
			}
			// TODO(mygo 1.0): this handler changes *on, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
			// TODO(mygo 1.0): .Background(bg) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Button(label).Tooltip(tip).Style(style.Font("monospace"), style.FontSize(10), style.Height(24), style.Padding(0, 6), style.Radius(6), style.Background(bg), style.BorderWidth(1), style.BorderColor(style.Palette.
				Border), style.TextColor(col)).OnClick(func() {
				*on = !*on
				ts.rebuildSearch()
			})
		}
		toggleSearch(".*", L("正则表达式"), &ts.search.regex)
		toggleSearch("Aa", L("区分大小写"), &ts.search.caseSensitive)
		if ts.search.query != "" {
			count = len(ts.search.matches)
			if count > 0 {
				selected = ts.search.index + 1
			}
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if ts.search.query != "" {
			status := fmt.Sprintf("%d / %d", selected, count)
			if count == 0 {
				status = L("无匹配")
			}
			ui.Text(status).Style(style.FontSize(10), style.TextColor(style.Palette.TextMuted), style.Width(72))
		}
		ui.Button(L("上一个")).OnClick(func() {
			ts.searchStep(true)
		})
		ui.Button(L("下一个")).OnClick(func() {
			ts.searchStep(false)
		})
		iconButton(iconX, L("关闭搜索")).OnClick(func() {
			d.closeTermSearch(ts)
		})
	})
}
