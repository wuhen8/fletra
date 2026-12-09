//go:build linux

package ui

import (
	"sync"
	"time"

	"github.com/egoist/mygo"
)

// nudgeFirstFrame paints the main window once after it shows, on X11.
//
// MyGo 0.11.1 draws its first frame before GTK allocates the surface, and the
// frame it leaves is the size the window had then: nothing asks for another
// one, so the window keeps whatever the window manager drew under it. The
// window shows its frame and no content, and clicks, exposes and hides do not
// paint it again. A session with a Chinese locale takes the path every time
// (font loading moves the first draw past the allocation), while an English
// one usually gets away with it, which is why the same build looked broken on
// one machine and fine on another.
//
// GTK shapes the surface again and redraws it on a size change, so a one-pixel
// resize, undone 150ms later, paints the window as dragging its edge does. It
// runs once, and only once the window has a size.
func nudgeFirstFrame(win *mygo.Window) {
	firstFrameNudge.Do(func() {
		time.AfterFunc(600*time.Millisecond, func() {
			if win == nil || win.IsDestroyed() {
				return
			}
			w, h := win.Size()
			if w <= 1 || h <= 1 {
				return
			}
			win.SetSize(w+1, h)
			time.AfterFunc(150*time.Millisecond, func() {
				if win == nil || win.IsDestroyed() {
					return
				}
				win.SetSize(w, h)
			})
		})
	})
}

var firstFrameNudge sync.Once
