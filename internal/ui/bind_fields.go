package ui

import "github.com/egoist/mygo/ui"

// MyGo 1.0 drives widgets with signals, while Fletra keeps its state in plain
// struct fields, one window rebuilding as they change. These helpers make a
// signal over such a field: the widget follows and sets the signal, and the
// watch writes every change back into the field, so the code that reads the
// field, the tests included, still sees what the user typed.
func bindStr(p *string) *ui.Signal[string] {
	s := ui.NewSignal(*p)
	ui.Watch(func() string { return s.Get() }, func(v, _ string) { *p = v })
	return s
}

func bindBool(p *bool) *ui.Signal[bool] {
	s := ui.NewSignal(*p)
	ui.Watch(func() bool { return s.Get() }, func(v, _ bool) { *p = v })
	return s
}

func bindInt(p *int) *ui.Signal[int] {
	s := ui.NewSignal(*p)
	ui.Watch(func() int { return s.Get() }, func(v, _ int) { *p = v })
	return s
}

func bindF32(p *float32) *ui.Signal[float32] {
	s := ui.NewSignal(*p)
	ui.Watch(func() float32 { return s.Get() }, func(v, _ float32) { *p = v })
	return s
}

func bindF64(p *float64) *ui.Signal[float64] {
	s := ui.NewSignal(*p)
	ui.Watch(func() float64 { return s.Get() }, func(v, _ float64) { *p = v })
	return s
}

// selectValue is a Select over labels whose choice the app maps to its own
// state. MyGo 1.0 runs a view once, so the mapping has to happen in OnChange;
// a bare block after the call would only ever see the value the form opened
// with.
func selectValue(initial string, options []string, apply func(string)) ui.Element {
	s := ui.NewSignal(initial)
	return ui.Select(s, options).OnChange(func() { apply(s.Get()) })
}

// checkValue is a Checkbox whose value is not a plain field, for the same
// reason: OnChange is where the user's toggle reaches app state.
func checkValue(initial bool, label string, apply func(bool)) ui.Element {
	s := ui.NewSignal(initial)
	return ui.Checkbox(s, label).OnChange(func() { apply(s.Get()) })
}
