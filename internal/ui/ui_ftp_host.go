package ui

import (
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	// ftpHostView is a file-only workspace. FTP has no terminal or remote shell,
	// so the regular terminal card would only show a permanent empty pane. The
	// host identity and edit entry live in the tab strip and the sidebar context
	// menu; duplicating them here would only cost vertical space.
)

func (d *desk) ftpHostView(h HostSummary) {
	ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Height(s.Fill), s.Padding(12, 16, 18, 16)).Children(func() {
		d.filesTab(h)
	})
}
