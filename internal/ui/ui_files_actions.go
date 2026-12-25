package ui

import (
	"context"
	"path"
	"strings"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"
)

func rectHas(r ui.Rect, x, y float32) bool {
	return r.W > 0 && r.H > 0 && x >= r.X && x <= r.X+r.W && y >= r.Y && y <= r.Y+r.H
}

func abs32(v float32) float32 {
	if v < 0 {
		return -v
	}
	return v
}
func validRemoteEntryName(name string) bool {
	if name == "" || name == "." || name == ".." {
		return false
	}
	if strings.ContainsAny(name, "/\\") || strings.ContainsRune(name, 0) {
		return false
	}
	return true
}

func (d *desk) newFile(h HostSummary, dir string) {
	v := d.prepareSFTPView(h.ID)
	if dir == "" {
		dir = v.filesDir
	}
	connKey := v.filesKey
	owner := d.sftpDialogOwner(h.ID)
	d.prompt = promptState{
		Open:  true,
		Owner: owner,
		Title: L("新建文件"),
		Label: L("文件名"),
		Action: func(name string) {
			name = strings.TrimSpace(name)
			if name == "" {
				return
			}
			if !validRemoteEntryName(name) {
				d.toastErr(L("文件名不能包含路径分隔符，也不能是 . 或 .."))
				return
			}
			full := path.Join(dir, name)
			go func() {
				defer d.recoverBackground("sftp.create-file")
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cancel()
				err := NewFilesAt(d.app, connKey).CreateFile(ctx, h.ID, full)
				d.updateSidePanel(func() {
					if err != nil {
						d.toastErr(err.Error())
						return
					}
					d.toast(L("文件已创建"))
					d.invalidateDirectoryCache(h.ID)
					if cur := d.sftpViewIf(h.ID); cur == v && path.Clean(dir) == path.Clean(v.filesDir) {
						d.loadFiles(h.ID, v.filesDir)
					}
				})
			}()
		},
	}
	d.invalidateModals()
}

func (d *desk) newFolder(h HostSummary) {
	v := d.prepareSFTPView(h.ID)
	dir := v.filesDir
	connKey := v.filesKey
	d.prompt = promptState{
		Open:  true,
		Owner: d.sftpDialogOwner(h.ID),
		Title: L("新建文件夹"),
		Label: L("文件夹名称"),
		Action: func(name string) {
			name = strings.TrimSpace(name)
			if name == "" {
				return
			}
			if !validRemoteEntryName(name) {
				d.toastErr(L("文件夹名称不能包含路径分隔符，也不能是 . 或 .."))
				return
			}
			full := path.Join(dir, name)
			go func() {
				defer d.recoverBackground("sftp.mkdir")
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cancel()
				err := NewFilesAt(d.app, connKey).Mkdir(ctx, h.ID, full)
				d.updateSidePanel(func() {
					if err != nil {
						d.toastErr(err.Error())
						return
					}
					d.toast(L("文件夹已创建"))
					d.invalidateDirectoryCache(h.ID)
					if cur := d.sftpViewIf(h.ID); cur == v {
						d.loadFiles(h.ID, v.filesDir)
					}
				})
			}()
		},
	}
	d.invalidateModals()
}

func (d *desk) renameFile(h HostSummary, e FileEntry) {
	v := d.prepareSFTPView(h.ID)
	connKey := v.filesKey
	d.prompt = promptState{
		Open:  true,
		Owner: d.sftpDialogOwner(h.ID),
		Title: L("重命名"),
		Label: L("新名称"),
		Value: e.Name,
		Action: func(name string) {
			name = strings.TrimSpace(name)
			if name == "" || name == e.Name {
				return
			}
			if !validRemoteEntryName(name) {
				d.toastErr(L("名称不能包含路径分隔符，也不能是 . 或 .."))
				return
			}
			full := path.Join(path.Dir(e.Path), name)
			go func() {
				defer d.recoverBackground("sftp.rename")
				ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cancel()
				err := NewFilesAt(d.app, connKey).Rename(ctx, h.ID, e.Path, full)
				d.updateSidePanel(func() {
					if err != nil {
						d.toastErr(err.Error())
						return
					}
					d.toast(L("已重命名"))
					d.invalidateDirectoryCache(h.ID)
					if cur := d.sftpViewIf(h.ID); cur == v {
						d.loadFiles(h.ID, v.filesDir)
					}
				})
			}()
		},
	}
	d.invalidateModals()
}

func (d *desk) deleteFile(h HostSummary, e FileEntry) {
	v := d.prepareSFTPView(h.ID)
	connKey := v.filesKey
	d.confirm = confirmState{
		Danger:  true,
		Open:    true,
		Owner:   d.sftpDialogOwner(h.ID),
		Title:   L("删除 “") + e.Name + "”？",
		Message: ternary(e.IsDir, L("文件夹及其全部内容会被递归删除，此操作无法撤销。"), L("这个文件会被永久删除，此操作无法撤销。")),
		Action: func() {
			go func() {
				defer d.recoverBackground("sftp.remove")
				ctx, cancel := context.WithTimeout(context.Background(), 2*time.Minute)
				defer cancel()
				err := NewFilesAt(d.app, connKey).Remove(ctx, h.ID, e.Path, e.IsDir)
				d.updateSidePanel(func() {
					if err != nil {
						d.toastErr(err.Error())
						return
					}
					d.toast(L("已删除"))
					d.invalidateDirectoryCache(h.ID)
					if cur := d.sftpViewIf(h.ID); cur == v {
						d.loadFiles(h.ID, v.filesDir)
					}
				})
			}()
		},
	}
	d.invalidateModals()
}

func (d *desk) promptView() {
	if !d.prompt.Open || !d.modalInScope(d.prompt.Owner) {
		return
	}
	d.modalCard(modalOptions{Open: &d.prompt.Open, Width: 440, Title: d.prompt.Title}, func() {
		ui.Field(d.prompt.Label, func() {
			input := d.textField(&d.prompt.Value)
			input.Placeholder(d.prompt.Label).Style(s.Height(34)).Label(d.prompt.Label)
			input.AutoFocus()
			input.OnSubmit(func() {
				d.runPrompt()
			})
		})
	}, func() {
		modalSpacer()
		modalCancelButton(d, func() {
			d.closeModal(&d.prompt.Open)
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
	d.closeModal(&d.prompt.Open)
	d.prompt.Action = nil
	d.prompt.Owner = ""
	d.syncModalSignals()
	if action != nil {
		action(value)
	}
}

// focusEditorAfterDialog returns keyboard focus to the active editor after a
// dialog opened from the editor window closes. The modal button held focus,
// and a view rebuild with FocusPending puts it back on the editor element.
func (d *desk) focusEditorAfterDialog() {
	w := d.editor
	if w == nil || !w.Open || len(w.Tabs) == 0 || d.activeEditor() == nil {
		return
	}
	w.FocusPending = true
	d.invalidateEditor()
}

func (d *desk) confirmView() {
	if !d.confirm.Open || !d.modalInScope(d.confirm.Owner) {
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
		OnCancel: func() {
			fromEditor := d.confirm.FromEditor
			d.confirm.Action = nil
			d.confirm.CheckboxFunc = nil
			d.confirm.FromEditor = false
			d.confirm.Owner = ""
			if fromEditor {
				d.focusEditorAfterDialog()
			}
			d.scheduleView()
		},
		OnConfirm: func() {
			checkbox, checked := d.confirm.CheckboxFunc, d.confirm.Checkbox
			action := d.confirm.Action
			fromEditor := d.confirm.FromEditor
			d.confirm.Action = nil
			d.confirm.CheckboxFunc = nil
			d.confirm.FromEditor = false
			d.confirm.Owner = ""
			if checkbox != nil {
				checkbox(checked)
			}
			if action != nil {
				action()
			}
			if fromEditor {
				d.focusEditorAfterDialog()
			}
			d.scheduleView()
		},
	}
	if d.confirm.CheckboxLabel != "" {
		opts.CheckboxLabel = d.confirm.CheckboxLabel
		opts.Checkbox = &d.confirm.Checkbox
	}
	d.alertCard(opts)
}
