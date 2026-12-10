package ui

import "github.com/egoist/mygo/ui"

// scrollPos is the scroll offset a page resets when it opens another flow or
// task. MyGo 1.0 keeps the offset in the scroll container; the page only
// needs the value it resets to.
type scrollPos struct {
	Y float32
}

// scrollState keeps where a long-lived scroll container was, keyed by the
// place it belongs to: the view is built again as input arrives, so a state
// kept in the element would start at the top each time.
func (d *desk) scrollState(key string) *ui.ScrollState {
	if d.scrollStates == nil {
		d.scrollStates = map[string]*ui.ScrollState{}
	}
	if st := d.scrollStates[key]; st != nil {
		return st
	}
	st := ui.NewScrollState()
	d.scrollStates[key] = st
	return st
}

// scrollPane is a scroll view that remembers its place across rebuilds.
func (d *desk) scrollPane(key string) ui.Element {
	return ui.ScrollView().TrackScroll(d.scrollState(key))
}
