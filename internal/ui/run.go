package ui

import (
	"log"
	"sync/atomic"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"

	"github.com/wuhen8/fletra/internal/localshell"
	"github.com/wuhen8/fletra/internal/migrate"
	"github.com/wuhen8/fletra/internal/theme"
)

func Run() {
	if !mygo.App.RequestSingleInstanceLock() {
		return
	}

	var deskApp *desk
	var win *mygo.Window
	var allowQuit atomic.Bool

	mygo.App.OnSecondInstance(func(_ []string, _ string) {
		if win != nil {
			win.Show()
			win.Focus()
		}
	})

	mygo.App.WhenReady(func() {
		dir, err := mygo.App.Path(mygo.PathUserData)
		if err != nil {
			log.Fatal(err)
		}
		// Migrate before opening PathLogs: on Linux and Windows the crash
		// log lives under the data directory, and creating it first would
		// make the new profile look non-empty.
		if err := migrate.LegacyUserData(dir); err != nil {
			log.Printf("migrate MySSH data to Fletra: %v", err)
		}
		// MyGo writes an unhandled panic to PathLogs/crash.log; point the
		// runtime at the same file from here as well so a panic raised
		// before or outside MyGo's own hook is never silent.
		setupCrashOutput()
		d, err := newDeskWithSSHSync(dir)
		if err != nil {
			log.Fatal(err)
		}
		deskApp = d
		// Shell discovery can spawn `wsl --list` on Windows. Warm it off the
		// UI path so opening settings does not block on a cold WSL query.
		go localshell.WarmChoices()

		// Apply the saved appearance before the first window exists so the
		// title bar and the first frame agree; applyModernTheme also picks
		// the matching palette for this window.
		mygo.Theme.SetSource(theme.SourceFor(d.settings.Theme))
		win = mygo.NewWindow(mygo.WindowOptions{
			Title:     "Fletra",
			Width:     1360,
			Height:    880,
			MinWidth:  360,
			MinHeight: 260,
			StateKey:  "main",
			Content:   ui.View(d.rootView),
		})
		d.win = win
		// Terminal-first startup: opening Fletra lands directly in a live
		// local shell, just like opening Terminal.app.
		d.openLocalTerminal()
		// Coming back from another app, a minimized window or an occluded
		// window can leave the GPU textures behind the terminal's cached rows
		// stale. Drop that cache before the first frame is drawn again.
		invalidateTerminalView := func(where string) {
			if deskApp == nil {
				return
			}
			deskApp.invalidateTerminalView(where)
		}
		win.OnFocus(func() { invalidateTerminalView("window.focus") })
		win.OnShow(func() {
			invalidateTerminalView("window.show")
		})
		win.OnRestore(func() { invalidateTerminalView("window.restore") })
		win.OnHide(func() {
			if deskApp != nil {
				deskApp.releaseTerminalFrames()
			}
			invalidateTerminalView("window.hide")
		})
		// macOS can reactivate the app without the main window becoming key
		// (an editor or detached terminal was key before it went away). The
		// window callbacks above do not fire then, so invalidate every
		// terminal at the application activation boundary too.
		mygo.App.OnDidBecomeActive(func() {
			if deskApp != nil {
				deskApp.invalidateTerminalView("app.become-active")
			}
		})
		mygo.App.OnDidResignActive(func() {
			if deskApp != nil {
				// The compositor may drop the row textures while another app
				// is in front. Free them now; becoming active repaints from
				// the emulator snapshot, so a stale texture cannot survive.
				deskApp.releaseTerminalFrames()
			}
		})
		win.OnClose(func(e *mygo.CloseEvent) {
			if e.Quitting || allowQuit.Load() || deskApp == nil {
				return
			}
			if deskApp.closePrompting.Load() {
				e.PreventDefault()
				return
			}
			work := deskApp.activeWork()
			if work.total() == 0 {
				// Auxiliary editor and detached terminal windows may still be
				// open, so close the whole app rather than leaving it without a
				// main window.
				allowQuit.Store(true)
				mygo.App.Quit()
				return
			}
			e.PreventDefault()
			deskApp.promptQuitFor(work, func() {
				allowQuit.Store(true)
				mygo.App.Quit()
			})
			deskApp.invalidateModals()
		})
	})

	mygo.App.OnQuitCanceled(func() {
		allowQuit.Store(false)
	})

	mygo.App.OnBeforeQuit(func(e *mygo.QuitEvent) {
		if deskApp == nil {
			return
		}
		// Session-ending signals cannot be canceled. A confirmed quit, or a
		// quit with only idle local shells, can proceed straight to cleanup.
		if e.SessionEnding || allowQuit.Load() {
			allowQuit.Store(true)
			deskApp.shutdown()
			return
		}
		if deskApp.closePrompting.Load() {
			e.PreventDefault()
			return
		}
		work := deskApp.activeWork()
		if work.total() == 0 {
			allowQuit.Store(true)
			deskApp.shutdown()
			return
		}
		e.PreventDefault()
		deskApp.promptQuitFor(work, func() {
			allowQuit.Store(true)
			mygo.App.Quit()
		})
		deskApp.invalidate()
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatal(err)
	}
}
