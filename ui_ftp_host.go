package main

import "github.com/egoist/mygo/ui"

// ftpHostView is a file-only workspace. FTP has no terminal or remote shell,
// so the regular terminal card would only show a permanent empty pane. The
// host identity and edit entry live in the tab strip and the sidebar context
// menu; duplicating them here would only cost vertical space.
func (d *desk) ftpHostView(c *ui.Context, h HostSummary) {
	ui.Column(c).Grow(1).FillWidth().FillHeight().Padding(12, 16, 18, 16).Children(func() {
		d.filesTab(c, h)
	})
}
