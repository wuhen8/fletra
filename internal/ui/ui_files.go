package ui

import (
	"context"
	"errors"
	"fmt"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
	"github.com/wuhen8/fletra/internal/hostproto"
)

type directoryCacheEntry struct {
	Dir Directory
	At  time.Time
}

// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
// filePanelState is the part of one host's SFTP panel worth keeping while the
// user looks at another tab. Hiding the panel or switching tabs must not make
// the next visit jump back to the login directory.
type filePanelState struct {
	HostID  string
	Session string
	Dir     string
	Home    string
	Parent  string
	Files   []FileEntry
	Err     string
	Loaded  bool
	At      int
	Table   ui.ListState
}

// editorDragState tracks a press on the editor's title bar. Buttons inside the
// bar keep working because a drag only starts after the pointer moves.
type editorDragState struct {
	armed    bool
	active   bool
	startX   float32
	startY   float32
	startPos ui.Point
}

// editorWindow is a floating, non-modal code editor with one tab per file.
// Pos is the window's top-left in the main window; the rest of the app stays
// interactive around it.
type editorWindow struct {
	Open         bool
	Tabs         []*remoteEditor
	Active       int
	Pos          ui.Point
	PosSet       bool
	W            float32
	H            float32
	Header       ui.Rect
	TabStrip     ui.Rect
	ChipRects    []ui.Rect
	CloseButton  ui.Rect
	Drag         editorDragState
	FocusPending bool
	// Win is the native window when the editor runs separately from the
	// main window. It is nil in headless tests and while the in-app fallback
	// is being rendered.
	Win     *mygo.Window
	Closing bool
}

// remoteDragPayload is an in-app drag of remote rows, taken by the
// download shelf below the file table.
type remoteDragPayload struct {
	Entries []FileEntry
}

type remoteEditor struct {
	HostID   string
	ConnKey  string
	Entry    FileEntry
	State    *editor.State
	Revision string
	Encoding string
	Loading  bool
	Saving   bool
	Err      string
}

func (d *desk) remoteDownloadDrop(h HostSummary) {
	shelf := ui.Row().Style(s.Height(38), s.Padding(0, 10), s.Gap(8), s.Align(s.Center), s.Radius(10), s.Background(s.Palette.
		Surface), s.BorderWidth(1), s.BorderColor(s.Palette.
		Border))
	// TODO(mygo 1.0): ui.DragOver is gone: use el.OnDragOver(func(v T, over bool) { … })
	// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
	if _, over := ui.DragOver[remoteDragPayload](shelf); over {
		// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		shelf.Style(s.Background(s.Palette.Accent.Alpha(0.08)).BorderColor(s.Palette.Accent.Alpha(0.55)))
	}
	// TODO(mygo 1.0): ui.Drop is gone: use el.OnDrop(func(v T, at ui.Point) { … })
	payload, dropped := ui.Drop[remoteDragPayload](shelf)
	shelf.Children(func() {
		ui.Icon(iconDownload).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.Accent))
		ui.Text(L("拖到此处下载")).Style(s.FontSize(11), s.FontWeight(s.Bold))
		hint := L("文件与文件夹（文件夹打包为 ZIP）")
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if _, over := ui.DragOver[remoteDragPayload](shelf); over {
			hint = L("松开即可下载")
		}
		ui.Text(hint).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.Grow(1), s.SingleLine(true))
	})
	if dropped {
		d.chooseDroppedDownload(h, payload.Entries)
	}
}

func (d *desk) chooseDroppedDownload(h HostSummary, entries []FileEntry) {
	if len(entries) == 0 {
		return
	}
	paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{Parent: d.win, Title: L("选择下载位置"), Directory: true})
	if err != nil {
		d.toastErr(L("选择下载位置失败：") + err.Error())
		return
	}
	if len(paths) == 0 {
		return
	}
	d.queueDroppedDownload(h, entries, paths[0])
}

func (d *desk) queueDroppedDownload(h HostSummary, entries []FileEntry, dest string) {
	for _, e := range entries {
		local := filepath.Join(dest, e.Name)
		if e.IsDir {
			local = filepath.Join(dest, e.Name+".zip")
		}
		d.enqueueDownload(h, e.Name, e.Path, local, e.IsDir)
	}
}

func (d *desk) filesTab(h HostSummary) {
	waiting := d.tempTargetWaiting(h)
	if !d.filesLoaded && !d.filesLoading && !waiting {
		d.loadFiles(h.ID, d.filesDir)
	}
	reserve := d.transferQueueReserve()
	root := ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Gap(8))
	root.Children(func() {
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
			if iconButton(iconArrowLeft, L("上级目录")).Clicked() && d.filesParent != "" {
				d.loadFiles(h.ID, d.filesParent)
			}
			iconButton(iconHome, L("主目录")).OnClick(func() {
				d.loadFiles(h.ID, d.filesHome)
			})
			var input ui.Element
			ui.Column().Style(s.Grow(1)).Children(func() {
				// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep d.filesDir in a *ui.Signal and pass it
				input = ui.TextInput(bindStr(&d.filesDir)).Placeholder("/var/www").Style(s.Height(34), s.Font("monospace"), s.Width(s.Fill)).Label(L("远程目录"))
			})
			input.OnSubmit(func() {
				d.loadFiles(h.ID, d.filesDir)
			})
			iconButton(iconRefresh, L("刷新（⌘/Ctrl+R）")).OnClick(func() {
				d.loadFiles(h.ID, d.filesDir)
			})
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if d.filesLoading {
				ui.Spinner().Style(s.Width(13), s.Height(13)).Label(L("正在加载目录"))
			}
		})

		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if waiting && !d.filesLoading {
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(22), s.Gap(10), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
				// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.1)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(s.Width(44), s.Height(44), s.Radius(22), s.Background(s.Palette.Accent.Alpha(0.1)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Spinner().Style(s.Width(20), s.Height(20))
				})
				ui.Text(L("正在等待本地 SSH 连接")).Style(s.FontSize(14), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text), s.TextAlign(s.Center))
				ui.Text(L("连接建立后，这里会通过同一个 SSH 会话打开 SFTP，不会再次认证。")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted), s.TextAlign(s.Center))
			})
			return
		}
		ui.Row().Style(s.Gap(5), s.Align(s.Center)).Children(func() {
			primaryIconButton(iconUpload, L("上传")).OnClick(func() {
				d.chooseUpload(h, false)
			})
			ui.Button(L("上传文件夹")).OnClick(func() {
				d.chooseUpload(h, true)
			})
			ui.Button(L("新建文件夹")).OnClick(func() {
				d.newFolder(h)
			})
		})
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if d.filesErr != "" {
			// TODO(mygo 1.0): .Background(s.Palette.Danger.Alpha(0.08)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			// TODO(mygo 1.0): .Border(s.Palette.Danger.Alpha(0.25)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Padding(9, 10), s.Gap(8), s.Align(s.Center), s.Radius(8), s.Background(s.Palette.
				Danger.Alpha(0.08)), s.BorderWidth(1), s.BorderColor(s.Palette.
				Danger.Alpha(0.25))).Children(func() {
				ui.Icon(iconAlert).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.Danger))
				ui.Text(d.filesErr).Style(s.FontSize(11), s.TextColor(s.Palette.Danger), s.Grow(1))
				if d.isTempHost(h.ID) && isAuthError(d.filesErr) {
					ui.Text(L("请在本地终端重新执行 ssh 并输入密码")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
				}
				// TODO(mygo 1.0): this handler changes d.filesErr, which the view now reads once: keep it in a signal (ui.NewSignal) and give the elements showing it the signal or a function
				iconButton(iconX, L("关闭")).OnClick(func() {
					d.filesErr = ""
				})
			})
		}

		card := ui.Column().Style(s.Grow(1), s.Shrink(1), s.Width(s.Fill), s.Padding(0), s.Radius(16), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border))
		// TODO(mygo 1.0): DroppedFiles() is gone: use .OnFileDrop(func(files []string) { … })
		dropped := card.DroppedFiles()
		// TODO(mygo 1.0): FileDragOver() is gone: use .OnFileDragOver(func(over bool) { … })
		dragOver := card.FileDragOver()
		if dragOver {
			// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
			card.BorderColor(s.Palette.Accent.Alpha(0.7)).Background(s.Palette.Accent.Alpha(0.05))
		}
		card.ContextMenu(func(m *ui.Menu) {
			m.Item(L("新建文件")).OnClick(func() {
				d.newFile(h, d.filesDir)
			})
			m.Item(L("新建文件夹")).OnClick(func() {
				d.newFolder(h)
			})
			m.Separator()
			m.Item(L("刷新目录")).OnClick(func() {
				d.loadFiles(h.ID, d.filesDir)
			})
		})
		card.Children(func() {
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if len(d.files) == 0 {
				ui.Column().Style(s.Padding(30), s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.Icon(iconFolder).Style(s.Width(26), s.Height(26), s.TextColor(s.Palette.TextMuted))
					ui.Text(L("这个目录是空的")).Style(s.FontSize(13), s.FontWeight(s.Bold))
					ui.Text(L("可以上传文件，或新建文件夹、新建文件。")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
				})
				return
			}
			d.fileTable.RoundRows = true
			d.fileTable.RowHeight = 36
			d.fileTable.Key = func(i int) any { return d.files[i].Path }
			d.fileTable.Selected = &d.fileAt
			// Keep the chosen file in the accent while the table is unfocused.
			d.fileTable.KeepAccent = true
			d.fileTable.DragRows = func(rows []int) any {
				var picked []FileEntry
				for _, row := range rows {
					if row >= 0 && row < len(d.files) {
						picked = append(picked, d.files[row])
					}
				}
				if len(picked) == 0 {
					return nil
				}
				return remoteDragPayload{Entries: picked}
			}
			d.fileTable.CellMenu = func(m *ui.Menu, row, col int) {
				if row < 0 || row >= len(d.files) {
					return
				}
				entry := d.files[row]
				d.fileAt = row
				if entry.IsDir {
					m.Item(L("新建文件")).OnClick(func() {
						d.newFile(h, entry.Path)
					})
					m.Separator()
					m.Item(L("上传文件")).OnClick(func() {
						d.chooseUploadTo(h, entry.Path, false)
					})
					m.Item(L("上传文件夹")).OnClick(func() {
						d.chooseUploadTo(h, entry.Path, true)
					})
					m.Separator()
					m.Item(L("下载（打包为 ZIP）")).OnClick(func() {
						d.downloadFolder(h, entry)
					})
					m.Separator()
					m.Item(L("重命名")).OnClick(func() {
						d.renameFile(h, entry)
					})
					m.Item(L("删除文件夹")).OnClick(func() {
						d.deleteFile(h, entry)
					})
					return
				}
				m.Item(L("编辑")).OnClick(func() {
					d.openFileEditor(h, entry)
				})
				m.Item(L("下载")).OnClick(func() {
					d.downloadFile(h, entry)
				})
				m.Separator()
				m.Item(L("重命名")).OnClick(func() {
					d.renameFile(h, entry)
				})
				m.Item(L("删除文件")).OnClick(func() {
					d.deleteFile(h, entry)
				})
				m.Separator()
				m.Item(L("新建文件")).OnClick(func() {
					d.newFile(h, path.Dir(entry.Path))
				})
			}
			cols := []ui.TableColumn{
				{Title: L("名称")},
				{Title: L("大小"), Width: 64, Align: s.End},
				{Title: L("修改"), Width: 96},
			}
			// TODO(mygo 1.0): ui.Table takes the items and a key in 1.0, not a *ListState: ui.Table(items, key, columns, func(it T, col int) { … }); selection is .Select or .SelectMany
			table := ui.Table(&d.fileTable, cols, len(d.files), func(row, col int) {
				e := d.files[row]
				chosen := d.fileTable.CellSelected(row, col)
				textColor, mutedColor := s.Palette.Text, s.Palette.TextMuted
				if chosen {
					textColor, mutedColor = s.Palette.AccentText, s.Palette.AccentText.Alpha(0.82)
				}
				switch col {
				case 0:
					ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Padding(4, 5)).Children(func() {
						iconColor := mutedColor
						if e.IsDir {
							iconColor = s.Palette.Accent
							if chosen {
								iconColor = s.Palette.AccentText
							}
						}
						// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						if e.IsDir {
							ui.Icon(iconFolder).Style(s.Width(16), s.Height(16), s.TextColor(iconColor))
						} else {
							ui.Icon(iconFile).Style(s.Width(16), s.Height(16), s.TextColor(iconColor))
						}
						ui.Text(e.Name).Style(s.FontSize(12), s.TextColor(textColor), s.SingleLine(true))
						// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
						if e.IsSymlink {
							if chosen {
								ui.Text(L("链接")).Style(s.FontSize(10), s.TextColor(s.Palette.AccentText))
							} else {
								pill(L("链接"), s.Palette.Warning)
							}
						}
					})
				case 1:
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if e.IsDir {
						ui.Text("—").Style(s.FontSize(11), s.TextColor(mutedColor), s.SingleLine(true))
					} else {
						ui.Text(formatSize(e.Size)).Style(s.FontSize(11), s.TextColor(mutedColor), s.SingleLine(true))
					}
				case 2:
					ui.Text(formatWhen(e.ModTime)).Style(s.FontSize(11), s.TextColor(mutedColor), s.SingleLine(true))
				}
			}).Style(s.Grow(1))
			// TODO(mygo 1.0): Submitted() is gone: run the code in .OnSubmit(func() { … })
			if table.Submitted() && d.fileAt >= 0 && d.fileAt < len(d.files) {
				e := d.files[d.fileAt]
				if e.IsDir {
					d.loadFiles(h.ID, e.Path)
				} else {
					d.openFileEditor(h, e)
				}
			}
		})
		d.remoteDownloadDrop(h)
		if len(dropped) > 0 {
			d.startUploadTo(h, d.filesDir, dropped)
		}
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if reserve > 0 {
			// TODO(mygo 1.0): .Height(reserve) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Row().Style(s.Width(s.Fill), s.Height(reserve))
		}
		d.transferQueueView(h, true)
	})
}

const sftpDirCacheTTL = 15 * time.Second

// stashFilePanel saves the active host's directory and list before another
// host's panel replaces them. Collapsing a panel never calls this: the same
// host keeps its fields and opens exactly where it was.
func (d *desk) stashFilePanel() {
	if d.filesHost == "" {
		return
	}
	if d.filePanels == nil {
		d.filePanels = map[string]filePanelState{}
	}
	session := d.filesSession
	if session == "" {
		session = d.filesHost
	}
	d.filePanels[session] = filePanelState{
		HostID:  d.filesHost,
		Session: session,
		Dir:     d.filesDir,
		Home:    d.filesHome,
		Parent:  d.filesParent,
		Files:   d.files,
		Err:     d.filesErr,
		Loaded:  d.filesLoaded,
		At:      d.fileAt,
		Table:   d.fileTable,
	}
}

// dropFilePanel forgets one session's directory when its terminal tab is
// closed, never when the drawer is collapsed.
func (d *desk) dropFilePanel(session string) {
	if session == "" {
		return
	}
	delete(d.filePanels, session)
	if d.filesSession != session {
		return
	}
	d.filesHost = ""
	d.filesSession = ""
	d.filesKey = ""
	d.filesLoaded = false
	d.filesLoading = false
	d.filesSeq++
	d.files = nil
	d.filesErr = ""
	d.filesDir = ""
	d.filesHome = ""
	d.filesParent = ""
	d.fileAt = -1
	// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
	d.fileTable = ui.ListState{}
}

func (d *desk) dropFilePanelsForHost(hostID string) {
	if hostID == "" {
		return
	}
	for session, panel := range d.filePanels {
		if panel.HostID == hostID {
			delete(d.filePanels, session)
		}
	}
	if d.filesHost == hostID {
		d.dropFilePanel(d.filesSession)
	}
}

func dirCacheKey(hostID, dir string) string {
	return hostID + "\x00" + path.Clean(dir)
}

func (d *desk) applyDirectory(hostID string, out Directory) {
	d.filesHost = hostID
	d.filesLoaded = true
	d.filesDir = out.Path
	d.filesHome = out.Home
	d.filesParent = out.Parent
	d.files = out.Entries
	d.fileAt = -1
	// TODO(mygo 1.0): ui.ListState is gone: List takes items, a key and a row function; selection is a *ui.Signal[K] or a *ui.Set[K]
	d.fileTable = ui.ListState{}
}

func (d *desk) cachedDirectory(hostID, dir string) (Directory, bool) {
	key := dirCacheKey(hostID, dir)
	entry, ok := d.dirCache[key]
	if !ok {
		return Directory{}, false
	}
	if time.Since(entry.At) > sftpDirCacheTTL {
		delete(d.dirCache, key)
		return Directory{}, false
	}
	return entry.Dir, true
}

func (d *desk) rememberDirectory(hostID, requested string, out Directory) {
	if d.dirCache == nil {
		d.dirCache = map[string]directoryCacheEntry{}
	}
	if len(d.dirCache) > 64 {
		for key := range d.dirCache {
			delete(d.dirCache, key)
			break
		}
	}
	entry := directoryCacheEntry{Dir: out, At: time.Now()}
	d.dirCache[dirCacheKey(hostID, requested)] = entry
	d.dirCache[dirCacheKey(hostID, out.Path)] = entry
}

func (d *desk) invalidateDirectoryCache(hostID string) {
	prefix := hostID + "\x00"
	for key := range d.dirCache {
		if strings.HasPrefix(key, prefix) {
			delete(d.dirCache, key)
		}
	}
}

func (d *desk) loadFiles(hostID, dir string) {
	seq := d.filesSeq + 1
	d.filesSeq = seq
	d.filesLoading = true
	d.filesErr = ""
	session, connKey := d.filesSession, d.filesKey
	if session == "" {
		session = hostID
	}
	if connKey == "" {
		connKey = hostID
	}
	if cached, ok := d.cachedDirectory(hostID, dir); ok {
		d.applyDirectory(hostID, cached)
	}
	homeHint := d.filesHome
	go func() {
		defer d.recoverBackground("sftp.list")
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		out, err := NewFilesAt(d.app, connKey).ListAt(ctx, hostID, dir, homeHint)
		d.update(func() {
			if seq != d.filesSeq || d.filesSession != session {
				return
			}
			d.filesLoading = false
			if err != nil {
				d.filesErr = err.Error()
				d.filesLoaded = true
				return
			}
			d.applyDirectory(hostID, out)
			d.rememberDirectory(hostID, dir, out)
		})
	}()
}

func (d *desk) chooseUpload(h HostSummary, folder bool) {
	d.chooseUploadTo(h, d.filesDir, folder)
}

func (d *desk) chooseUploadTo(h HostSummary, dir string, folder bool) {
	go func() {
		defer d.recoverBackground("sftp.choose-upload")
		opts := mygo.OpenDialogOptions{Parent: d.win, Title: L("选择要上传的文件"), Multiple: true}
		if folder {
			opts = mygo.OpenDialogOptions{Parent: d.win, Title: L("选择要上传的文件夹"), Directory: true}
		}
		paths, err := mygo.Dialog.Open(opts)
		if err != nil {
			d.update(func() { d.toastErr(err.Error()) })
			return
		}
		if len(paths) == 0 {
			return
		}
		d.startUploadTo(h, dir, paths)
	}()
}

func (d *desk) startUploadTo(h HostSummary, dir string, paths []string) {
	if len(paths) == 0 {
		return
	}
	if hostproto.IsFTP(h.Protocol) {
		d.enqueueUpload(h, dir, paths)
		return
	}
	files := NewFilesAt(d.app, d.filesKey)
	captured := append([]string(nil), paths...)
	go func() {
		defer d.recoverBackground("sftp.upload-conflicts")
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		conflicts, err := files.UploadConflicts(ctx, h.ID, dir, captured)
		d.update(func() {
			if err != nil {
				d.toastErr(L("检查远端同名文件失败：") + err.Error())
				return
			}
			if len(conflicts) == 0 {
				d.enqueueUpload(h, dir, captured)
				return
			}
			names := make([]string, 0, 4)
			for i, c := range conflicts {
				if i == 3 {
					names = append(names, fmt.Sprintf(L("等 %d 项"), len(conflicts)))
					break
				}
				names = append(names, c.Name)
			}
			d.confirm = confirmState{
				Open:         true,
				Danger:       true,
				Title:        L("远端已存在同名目标"),
				Message:      fmt.Sprintf(L("继续上传会覆盖：%s。"), strings.Join(names, ", ")),
				ConfirmLabel: L("覆盖上传"),
				Action: func() {
					d.enqueueUpload(h, dir, captured)
				},
			}
		})
	}()
}

func (d *desk) downloadFile(h HostSummary, e FileEntry) {
	if e.IsDir {
		d.toastErr(L("暂不支持下载文件夹"))
		return
	}
	go func() {
		defer d.recoverBackground("sftp.download-file")
		savePath, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      d.win,
			Title:       L("保存到本地"),
			DefaultPath: filepath.Base(e.Name),
		})
		if err != nil {
			d.update(func() { d.toastErr(err.Error()) })
			return
		}
		if savePath == "" {
			return
		}
		d.update(func() {
			d.enqueueDownload(h, e.Name, e.Path, savePath, false)
		})
	}()
}

func (d *desk) downloadFolder(h HostSummary, e FileEntry) {
	if !e.IsDir {
		d.downloadFile(h, e)
		return
	}
	go func() {
		defer d.recoverBackground("sftp.download-folder")
		savePath, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      d.win,
			Title:       L("保存文件夹压缩包"),
			DefaultPath: e.Name + ".zip",
		})
		if err != nil {
			d.update(func() { d.toastErr(err.Error()) })
			return
		}
		if savePath == "" {
			return
		}
		d.update(func() {
			d.enqueueDownload(h, e.Name, e.Path, savePath, true)
		})
	}()
}

func (d *desk) openFileEditor(h HostSummary, e FileEntry) {
	if e.IsDir {
		return
	}
	w := d.ensureEditorWindow()
	for i, ed := range w.Tabs {
		if ed.HostID == h.ID && ed.ConnKey == d.filesKey && ed.Entry.Path == e.Path {
			w.Open = true
			w.Active = i
			w.FocusPending = true
			d.showEditorNativeWindow()
			d.syncEditorWindowTitle()
			return
		}
	}
	ed := &remoteEditor{HostID: h.ID, ConnKey: d.filesKey, Entry: e, Loading: true}
	w.Tabs = append(w.Tabs, ed)
	w.Active = len(w.Tabs) - 1
	w.Open = true
	w.FocusPending = true
	d.showEditorNativeWindow()
	d.syncEditorWindowTitle()
	d.loadEditorDocument(ed)
}

func (d *desk) ensureEditorWindow() *editorWindow {
	if d.editor == nil {
		d.editor = &editorWindow{}
	}
	return d.editor
}

func (d *desk) activeEditor() *remoteEditor {
	w := d.editor
	if w == nil || !w.Open || len(w.Tabs) == 0 {
		return nil
	}
	if w.Active < 0 {
		w.Active = 0
	}
	if w.Active >= len(w.Tabs) {
		w.Active = len(w.Tabs) - 1
	}
	return w.Tabs[w.Active]
}

func (d *desk) editorTabIndex(ed *remoteEditor) int {
	if d.editor == nil {
		return -1
	}
	for i, tab := range d.editor.Tabs {
		if tab == ed {
			return i
		}
	}
	return -1
}

func (d *desk) editorTabExists(ed *remoteEditor) bool {
	return ed != nil && d.editorTabIndex(ed) >= 0
}

func (d *desk) removeEditorTab(ed *remoteEditor) {
	w := d.editor
	if w == nil {
		return
	}
	i := d.editorTabIndex(ed)
	if i < 0 {
		return
	}
	w.Tabs = append(w.Tabs[:i], w.Tabs[i+1:]...)
	if len(w.Tabs) == 0 {
		w.Tabs = nil
		w.Active = 0
		w.Open = false
		d.closeEditorNativeWindow()
		return
	}
	if w.Active > i {
		w.Active--
	} else if w.Active >= len(w.Tabs) {
		w.Active = len(w.Tabs) - 1
	}
	if w.Active >= len(w.Tabs) {
		w.Active = len(w.Tabs) - 1
	}
	d.syncEditorWindowTitle()
}

func (d *desk) loadEditorDocument(ed *remoteEditor) {
	hostID, entry := ed.HostID, ed.Entry
	ed.Loading = true
	ed.Err = ""
	ed.State = nil
	go func() {
		defer d.recoverBackground("sftp.list")
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		doc, err := NewFilesAt(d.app, ed.ConnKey).ReadText(ctx, hostID, entry.Path)
		d.update(func() {
			if !d.editorTabExists(ed) {
				return
			}
			ed.Loading = false
			if err != nil {
				ed.Err = err.Error()
				return
			}
			buf := editor.NewBuffer(doc.Text)
			buf.SetLanguage(editor.LanguageForText(entry.Name, doc.Text))
			ed.Entry.Size = doc.Size
			ed.Revision = doc.Revision
			ed.Encoding = doc.Encoding
			ed.State = &editor.State{
				Buffer:     buf,
				Label:      entry.Name,
				WrapGuides: []int{80, 100},
			}
		})
	}()
}

func (d *desk) saveFileEditor(ed *remoteEditor) {
	if ed == nil || ed.State == nil || ed.Saving || !d.editorTabExists(ed) {
		return
	}
	d.saveFileEditorRevision(ed, ed.Revision)
}

// saveFileEditorRevision writes the buffer. A non-empty expected revision
// refuses the save when the remote file changed after the editor loaded it;
// the conflict dialog calls this again with an empty revision to overwrite.
func (d *desk) saveFileEditorRevision(ed *remoteEditor, expectedRevision string) {
	if ed == nil || ed.State == nil || ed.Saving || !d.editorTabExists(ed) {
		return
	}
	text := ed.State.Buffer.String()
	version := ed.State.Buffer.Version()
	ed.Saving = true
	ed.Err = ""
	go func() {
		defer d.recoverBackground("sftp.list")
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		newRevision, err := NewFilesAt(d.app, ed.ConnKey).SaveTextRevisionEncoded(ctx, ed.HostID, ed.Entry.Path, text, ed.Encoding, expectedRevision)
		d.update(func() {
			if !d.editorTabExists(ed) {
				return
			}
			ed.Saving = false
			if errors.Is(err, errRemoteChanged) {
				d.confirm = confirmState{
					Open:         true,
					Danger:       true,
					Title:        L("远端文件已被修改"),
					Message:      L("文件在打开后已被其他程序修改。取消后可点编辑器的重新加载，放弃当前编辑；仍然覆盖会写回当前内容。"),
					ConfirmLabel: L("仍然覆盖"),
					Action: func() {
						d.saveFileEditorRevision(ed, "")
					},
				}
				return
			}
			if err != nil {
				ed.Err = err.Error()
				return
			}
			ed.Revision = newRevision
			if ed.State != nil && ed.State.Buffer.Version() == version {
				ed.State.Buffer.MarkSaved()
			}
			d.toast(L("已保存 ") + ed.Entry.Name)
		})
	}()
}

func (d *desk) reloadFileEditor(ed *remoteEditor) {
	if ed == nil || ed.Saving || ed.Loading || !d.editorTabExists(ed) {
		return
	}
	if ed.State != nil && ed.State.Buffer.Modified() {
		d.confirm = confirmState{
			Danger:       true,
			Open:         true,
			Title:        L("重新加载并放弃修改？"),
			Message:      L("远端文件会重新读取，当前未保存的编辑内容会丢失。"),
			ConfirmLabel: L("重新加载"),
			Action: func() {
				d.loadEditorDocument(ed)
			},
		}
		return
	}
	d.loadEditorDocument(ed)
}

func (d *desk) closeFileEditor(ed *remoteEditor) {
	if ed == nil || !d.editorTabExists(ed) {
		return
	}
	if ed.State != nil && ed.State.Buffer.Modified() {
		d.confirm = confirmState{
			Danger:       true,
			Open:         true,
			Title:        L("放弃未保存的修改？"),
			Message:      L("关闭这个编辑器标签会丢失当前未保存的内容。"),
			ConfirmLabel: L("放弃修改"),
			Action: func() {
				d.removeEditorTab(ed)
			},
		}
		return
	}
	d.removeEditorTab(ed)
}

func (d *desk) closeEditorWindow() {
	w := d.editor
	if w == nil || !w.Open {
		return
	}
	modified := 0
	for _, ed := range w.Tabs {
		if ed.State != nil && ed.State.Buffer.Modified() {
			modified++
		}
	}
	if modified > 0 {
		d.confirm = confirmState{
			Danger:       true,
			Open:         true,
			Title:        L("放弃未保存的修改？"),
			Message:      fmt.Sprintf(L("有 %d 个文件未保存，关闭编辑器窗口会丢失这些修改。"), modified),
			ConfirmLabel: L("放弃修改"),
			Action: func() {
				w.Tabs = nil
				w.Active = 0
				w.Open = false
				d.closeEditorNativeWindow()
			},
		}
		d.invalidate()
		return
	}
	w.Tabs = nil
	w.Active = 0
	w.Open = false
	d.closeEditorNativeWindow()
}

func editorWindowSize(viewW, viewH float32) (float32, float32) {
	w, h := float32(920), float32(600)
	if viewW > 0 {
		w = viewW * 0.68
		if w > 920 {
			w = 920
		}
		maxW := viewW - 40
		if maxW < 420 {
			maxW = viewW - 24
		}
		if w > maxW {
			w = maxW
		}
		if w < 300 {
			w = 300
		}
	}
	if viewH > 0 {
		h = viewH * 0.68
		if h > 600 {
			h = 600
		}
		maxH := viewH - 40
		if maxH < 360 {
			maxH = viewH - 24
		}
		if h > maxH {
			h = maxH
		}
		if h < 260 {
			h = 260
		}
	}
	return w, h
}

func (d *desk) clampEditorPos(pos ui.Point, w, h, viewW, viewH float32) ui.Point {
	const margin float32 = 10
	maxX := viewW - w - margin
	if maxX < margin {
		maxX = margin
	}
	maxY := viewH - h - margin
	if maxY < margin {
		maxY = margin
	}
	if pos.X < margin {
		pos.X = margin
	}
	if pos.X > maxX {
		pos.X = maxX
	}
	if pos.Y < margin {
		pos.Y = margin
	}
	if pos.Y > maxY {
		pos.Y = maxY
	}
	return pos
}

// editorTabChip is one file tab in the floating editor. The close button is
// built inside the chip so a close does not also activate the tab.
func (d *desk) editorTabChip(ed *remoteEditor, active bool) (ui.Element, bool) {
	chip := ui.Row().Style(s.Height(28), s.Padding(0, 7), s.Gap(5), s.Radius(7), s.Background(s.Palette.
		Surface), s.BorderWidth(1), s.BorderColor(s.Palette.
		Border))
	if active {
		// TODO(mygo 1.0): .BorderColor is an attribute now: put s.BorderColor(…) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		chip.Style(s.Background(s.Palette.Accent.Alpha(0.14)).BorderColor(s.Palette.Accent.Alpha(0.42)))
	} else {
		// TODO(mygo 1.0): .Background is an attribute now: put s.Background(…) in the element's Style, given a signal or a function of the state
		chip.Style(s.Background(s.Palette.Background))
	}
	var closeBtn ui.Element
	chip.Children(func() {
		ui.Icon(iconEdit).Style(s.Width(11), s.Height(11), s.TextColor(ternary(active, s.Palette.Accent, s.Palette.TextMuted)))
		name := ui.Text(ed.Entry.Name).Style(s.FontSize(11), s.TextColor(ternary(active, s.Palette.Text, s.Palette.TextMuted)))
		if active {
			// TODO(mygo 1.0): .Bold is an attribute now: put s.FontWeight(s.Bold) in the element's Style, given a signal or a function of the state
			name.Bold()
		}
		// TODO(mygo 1.0): .SingleLine is an attribute now: put s.SingleLine(true) in the element's Style, given a signal or a function of the state
		// TODO(mygo 1.0): .MaxWidth is an attribute now: put s.MaxWidth(…) in the element's Style, given a signal or a function of the state
		name.MaxWidth(150).SingleLine()
		// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
		if ed.State != nil && ed.State.Buffer.Modified() {
			ui.Box().Style(s.Width(5), s.Height(5), s.Radius(2.5), s.Background(s.Palette.Warning))
		}
		// TODO(mygo 1.0): .Background(s.Palette.Background.Alpha(0)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Border(s.Palette.Border.Alpha(0)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		closeBtn = ui.Button("").Label(L("关闭编辑器标签")).Style(s.Width(16), s.Height(16), s.Padding(0), s.Radius(4), s.Background(s.Palette.
			Background.Alpha(0)), s.BorderWidth(0), s.BorderColor(s.Palette.
			Border.Alpha(0)), s.TextColor(s.Palette.
			TextMuted))
		closeBtn.Children(func() {
			ui.Icon(iconX).Style(s.Width(9), s.Height(9))
		})
	})
	// TODO(mygo 1.0): Clicked() is gone: run the code in .OnClick(func() { … })
	return chip, closeBtn.Clicked()
}

func (d *desk) fileEditorView() {
	w := d.editor
	if w == nil || !w.Open || len(w.Tabs) == 0 {
		return
	}
	// A native editor window paints the same panel in its own content. The
	// main window must not paint a second copy over the terminal.
	if w.Win != nil && !w.Win.IsDestroyed() {
		return
	}
	if w.Win != nil {
		w.Win = nil
	}
	d.drawFileEditor()
}

func (d *desk) editorNativeView() {
	applyModernTheme(d.settings.Theme)
	d.drawFileEditor()
	d.confirmView()
}

func (d *desk) drawFileEditor() {
	c := ui.Current()
	w := d.editor
	if w == nil || !w.Open || len(w.Tabs) == 0 {
		return
	}
	native := w.Win != nil
	viewW, viewH := float32(1360), float32(855)
	// TODO(mygo 1.0): c.Size() returns a ui.Reader[ui.Size] (.Get().Width, .Get().Height) in 1.0: read it with Get in a binding to follow it
	if sz := c.Size().Get(); sz.Width > 0 && sz.Height > 0 {
		viewW, viewH = vw, vh
	}
	winW, winH := editorWindowSize(viewW, viewH)
	if native {
		winW, winH = viewW, viewH
		if winW <= 0 {
			winW = 920
		}
		if winH <= 0 {
			winH = 600
		}
		w.W, w.H = winW, winH
		w.Pos = ui.Point{}
	} else {
		w.W, w.H = winW, winH
		if !w.PosSet {
			// Keep the left of the terminal visible: the editor starts at the
			// right edge, and can still be dragged anywhere.
			w.Pos = ui.Point{X: viewW - winW - 36, Y: 52}
			w.PosSet = true
		}
		w.Pos = d.clampEditorPos(w.Pos, winW, winH, viewW, viewH)
	}
	active := d.activeEditor()

	ui.Overlay(func() {
		// TODO(mygo 1.0): .Left(w.Pos.X) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Left(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Top(w.Pos.Y) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Top(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Width(winW) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Width(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		// TODO(mygo 1.0): .Height(winH) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Height(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
		window := ui.Column().Style(s.Position(s.Absolute), s.Left(w.Pos.X), s.Top(w.Pos.Y), s.Width(winW), s.Height(winH), s.Background(s.Palette.
			Surface))
		if !native {
			// TODO(mygo 1.0): .Shadow is an attribute now: put s.Shadow(s.BoxShadow{X, Y, Blur, Spread, Color}) in the element's Style, given a signal or a function of the state; an element's shadows, outer and inset, are one s.Shadow(first, more…), in their order
			// TODO(mygo 1.0): .Radius is an attribute now: put s.Radius(…) in the element's Style, given a signal or a function of the state
			// TODO(mygo 1.0): .Border is an attribute now: put s.BorderWidth(…), s.BorderColor(…) in the element's Style, given a signal or a function of the state
			window.Border(1, s.Palette.Border.Alpha(0.9)).Radius(14).
				Shadow(0, 18, 48, 0, s.RGBA(16, 12, 24, 0.22))
		}
		window.Children(func() {
			var closeTab *remoteEditor
			header := ui.Row().Style(s.Height(42), s.Padding(0, 8), s.Gap(8), s.Align(s.Center), s.Background(s.Palette.
				Background), s.BorderColor(s.Palette.
				Border), s.BorderWidth(0, 0, 1, 0))
			if native {
				// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
				header.Cursor(s.CursorDefault)
			} else {
				// TODO(mygo 1.0): .Cursor is an attribute now: put s.Cursor(…) in the element's Style, given a signal or a function of the state
				header.Cursor(s.CursorMove).Tooltip(L("拖动顶部空白处移动窗口"))
			}
			header.Draw(func(_ *ui.Painter, r ui.Rect) { w.Header = r })
			// TODO(mygo 1.0): HandleInput is gone: use OnPointer, OnPointerMove, OnKey, OnScroll and OnTouch
			header.HandleInput(func(ev ui.InputEvent) bool {
				if native {
					return false
				}
				// TODO(mygo 1.0): this ui.InputKind is gone: use OnPointer (ui.PointerEvent), OnPointerMove, OnKey (ui.KeyEvent), OnScroll, OnPinch and OnTouch
				switch ev.Kind {
				case ui.InputPointerDown:
					if ev.Button != 0 {
						return false
					}
					b := w.Header
					if b.W <= 0 {
						return false
					}
					absX, absY := b.X+ev.X, b.Y+ev.Y
					if rectHas(w.CloseButton, absX, absY) {
						return false
					}
					for _, chip := range w.ChipRects {
						if rectHas(chip, absX, absY) {
							return false
						}
					}
					w.Drag = editorDragState{
						armed: true, startX: b.X + ev.X, startY: b.Y + ev.Y, startPos: w.Pos,
					}
					// Claim the press so the window keeps getting the moves
					// after the pointer leaves the title bar.
					return true
				case ui.InputPointerMove:
					if !w.Drag.armed || ev.Button != 0 {
						return false
					}
					b := w.Header
					x, y := b.X+ev.X, b.Y+ev.Y
					dx, dy := x-w.Drag.startX, y-w.Drag.startY
					if !w.Drag.active && abs32(dx) < 4 && abs32(dy) < 4 {
						return false
					}
					w.Drag.active = true
					w.Pos = d.clampEditorPos(ui.Point{
						X: w.Drag.startPos.X + dx,
						Y: w.Drag.startPos.Y + dy,
					}, w.W, w.H, viewW, viewH)
					return true
				case ui.InputPointerUp:
					active := w.Drag.active
					w.Drag = editorDragState{}
					return active
				}
				return false
			})
			header.Children(func() {
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					// TODO(mygo 1.0): .Background(s.Palette.Accent.Alpha(0.13)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(s.Width(24), s.Height(24), s.Radius(6), s.Background(s.Palette.Accent.Alpha(0.13)), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Icon(iconEdit).Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.Accent))
					})
					ui.Text(L("编辑器")).Style(s.FontSize(12), s.FontWeight(s.Bold), s.TextColor(s.Palette.Text))
				})
				strip := ui.ScrollView().Style(s.Direction(s.Horizontal), s.Overflow(s.ScrollX), s.Grow(1), s.Height(34))
				strip.Draw(func(_ *ui.Painter, r ui.Rect) { w.TabStrip = r })
				strip.Children(func() {
					w.ChipRects = w.ChipRects[:0]
					for i := 0; i < len(w.Tabs); i++ {
						ed := w.Tabs[i]
						chip, closed := d.editorTabChip(ed, i == w.Active)
						chip.Draw(func(_ *ui.Painter, r ui.Rect) {
							w.ChipRects = append(w.ChipRects, r)
						})
						if closed {
							closeTab = ed
						} else if chip.Clicked() {
							w.Active = i
							w.Open = true
							d.syncEditorWindowTitle()
						}
					}
				})
				closeWindow := iconButton(iconX, L("关闭编辑器窗口"))
				closeWindow.Draw(func(_ *ui.Painter, r ui.Rect) { w.CloseButton = r })
				closeWindow.OnClick(func() {
					d.closeEditorWindow()
				})
			})
			ui.Column().Style(s.Grow(1), s.Width(s.Fill), s.Padding(10, 12, 8, 12), s.Gap(8)).Children(func() {
				if active == nil {
					return
				}
				ui.Row().Style(s.Height(24), s.Gap(7), s.Align(s.Center)).Children(func() {
					ui.Text(active.Entry.Name).Style(s.FontSize(13), s.FontWeight(s.Bold), s.SingleLine(true))
					ui.Text(active.Entry.Path).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.Font("monospace"), s.Grow(1), s.SingleLine(true))
					if active.State != nil {
						if lang := active.State.Buffer.Language(); lang != nil {
							pill(lang.Name, s.Palette.Accent)
						}
						if active.State.Buffer.Modified() {
							pill(L("未保存"), s.Palette.Warning)
						}
					}
					// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
					if active.Saving {
						ui.Text(L("保存中…")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
					}
				})
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if active.Err != "" {
					// TODO(mygo 1.0): .Background(s.Palette.Danger.Alpha(0.08)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					// TODO(mygo 1.0): .Border(s.Palette.Danger.Alpha(0.25)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Row().Style(s.Padding(7, 9), s.Gap(7), s.Align(s.Center), s.Radius(7), s.Background(s.Palette.
						Danger.Alpha(0.08)), s.BorderWidth(1), s.BorderColor(s.Palette.
						Danger.Alpha(0.25))).Children(func() {
						ui.Icon(iconAlert).Style(s.Width(13), s.Height(13), s.TextColor(s.Palette.Danger))
						ui.Text(active.Err).Style(s.FontSize(10), s.TextColor(s.Palette.Danger), s.Grow(1), s.MaxLines(2))
					})
				}
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if active.Loading {
					ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Text(L("正在读取远端文件…")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					})
				} else if active.State != nil {
					editor.View(active.State).Grow(1).FillWidth()
				} else if active.Err == "" {
					ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
						ui.Text(L("文件尚未打开")).Style(s.FontSize(12), s.TextColor(s.Palette.TextMuted))
					})
				}
				ui.Row().Style(s.Height(30), s.Gap(7), s.Align(s.Center)).Children(func() {
					ui.Text(L("拖动标题栏移动窗口 · ⌘/Ctrl+S 保存 · ⌘/Ctrl+R 重新加载 · ⌘/Ctrl+F 查找 · 保存会直接覆盖远端文件。")).
						Style(s.FontSize(9), s.TextColor(s.Palette.TextMuted), s.Grow(1), s.SingleLine(true))
					ui.Button(L("重新加载")).Tooltip(L("重新加载远端文件（⌘/Ctrl+R）")).OnClick(func() {
						d.reloadFileEditor(active)
					})
					ui.PrimaryButton(L("保存")).Tooltip(L("保存到远端（⌘/Ctrl+S）")).OnClick(func() {
						d.saveFileEditor(active)
					})
				})
			})
			if closeTab != nil {
				d.closeFileEditor(closeTab)
			}
			window.OnShortcut(ui.Cmd, ui.KeyS, func() { d.saveFileEditor(active) })
			window.OnShortcut(ui.Cmd, ui.KeyR, func() { d.reloadFileEditor(active) })
			if w.FocusPending {
				// TODO(mygo 1.0): .Focus() gives the focus once and returns nothing in 1.0 (called every frame, it kept it): in a view, .AutoFocus(); from a handler, el.Focus()
				window.Focus()
				w.FocusPending = false
			}
		})
	})
}

func rectHas(r ui.Rect, x, y float32) bool {
	return r.W > 0 && r.H > 0 && x >= r.X && x <= r.X+r.W && y >= r.Y && y <= r.Y+r.H
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
func (d *desk) newFile(h HostSummary, dir string) {
	if dir == "" {
		dir = d.filesDir
	}
	d.prompt = promptState{
		Open:  true,
		Title: L("新建文件"),
		Label: L("文件名"),
		Action: func(name string) {
			name = strings.TrimSpace(name)
			if name == "" {
				return
			}
			if strings.ContainsAny(name, "/\\") || name == "." || name == ".." {
				d.toastErr(L("文件名不能包含路径分隔符，也不能是 . 或 .."))
				return
			}
			full := path.Join(dir, name)
			go func() {
				defer d.recoverBackground("sftp.create-file")
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cancel()
				err := NewFilesAt(d.app, d.filesKey).CreateFile(ctx, h.ID, full)
				d.update(func() {
					if err != nil {
						d.toastErr(err.Error())
						return
					}
					d.toast(L("文件已创建"))
					d.invalidateDirectoryCache(h.ID)
					if path.Clean(dir) == path.Clean(d.filesDir) {
						d.loadFiles(h.ID, d.filesDir)
					}
				})
			}()
		},
	}
}

func (d *desk) newFolder(h HostSummary) {
	d.prompt = promptState{
		Open:  true,
		Title: L("新建文件夹"),
		Label: L("文件夹名称"),
		Action: func(name string) {
			name = strings.TrimSpace(name)
			if name == "" {
				return
			}
			full := path.Join(d.filesDir, name)
			go func() {
				defer d.recoverBackground("sftp.mkdir")
				err := NewFilesAt(d.app, d.filesKey).Mkdir(context.Background(), h.ID, full)
				d.update(func() {
					if err != nil {
						d.toastErr(err.Error())
						return
					}
					d.toast(L("文件夹已创建"))
					d.invalidateDirectoryCache(h.ID)
					d.loadFiles(h.ID, d.filesDir)
				})
			}()
		},
	}
}

func (d *desk) renameFile(h HostSummary, e FileEntry) {
	d.prompt = promptState{
		Open:  true,
		Title: L("重命名"),
		Label: L("新名称"),
		Value: e.Name,
		Action: func(name string) {
			name = strings.TrimSpace(name)
			if name == "" || name == e.Name {
				return
			}
			full := path.Join(path.Dir(e.Path), name)
			go func() {
				defer d.recoverBackground("sftp.rename")
				err := NewFilesAt(d.app, d.filesKey).Rename(context.Background(), h.ID, e.Path, full)
				d.update(func() {
					if err != nil {
						d.toastErr(err.Error())
						return
					}
					d.toast(L("已重命名"))
					d.invalidateDirectoryCache(h.ID)
					d.loadFiles(h.ID, d.filesDir)
				})
			}()
		},
	}
}

func (d *desk) deleteFile(h HostSummary, e FileEntry) {
	d.confirm = confirmState{
		Danger:  true,
		Open:    true,
		Title:   L("删除 “") + e.Name + "”？",
		Message: ternary(e.IsDir, L("文件夹及其全部内容会被递归删除，此操作无法撤销。"), L("这个文件会被永久删除，此操作无法撤销。")),
		Action: func() {
			go func() {
				defer d.recoverBackground("sftp.remove")
				err := NewFilesAt(d.app, d.filesKey).Remove(context.Background(), h.ID, e.Path, e.IsDir)
				d.update(func() {
					if err != nil {
						d.toastErr(err.Error())
						return
					}
					d.toast(L("已删除"))
					d.invalidateDirectoryCache(h.ID)
					d.loadFiles(h.ID, d.filesDir)
				})
			}()
		},
	}
}

func (d *desk) promptView() {
	if !d.prompt.Open {
		return
	}
	modalCard(modalOptions{Open: &d.prompt.Open, Width: 440, Title: d.prompt.Title}, func() {
		ui.Field(d.prompt.Label, func() {
			// TODO(mygo 1.0): ui.TextInput takes a signal in 1.0, not a pointer: keep d.prompt.Value in a *ui.Signal and pass it
			input := ui.TextInput(bindStr(&d.prompt.Value)).Placeholder(d.prompt.Label).Style(s.Height(34)).AutoFocus().Label(d.prompt.Label)
			input.OnSubmit(func() {
				d.runPrompt()
			})
		})
	}, func() {
		modalSpacer()
		modalCancelButton(func() {
			d.prompt.Open = false
			d.prompt.Action = nil
		})
		ui.PrimaryButton(L("确定")).OnClick(func() {
			d.runPrompt()
		})
	})
}

func (d *desk) runPrompt() {
	action := d.prompt.Action
	value := d.prompt.Value
	d.prompt.Open = false
	d.prompt.Action = nil
	if action != nil {
		action(value)
	}
}

func (d *desk) confirmView() {
	if !d.confirm.Open {
		return
	}
	label := d.confirm.ConfirmLabel
	if label == "" {
		label = L("删除")
	}

	badge := s.Palette.Warning
	if d.confirm.Danger {
		badge = s.Palette.Danger
	}
	opts := alertOptions{
		Open:         &d.confirm.Open,
		Width:        480,
		Title:        d.confirm.Title,
		Message:      d.confirm.Message,
		BadgeColor:   badge,
		Danger:       d.confirm.Danger,
		CancelLabel:  L("取消"),
		ConfirmLabel: label,
	}
	if d.confirm.CheckboxLabel != "" {
		opts.CheckboxLabel = d.confirm.CheckboxLabel
		opts.Checkbox = &d.confirm.Checkbox
	}
	confirmed := alertCard(opts)
	if d.confirm.Open {
		return
	}
	if !confirmed {
		d.confirm.Action = nil
		d.confirm.CheckboxFunc = nil
		return
	}
	checkbox, checked := d.confirm.CheckboxFunc, d.confirm.Checkbox
	action := d.confirm.Action
	d.confirm.Action = nil
	d.confirm.CheckboxFunc = nil
	if checkbox != nil {
		checkbox(checked)
	}
	if action != nil {
		action()
	}
}
