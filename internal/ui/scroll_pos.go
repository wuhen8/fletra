package ui

// scrollPos is the scroll offset a page resets when it opens another flow or
// task. MyGo 1.0 keeps the offset in the scroll container; the page only
// needs the value it resets to.
type scrollPos struct {
	Y float32
}
