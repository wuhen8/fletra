package ui

import (
	"context"
	"fmt"
	"path"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/wuhen8/fletra/internal/hostproto"
)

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
	d.filesPath = ""
	d.filesHome = ""
	d.filesParent = ""
	d.fileAt = -1
	d.fileTable = listState{}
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

// resetFileScroll returns the SFTP table to its first row. Entering another
// directory must not keep the previous directory's offset: a long listing
// scrolled to the bottom would otherwise open a new listing halfway down.
func (d *desk) resetFileScroll() {
	d.scrollState("files").ScrollTo(0, 0)
}

// syncFilesPath follows the loaded directory unless the user is editing the
// path field. The table rebuilds after background callbacks, which used to
// overwrite a half-typed path with whichever listing returned last.
func (d *desk) syncFilesPath(from, to string) {
	if d.filesPath == "" || path.Clean(d.filesPath) == path.Clean(from) || path.Clean(d.filesPath) == path.Clean(to) {
		d.filesPath = to
	}
}

func (d *desk) applyDirectory(hostID string, out Directory) {
	moved := path.Clean(d.filesDir) != path.Clean(out.Path)
	from := d.filesDir
	d.filesHost = hostID
	d.filesLoaded = true
	d.filesDir = out.Path
	d.syncFilesPath(from, out.Path)
	d.filesHome = out.Home
	d.filesParent = out.Parent
	d.files = out.Entries
	d.fileAt = -1
	d.fileTable = listState{}
	if moved {
		d.resetFileScroll()
	}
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

// refreshFiles is the user's explicit refresh: it must go to the server, not
// answer from the 15-second directory cache that navigation uses.
func (d *desk) refreshFiles(hostID, dir string) {
	if d.dirCache != nil {
		delete(d.dirCache, dirCacheKey(hostID, dir))
	}
	d.loadFiles(hostID, dir)
}

func (d *desk) loadFiles(hostID, dir string) {
	seq := d.filesSeq + 1
	d.filesSeq = seq
	// Show the target directory at once, and drop the old listing when it
	// changed. Waiting for the network used to leave the previous directory's
	// rows on screen, so a double-click looked as if it had done nothing.
	from := d.filesDir
	if path.Clean(from) != path.Clean(dir) {
		d.files = nil
		d.fileAt = -1
		d.fileTable = listState{}
		d.resetFileScroll()
	}
	d.filesDir = dir
	d.syncFilesPath(from, dir)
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
		d.updateSidePanel(func() {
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
		d.update(func() { d.startUploadToUI(h, dir, paths) })
	}()
}

func (d *desk) startUploadTo(h HostSummary, dir string, paths []string) {
	if len(paths) == 0 {
		return
	}
	d.update(func() { d.startUploadToUI(h, dir, paths) })
}

func (d *desk) startUploadToUI(h HostSummary, dir string, paths []string) {
	if len(paths) == 0 {
		return
	}
	session, connKey := d.filesSession, d.filesKey
	if hostproto.IsFTP(h.Protocol) {
		d.enqueueUpload(h, dir, paths, session, connKey)
		d.bumpSidePanel()
		d.bumpNavKeepingCaret()
		return
	}
	files := NewFilesAt(d.app, connKey)
	captured := append([]string(nil), paths...)
	go func() {
		defer d.recoverBackground("sftp.upload-conflicts")
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		conflicts, err := files.UploadConflicts(ctx, h.ID, dir, captured)
		if err == nil && len(conflicts) == 0 {
			d.update(func() {
				d.enqueueUpload(h, dir, captured, session, connKey)
				d.bumpSidePanel()
				d.bumpNavKeepingCaret()
			})
			return
		}
		d.update(func() {
			if err != nil {
				d.toastErr(L("检查远端同名文件失败：") + err.Error())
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
					d.enqueueUpload(h, dir, captured, session, connKey)
				},
			}
			d.invalidate()
		})
	}()
}

func (d *desk) downloadFile(h HostSummary, e FileEntry) {
	if e.IsDir {
		d.toastErr(L("暂不支持下载文件夹"))
		return
	}
	session, connKey := d.filesSession, d.filesKey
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
		d.updateTransferPane(func() {
			d.enqueueDownloadAt(h, e.Name, e.Path, savePath, false, session, connKey)
		})
	}()
}

func (d *desk) downloadFolder(h HostSummary, e FileEntry) {
	if !e.IsDir {
		d.downloadFile(h, e)
		return
	}
	session, connKey := d.filesSession, d.filesKey
	go func() {
		defer d.recoverBackground("sftp.download-folder")
		savePath, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      d.win,
			Title:       L("保存文件夹压缩包"),
			DefaultPath: filepath.Base(e.Name) + ".zip",
		})
		if err != nil {
			d.update(func() { d.toastErr(err.Error()) })
			return
		}
		if savePath == "" {
			return
		}
		d.updateTransferPane(func() {
			d.enqueueDownloadAt(h, e.Name, e.Path, savePath, true, session, connKey)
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
			d.invalidateEditor()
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
	d.invalidateEditor()
}
