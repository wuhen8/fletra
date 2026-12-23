package ui

import (
	"fmt"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

type directoryCacheEntry struct {
	Dir Directory
	At  time.Time
}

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
	Win      *mygo.Window
	Closing  bool
	Ver      *ui.Signal[int]
	ThemeKey string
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
	over := ui.NewSignal(false)
	shelf := ui.Row().Style(s.Height(38), s.Padding(0, 10), s.Gap(8), s.Align(s.Center), s.Radius(10),
		s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
		s.Dynamic(func() s.Attr {
			if over.Get() {
				return s.Of(s.Background(s.Palette.Accent.Alpha(0.08)), s.BorderColor(s.Palette.Accent.Alpha(0.55)))
			}
			return s.Of()
		}))
	shelf.OnDragOver(func(v remoteDragPayload, in bool) { over.Set(in) })
	shelf.OnDrop(func(v remoteDragPayload, at ui.Point) {
		d.chooseDroppedDownload(h, v.Entries)
	})
	shelf.Children(func() {
		ui.Icon(iconDownload).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.Accent))
		ui.Text(L("拖到此处下载")).Style(s.FontSize(11), s.FontWeight(s.Bold))
		ui.Text(func() string {
			if over.Get() {
				return L("松开即可下载")
			}
			return L("文件与文件夹（文件夹打包为 ZIP）")
		}).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.Grow(1), s.SingleLine(true))
	})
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
		name := localDownloadName(e.Name)
		if name == "" {
			d.toastErr(fmt.Sprintf(L("跳过不安全的远端文件名：%s"), e.Name))
			continue
		}
		local := filepath.Join(dest, name)
		if e.IsDir {
			local = filepath.Join(dest, name+".zip")
		}
		d.enqueueDownload(h, name, e.Path, local, e.IsDir)
	}
}

// localDownloadName keeps a server-provided entry name inside the folder the
// user chose. A malicious or broken SFTP server can return a name containing
// path separators; joining that name would write outside the chosen folder.
func localDownloadName(name string) string {
	name = path.Base(path.Clean(strings.ReplaceAll(name, `\`, "/")))
	if name == "" || name == "." || name == ".." || name == "/" {
		return ""
	}
	return name
}

func (d *desk) filesTab(h HostSummary) {
	waiting := d.tempTargetWaiting(h)
	if !d.filesLoaded && !d.filesLoading && !waiting {
		d.loadFiles(h.ID, d.filesDir)
	}
	reserve := d.transferQueueReserve()
	root := ui.Column().Style(s.Grow(1), s.Shrink(1), s.Basis(0), s.MinHeight(0), s.Width(s.Fill), s.Gap(8))
	root.Children(func() {
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			upBtn := iconButton(iconArrowLeft, L("上级目录"))
			upBtn.OnClick(func() {
				if d.filesParent == "" {
					return
				}
				d.loadFiles(h.ID, d.filesParent)
			})
			iconButton(iconHome, L("主目录")).OnClick(func() {
				d.loadFiles(h.ID, d.filesHome)
			})
			input := d.textField(&d.filesPath)
			input.Placeholder("/var/www").Style(s.Height(34), s.Font("monospace"), s.Width(s.Fill)).Label(L("远程目录"))
			input.OnSubmit(func() {
				target := strings.TrimSpace(d.filesPath)
				if target == "" {
					d.filesPath = d.filesDir
					return
				}
				d.loadFiles(h.ID, target)
			})
			iconButton(iconRefresh, L("刷新（⌘/Ctrl+R）")).OnClick(func() {
				d.refreshFiles(h.ID, d.filesDir)
			})
			if d.filesLoading {
				ui.Spinner().Style(s.Width(13), s.Height(13)).Label(L("正在加载目录"))
			}
		})

		if waiting && !d.filesLoading {
			ui.Column().Style(s.Width(s.Fill), s.Height(s.Fill), s.Padding(22), s.Gap(10), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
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
		if d.filesErr != "" {
			ui.Row().Style(s.Padding(9, 10), s.Gap(8), s.Align(s.Center), s.Radius(8), s.Background(s.Palette.
				Danger.Alpha(0.08)), s.BorderWidth(1), s.BorderColor(s.Palette.
				Danger.Alpha(0.25))).Children(func() {
				ui.Icon(iconAlert).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.Danger))
				ui.Text(d.filesErr).Style(s.FontSize(11), s.TextColor(s.Palette.Danger), s.Grow(1))
				if d.isTempHost(h.ID) && isAuthError(d.filesErr) {
					ui.Text(L("请在本地终端重新执行 ssh 并输入密码")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
				}
				iconButton(iconX, L("关闭")).OnClick(func() {
					d.filesErr = ""
				})
			})
		}

		dropOver := ui.NewSignal(false)
		card := ui.Column().Style(s.Grow(1), s.Shrink(1), s.Basis(0), s.MinHeight(0), s.Width(s.Fill), s.Padding(0), s.Radius(16), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border),
			s.Dynamic(func() s.Attr {
				if dropOver.Get() {
					return s.Of(s.BorderColor(s.Palette.Accent.Alpha(0.7)), s.Background(s.Palette.Accent.Alpha(0.05)))
				}
				return s.Of()
			}))
		card.OnFileDrop(func(files []string) {
			if len(files) > 0 {
				d.startUploadTo(h, d.filesDir, files)
			}
		})
		card.OnFileDragOver(func(in bool) { dropOver.Set(in) })
		card.ContextMenu(func(m *ui.Menu) {
			m.Item(L("新建文件")).OnClick(func() {
				d.newFile(h, d.filesDir)
			})
			m.Item(L("新建文件夹")).OnClick(func() {
				d.newFolder(h)
			})
			m.Separator()
			m.Item(L("刷新目录")).OnClick(func() {
				d.refreshFiles(h.ID, d.filesDir)
			})
		})
		card.Children(func() {
			if d.filesLoading && len(d.files) == 0 {
				ui.Column().Style(s.Padding(30), s.Gap(8), s.Align(s.Center)).Children(func() {
					ui.Spinner().Style(s.Width(20), s.Height(20))
					ui.Text(L("正在加载目录")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
				})
				return
			}
			if len(d.files) == 0 {
				if d.filesErr != "" {
					ui.Column().Style(s.Padding(30), s.Gap(8), s.Align(s.Center)).Children(func() {
						ui.Icon(iconAlert).Style(s.Width(26), s.Height(26), s.TextColor(s.Palette.Danger))
						ui.Text(L("无法列出这个目录")).Style(s.FontSize(13), s.FontWeight(s.Bold))
						ui.Button(L("重试")).OnClick(func() {
							d.refreshFiles(h.ID, d.filesDir)
						})
					})
					return
				}
				ui.Column().Style(s.Padding(30), s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.Icon(iconFolder).Style(s.Width(26), s.Height(26), s.TextColor(s.Palette.TextMuted))
					ui.Text(L("这个目录是空的")).Style(s.FontSize(13), s.FontWeight(s.Bold))
					ui.Text(L("可以上传文件，或新建文件夹、新建文件。")).Style(s.FontSize(11), s.TextColor(s.Palette.TextMuted))
				})
				return
			}
			files := d.files
			cols := []struct {
				title  string
				width  float32
				align  s.Alignment
				hidden bool
			}{
				{title: L("名称"), align: s.Start},
				{title: L("大小"), width: 64, align: s.End},
				{title: L("修改"), width: 96, align: s.Start, hidden: d.sidePanelWidth < 320},
			}
			visible := make([]int, 0, len(cols))
			nativeCols := make([]ui.TableColumn, 0, len(cols))
			for i, col := range cols {
				if col.hidden {
					continue
				}
				visible = append(visible, i)
				nativeCols = append(nativeCols, ui.TableColumn{
					Title: col.title, Width: col.width, Align: col.align, Fixed: true,
				})
			}
			rowIndex := func(entry FileEntry) int {
				for i := range files {
					if files[i].Path == entry.Path {
						return i
					}
				}
				return -1
			}
			table := ui.Table(files, func(e FileEntry) string { return e.Path }, nativeCols, func(e FileEntry, vcol int) {
				d.withViewLock(func() { d.fileTableCell(visible, e, vcol) })
			})
			table.Select(d.fileTableSelection()).
				RowHeight(36).
				RoundRows().
				RowLabel(func(e FileEntry) string { return e.Name })
			table.Rows.KeepAccent().
				SelectionColor(s.Palette.Accent.Alpha(0.18)).
				SelectionTextColor(s.Palette.Text)
			table.Rows.TrackScroll(d.scrollState("files"))
			table.DragRows(func(rows []int) any {
				var picked []FileEntry
				for _, row := range rows {
					if row >= 0 && row < len(files) {
						picked = append(picked, files[row])
					}
				}
				if len(picked) == 0 {
					return nil
				}
				return remoteDragPayload{Entries: picked}
			})
			table.CellMenu(func(m *ui.Menu, e FileEntry, _ int) {
				row := rowIndex(e)
				if row < 0 {
					return
				}
				d.fileAt = row
				if e.IsDir {
					m.Item(L("新建文件")).OnClick(func() {
						d.newFile(h, e.Path)
					})
					m.Separator()
					m.Item(L("上传文件")).OnClick(func() {
						d.chooseUploadTo(h, e.Path, false)
					})
					m.Item(L("上传文件夹")).OnClick(func() {
						d.chooseUploadTo(h, e.Path, true)
					})
					m.Separator()
					m.Item(L("下载（打包为 ZIP）")).OnClick(func() {
						d.downloadFolder(h, e)
					})
					m.Separator()
					m.Item(L("重命名")).OnClick(func() {
						d.renameFile(h, e)
					})
					m.Item(L("删除文件夹")).OnClick(func() {
						d.deleteFile(h, e)
					})
					return
				}
				m.Item(L("编辑")).OnClick(func() {
					d.openFileEditor(h, e)
				})
				m.Item(L("下载")).OnClick(func() {
					d.downloadFile(h, e)
				})
				m.Separator()
				m.Item(L("重命名")).OnClick(func() {
					d.renameFile(h, e)
				})
				m.Item(L("删除文件")).OnClick(func() {
					d.deleteFile(h, e)
				})
				m.Separator()
				m.Item(L("新建文件")).OnClick(func() {
					d.newFile(h, path.Dir(e.Path))
				})
			})
			table.OnActivate(func(e FileEntry) {
				d.tableActivated = true
				if e.IsDir {
					d.loadFiles(h.ID, e.Path)
				} else {
					d.openFileEditor(h, e)
				}
			})
			d.fileTableEl = table.Element
			table.Style(s.Grow(1))
		})
		d.remoteDownloadDrop(h)
		if reserve > 0 {
			ui.Row().Style(s.Width(s.Fill), s.Height(reserve))
		}
		d.transferQueueView(h, true)
	})
}

func (d *desk) fileTableCell(visible []int, e FileEntry, vcol int) {

	col := visible[vcol]
	// The chosen row is a tint of the accent, not a solid accent
	// fill, so it keeps the normal text palette.
	textColor, mutedColor := s.Palette.Text, s.Palette.TextMuted
	switch col {
	case 0:
		ui.Row().Style(s.Gap(8), s.Align(s.Center), s.Justify(s.Start), s.Width(s.Fill), s.Padding(4, 0)).Children(func() {
			iconColor := mutedColor
			if e.IsDir {
				iconColor = s.Palette.Accent
			}
			if e.IsDir {
				ui.Icon(iconFolder).Style(s.Width(16), s.Height(16), s.TextColor(iconColor))
			} else {
				ui.Icon(iconFile).Style(s.Width(16), s.Height(16), s.TextColor(iconColor))
			}
			ui.Text(e.Name).Style(s.FontSize(12), s.TextColor(textColor), s.SingleLine(true))
			if e.IsSymlink {
				pill(L("链接"), s.Palette.Warning)
			}
		})
	case 1:
		if e.IsDir {
			ui.Text("—").Style(s.FontSize(11), s.TextColor(mutedColor), s.SingleLine(true))
		} else {
			ui.Text(formatSize(e.Size)).Style(s.FontSize(11), s.TextColor(mutedColor), s.SingleLine(true))
		}
	case 2:
		ui.Text(formatWhen(e.ModTime)).Style(s.FontSize(11), s.TextColor(mutedColor), s.SingleLine(true))
	}
}
