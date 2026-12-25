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

// sftpSessionClosed unbinds a host's SFTP view from a terminal session that
// just closed. If the host still has another tab the window stays open and
// reloads through the new session; otherwise pruneClosedHostTabs closes and
// forgets the window.
func (d *desk) sftpSessionClosed(hostID, session, connKey string) {
	v := d.sftpViewIf(hostID)
	if v == nil {
		return
	}
	if v.filesSession != session && (connKey == "" || v.filesKey != connKey) {
		return
	}
	v.filesSession = ""
	v.filesKey = ""
	v.filesLoaded = false
	v.filesLoading = false
	v.filesSeq++
	v.filesErr = ""
	v.files = nil
	v.fileAt = -1
	if d.sftpWindowOpen(hostID) && d.anyHostTab(hostID) {
		v = d.prepareSFTPView(hostID)
		if h, ok := d.host(hostID); ok && !d.tempTargetWaiting(h) {
			d.loadFiles(hostID, v.filesDir)
		}
	}
}

// dropSFTPView forgets one host's SFTP state and closes its own window. It is
// used when the host is removed, a temporary SSH target is cleared, or the
// host's last terminal tab closes.
func (d *desk) dropSFTPView(hostID string) {
	if hostID == "" {
		return
	}
	delete(d.sftpViews, hostID)
	delete(d.sftpOpen, hostID)
	if d.useToolWindows() {
		d.closeToolWindow(sftpToolKind(hostID))
	}
	if d.screen == screenSFTP && d.sftpHost == hostID {
		d.sftpHost = ""
		d.screen = screenLocal
		d.currentLocal = ""
		d.bottomPanel = ""
	}
}

func dirCacheKey(hostID, dir string) string {
	return hostID + "\x00" + path.Clean(dir)
}

// resetFileScroll returns one host's SFTP table to its first row. Entering
// another directory must not keep the previous directory's offset.
func (d *desk) resetFileScroll(v *sftpView) {
	if v == nil {
		return
	}
	d.scrollState("files:"+v.HostID).ScrollTo(0, 0)
}

// syncFilesPath follows the loaded directory unless the user is editing the
// path field. The table rebuilds after background callbacks, which used to
// overwrite a half-typed path with whichever listing returned last.
func (d *desk) syncFilesPath(v *sftpView, from, to string) {
	if v.filesPath == "" || path.Clean(v.filesPath) == path.Clean(from) || path.Clean(v.filesPath) == path.Clean(to) {
		v.filesPath = to
	}
}

func (d *desk) applyDirectory(v *sftpView, out Directory) {
	moved := path.Clean(v.filesDir) != path.Clean(out.Path)
	from := v.filesDir
	v.filesLoaded = true
	v.filesDir = out.Path
	d.syncFilesPath(v, from, out.Path)
	v.filesHome = out.Home
	v.filesParent = out.Parent
	v.files = out.Entries
	v.fileAt = -1
	if moved {
		d.resetFileScroll(v)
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
	v := d.prepareSFTPView(hostID)
	seq := v.filesSeq + 1
	v.filesSeq = seq
	// Show the target directory at once, and drop the old listing when it
	// changed. Waiting for the network used to leave the previous directory's
	// rows on screen, so a double-click looked as if it had done nothing.
	from := v.filesDir
	if path.Clean(from) != path.Clean(dir) {
		v.files = nil
		v.fileAt = -1
		d.resetFileScroll(v)
	}
	v.filesDir = dir
	d.syncFilesPath(v, from, dir)
	v.filesLoading = true
	v.filesErr = ""
	session, connKey := v.filesSession, v.filesKey
	if session == "" {
		session = hostID
	}
	if connKey == "" {
		connKey = hostID
	}
	if cached, ok := d.cachedDirectory(hostID, dir); ok {
		d.applyDirectory(v, cached)
	}
	homeHint := v.filesHome
	go func() {
		defer d.recoverBackground("sftp.list")
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		out, err := NewFilesAt(d.app, connKey).ListAt(ctx, hostID, dir, homeHint)
		d.updateSidePanel(func() {
			if d.sftpViews[hostID] != v || seq != v.filesSeq || v.filesSession != session {
				return
			}
			v.filesLoading = false
			if err != nil {
				v.filesErr = err.Error()
				v.filesLoaded = true
				return
			}
			d.applyDirectory(v, out)
			d.rememberDirectory(hostID, dir, out)
		})
	}()
}

func (d *desk) chooseUpload(h HostSummary, folder bool) {
	v := d.prepareSFTPView(h.ID)
	d.chooseUploadTo(h, v.filesDir, folder)
}

func (d *desk) chooseUploadTo(h HostSummary, dir string, folder bool) {
	parent := d.sftpNativeParent(h.ID)
	go func() {
		defer d.recoverBackground("sftp.choose-upload")
		opts := mygo.OpenDialogOptions{Parent: parent, Title: L("选择要上传的文件"), Multiple: true}
		if folder {
			opts = mygo.OpenDialogOptions{Parent: parent, Title: L("选择要上传的文件夹"), Directory: true}
		}
		paths, err := mygo.Dialog.Open(opts)
		if err != nil {
			d.updateTransferPane(func() { d.toastErr(err.Error()) })
			return
		}
		if len(paths) == 0 {
			return
		}
		d.updateTransferPane(func() { d.startUploadToUI(h, dir, paths) })
	}()
}

func (d *desk) startUploadTo(h HostSummary, dir string, paths []string) {
	if len(paths) == 0 {
		return
	}
	d.updateTransferPane(func() { d.startUploadToUI(h, dir, paths) })
}

func (d *desk) startUploadToUI(h HostSummary, dir string, paths []string) {
	if len(paths) == 0 {
		return
	}
	v := d.prepareSFTPView(h.ID)
	session, connKey := v.filesSession, v.filesKey
	if hostproto.IsFTP(h.Protocol) {
		d.enqueueUpload(h, dir, paths, session, connKey)
		return
	}
	files := NewFilesAt(d.app, connKey)
	captured := append([]string(nil), paths...)
	owner := d.sftpDialogOwner(h.ID)
	go func() {
		defer d.recoverBackground("sftp.upload-conflicts")
		ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		conflicts, err := files.UploadConflicts(ctx, h.ID, dir, captured)
		if err != nil {
			d.updateTransferPane(func() {
				d.toastErr(L("检查远端同名文件失败：") + err.Error())
			})
			return
		}
		if len(conflicts) == 0 {
			d.updateTransferPane(func() {
				d.enqueueUpload(h, dir, captured, session, connKey)
			})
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
		d.updateModals(func() {
			d.confirm = confirmState{
				Open:         true,
				Owner:        owner,
				Danger:       true,
				Title:        L("远端已存在同名目标"),
				Message:      fmt.Sprintf(L("继续上传会覆盖：%s。"), strings.Join(names, ", ")),
				ConfirmLabel: L("覆盖上传"),
				Action: func() {
					d.enqueueUpload(h, dir, captured, session, connKey)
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
	v := d.prepareSFTPView(h.ID)
	session, connKey := v.filesSession, v.filesKey
	parent := d.sftpNativeParent(h.ID)
	go func() {
		defer d.recoverBackground("sftp.download-file")
		savePath, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      parent,
			Title:       L("保存到本地"),
			DefaultPath: filepath.Base(e.Name),
		})
		if err != nil {
			d.updateTransferPane(func() { d.toastErr(err.Error()) })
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
	v := d.prepareSFTPView(h.ID)
	session, connKey := v.filesSession, v.filesKey
	parent := d.sftpNativeParent(h.ID)
	go func() {
		defer d.recoverBackground("sftp.download-folder")
		savePath, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
			Parent:      parent,
			Title:       L("保存文件夹压缩包"),
			DefaultPath: filepath.Base(e.Name) + ".zip",
		})
		if err != nil {
			d.updateTransferPane(func() { d.toastErr(err.Error()) })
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
	v := d.prepareSFTPView(h.ID)
	connKey := v.filesKey
	w := d.ensureEditorWindow()
	for i, ed := range w.Tabs {
		if ed.HostID == h.ID && ed.ConnKey == connKey && ed.Entry.Path == e.Path {
			w.Open = true
			w.Active = i
			w.FocusPending = true
			d.showEditorNativeWindow()
			d.syncEditorWindowTitle()
			d.invalidateEditor()
			return
		}
	}
	ed := &remoteEditor{HostID: h.ID, ConnKey: connKey, Entry: e, Loading: true}
	w.Tabs = append(w.Tabs, ed)
	w.Active = len(w.Tabs) - 1
	w.Open = true
	w.FocusPending = true
	d.showEditorNativeWindow()
	d.syncEditorWindowTitle()
	d.loadEditorDocument(ed)
	d.invalidateEditor()
}
