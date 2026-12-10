package ui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

// idSet is a set of host IDs: the sidebar's multi selection. It replaces the
// old ui.Selection, which MyGo 1.0 folds into ui.Set[K].
type idSet struct {
	m map[string]struct{}
}

func (set *idSet) All() map[string]struct{} {
	if set.m == nil {
		set.m = map[string]struct{}{}
	}
	return set.m
}

func (set *idSet) Has(id string) bool {
	_, ok := set.m[id]
	return ok
}

func (set *idSet) Add(id string) {
	if set.m == nil {
		set.m = map[string]struct{}{}
	}
	set.m[id] = struct{}{}
}

func (set *idSet) Remove(id string) {
	delete(set.m, id)
}

func (set *idSet) Toggle(id string) {
	if set.Has(id) {
		set.Remove(id)
		return
	}
	set.Add(id)
}

func (set *idSet) Clear() {
	clear(set.m)
}

func (set *idSet) Len() int {
	return len(set.m)
}

// listState is the configuration of one list or table: how its rows are keyed
// and labelled, which one is chosen, and what a click, a double click and a
// right click do. MyGo 1.0 keeps this in the collection element itself, which
// takes the items and builds the rows; the app rebuilds its whole view on
// every change, so it keeps the configuration here and hands it to listView
// and tableView, which build a plain scrolling stack of rows.
type listState struct {
	Key        func(i int) any
	Label      func(i int) string
	Selected   *int
	RowHeight  float32
	RoundRows  bool
	KeepAccent bool
	FollowEnd  bool
	DragRows   func(rows []int) any
	CellMenu   func(m *ui.Menu, row, col int)
	// OnActivate runs on a double click or Enter, as the collection's
	// OnActivate did.
	OnActivate func(row int)
}

// CellSelected reports whether the cell at row is in the chosen row: MyGo 1.0
// tables choose rows, not cells, and every table in the app is one of those.
func (st *listState) CellSelected(row, col int) bool {
	return st.Selected != nil && *st.Selected == row
}

func (st *listState) choose(i int) {
	if st.Selected != nil {
		*st.Selected = i
	}
}

func (st *listState) activate(i int) {
	if st.OnActivate != nil {
		st.OnActivate(i)
	}
}

func (st *listState) height() float32 {
	if st.RowHeight > 0 {
		return st.RowHeight
	}
	return 40
}

// listRowHandlers attaches the interactions every list row shares: a click
// chooses it, a double click or Enter activates it, and a right click opens
// the row's menu.
func listRowHandlers(el ui.Element, st *listState, i int) ui.Element {
	el = el.OnClick(func() { st.choose(i) }).
		OnPointer(func(ev ui.PointerEvent) {
			if ev.Kind == ui.PointerPress && ev.Clicks >= 2 {
				st.activate(i)
			}
		})
	if st.OnActivate != nil {
		el = el.Focusable().OnKey(func(ev ui.KeyEvent) bool {
			if ev.Key == ui.KeyEnter {
				st.activate(i)
				return true
			}
			return false
		})
	}
	return el
}

// listView builds a scrolling list of n rows, each made by row. It replaces
// ui.List bound to a *ListState before MyGo 1.0.
func listView(d *desk, key string, st *listState, n int, row func(i int)) ui.Element {
	sv := ui.ScrollView().TrackScroll(d.scrollState(key)).Style(s.Grow(1)).Children(func() {
		ui.Column().Style(s.Width(s.Fill), s.Gap(0)).Children(func() {
			for i := 0; i < n; i++ {
				i := i
				el := ui.Box().Style(s.Width(s.Fill)).Children(func() { row(i) })
				listRowHandlers(el, st, i)
			}
		})
	})
	return sv
}

// tableView builds a table of n rows over cols: a header line and one row of
// cells per item, made by cell(row, col). It replaces ui.Table bound to a
// *ListState before MyGo 1.0.
func tableView(d *desk, key string, st *listState, cols []ui.TableColumn, n int, cell func(row, col int)) ui.Element {
	rowH := st.height()
	cellStyle := func(col int) []s.Attr {
		c := cols[col]
		attrs := []s.Attr{s.Height(rowH), s.Padding(0, 8), s.Align(s.Center)}
		if c.Width > 0 {
			attrs = append(attrs, s.Width(c.Width))
		} else {
			attrs = append(attrs, s.Grow(1))
		}
		return attrs
	}
	return ui.Column().Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
		// Header.
		ui.Row().Style(s.Width(s.Fill), s.Height(30), s.Padding(0, 8), s.Gap(0), s.Align(s.Center)).
			Children(func() {
				for _, c := range cols {
					attrs := []s.Attr{s.FontSize(11), s.TextColor(s.Palette.TextMuted)}
					if c.Width > 0 {
						attrs = append(attrs, s.Width(c.Width))
					} else {
						attrs = append(attrs, s.Grow(1))
					}
					ui.Text(c.Title).Style(attrs...)
				}
			})
		ui.Box().Style(s.Width(s.Fill), s.Height(1), s.Background(s.Palette.Border))
		ui.ScrollView().TrackScroll(d.scrollState(key)).Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
			ui.Column().Style(s.Width(s.Fill), s.Gap(0)).Children(func() {
				for r := 0; r < n; r++ {
					r := r
					chosen := st.Selected != nil && *st.Selected == r
					rowStyle := []s.Attr{s.Width(s.Fill), s.Height(rowH), s.Gap(0), s.Align(s.Center)}
					if chosen {
						rowStyle = append(rowStyle, s.Background(s.Palette.Accent.Alpha(0.18)))
					}
					row := ui.Row().Style(rowStyle...).Children(func() {
						for ci := range cols {
							ci := ci
							c := ui.Box().Style(cellStyle(ci)...).Children(func() {
								cell(r, ci)
							})
							if st.CellMenu != nil {
								c = c.ContextMenu(func(m *ui.Menu) { st.CellMenu(m, r, ci) })
							}
						}
					})
					row = listRowHandlers(row, st, r)
					if st.RoundRows {
						row = row.Style(s.Radius(6))
					}
				}
			})
		})
	})
}
