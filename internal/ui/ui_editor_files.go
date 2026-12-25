package ui

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/editor"
)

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
		if w.Win == nil {
			d.invalidateEditor()
		}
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
	w.FocusPending = true
	d.syncEditorWindowTitle()
	d.invalidateEditor()
}

func (d *desk) loadEditorDocument(ed *remoteEditor) {
	hostID, connKey, entry := ed.HostID, ed.ConnKey, ed.Entry
	if w := d.editor; w != nil && ed == d.activeEditor() && ed.State != nil && ed.State.Focused() {
		w.FocusPending = true
	}
	ed.Loading = true
	ed.Err = ""
	ed.State = nil
	d.invalidateEditor()
	go func() {
		defer d.recoverBackground("sftp.list")
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		doc, err := NewFilesAt(d.app, connKey).ReadText(ctx, hostID, entry.Path)
		d.updateFrame(func() {
			if !d.editorTabExists(ed) {
				return
			}
			ed.Loading = false
			if err != nil {
				ed.Err = err.Error()
				d.invalidateEditor()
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
			d.invalidateEditor()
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
	connKey, hostID, remotePath, encoding := ed.ConnKey, ed.HostID, ed.Entry.Path, ed.Encoding
	ed.Saving = true
	ed.Err = ""
	d.invalidateEditor()
	go func() {
		defer d.recoverBackground("sftp.list")
		ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
		defer cancel()
		newRevision, err := NewFilesAt(d.app, connKey).SaveTextRevisionEncoded(ctx, hostID, remotePath, text, encoding, expectedRevision)
		d.updateFrame(func() {
			if !d.editorTabExists(ed) {
				return
			}
			ed.Saving = false
			if errors.Is(err, errRemoteChanged) {
				d.confirm = confirmState{
					Open:         true,
					Danger:       true,
					FromEditor:   true,
					Title:        L("远端文件已被修改"),
					Message:      L("文件在打开后已被其他程序修改。取消后可点编辑器的重新加载，放弃当前编辑；仍然覆盖会写回当前内容。"),
					ConfirmLabel: L("仍然覆盖"),
					Action: func() {
						d.saveFileEditorRevision(ed, "")
					},
				}
				d.invalidateEditor()
				return
			}
			if err != nil {
				ed.Err = err.Error()
				d.invalidateEditor()
				return
			}
			ed.Revision = newRevision
			if ed.State != nil && ed.State.Buffer.Version() == version {
				ed.State.Buffer.MarkSaved()
			}
			d.toast(L("已保存 ") + ed.Entry.Name)
			d.invalidateEditor()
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
			FromEditor:   true,
			Title:        L("重新加载并放弃修改？"),
			Message:      L("远端文件会重新读取，当前未保存的编辑内容会丢失。"),
			ConfirmLabel: L("重新加载"),
			Action: func() {
				d.loadEditorDocument(ed)
			},
		}
		d.invalidateEditor()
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
			FromEditor:   true,
			Title:        L("放弃未保存的修改？"),
			Message:      L("关闭这个编辑器标签会丢失当前未保存的内容。"),
			ConfirmLabel: L("放弃修改"),
			Action: func() {
				d.removeEditorTab(ed)
			},
		}
		d.invalidateEditor()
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
			FromEditor:   true,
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
		d.invalidateEditor()
		return
	}
	w.Tabs = nil
	w.Active = 0
	w.Open = false
	d.closeEditorNativeWindow()
	if w.Win == nil {
		d.invalidateEditor()
	}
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
