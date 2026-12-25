package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime/debug"
	"time"

	"github.com/egoist/mygo"
)

// setupCrashOutput points the Go runtime's unhandled-panic and fatal-error
// writer at PathLogs/crash.log. A packaged GUI app has no terminal on macOS,
// and a mygo build writes the same file, so this keeps one stable location
// for the next hard-to-reproduce crash. Called once from WhenReady.
func setupCrashOutput() {
	dir, err := mygo.App.Path(mygo.PathLogs)
	if err != nil {
		return
	}
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return
	}
	f, err := os.OpenFile(filepath.Join(dir, "crash.log"), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	_ = debug.SetCrashOutput(f, debug.CrashOptions{})
}

// recordCrash writes a panic that was recovered on the UI thread. Windows GUI
// builds have no terminal, so without this file a panic only looks like the
// whole app vanishing. Keeping the log next to the user's config also means a
// user can send it after a rare, hard-to-reproduce crash.
func (d *desk) recordCrash(where string, recovered any) {
	if d == nil {
		return
	}
	path := d.crashLogPath
	if path == "" {
		if dir, err := mygo.App.Path(mygo.PathUserData); err == nil {
			path = filepath.Join(dir, "logs", "crash.log")
		}
	}
	if path == "" {
		return
	}
	_ = os.MkdirAll(filepath.Dir(path), 0o700)
	f, err := os.OpenFile(path, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return
	}
	defer f.Close()
	version := ""
	if mygo.App != nil {
		version = mygo.App.Version()
	}
	_, _ = fmt.Fprintf(f, "----\ntime: %s\nversion: %s\nwhere: %s\npanic: %v\n%s\n",
		time.Now().Format(time.RFC3339), version, where, recovered, debug.Stack())
}

// recoverBackground is used by worker goroutines that touch remote state.
// A panic there cannot be caught by the frame renderer, and on a GUI build it
// otherwise terminates the process with no visible message. The UI update is
// posted back to the main thread after the stack has been written.
func (d *desk) recoverBackground(where string) {
	if r := recover(); r != nil {
		d.recordCrash(where, r)
		d.update(func() {
			for _, v := range d.sftpViews {
				if v != nil {
					v.filesLoading = false
				}
			}
			d.notice = L("后台任务发生异常，已记录崩溃日志；可重试该操作。")
			d.noticeErr = true
			d.noticeAction = ""
			d.noticeActionFn = nil
		})
	}
}

// recoverCrash is deferred by the frame renderer and by every Update callback.
// A panic in a draw or state callback otherwise terminates the process on the
// UI thread, which is what users see as a flash quit.
func (d *desk) recoverCrash(where string) {
	if r := recover(); r != nil {
		d.recordCrash(where, r)
		d.notice = L("界面发生异常，已记录崩溃日志并恢复显示。")
		d.noticeErr = true
		d.noticeAction = ""
		d.noticeActionFn = nil
		// The failed frame may have left cached row textures half updated.
		// Drop them so the next frame repaints from the emulator instead of
		// compositing a partially rebuilt cache.
		d.invalidateTerminalFrames()
	}
}
