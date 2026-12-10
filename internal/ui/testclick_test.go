package ui

import "github.com/egoist/mygo/ui"

// clickT clicks a labelled element.
func clickT(_ *desk, tt *ui.Tester, label string) error {
	return tt.Click(label)
}

// frameT rebuilds the view before a frame, as a real window's frame loop
// does after input or state changed outside it; the headless tester has no
// frame loop of its own.
func frameT(d *desk, tt *ui.Tester) {
	d.bumpView()
	tt.Frame()
}
