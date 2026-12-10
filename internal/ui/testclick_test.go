package ui

import "github.com/egoist/mygo/ui"

// clickT clicks a labelled element.
func clickT(_ *desk, tt *ui.Tester, label string) error {
	return tt.Click(label)
}
