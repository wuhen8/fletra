package ui

import (
	"strings"

	"github.com/egoist/mygo"
	"github.com/wuhen8/fletra/internal/flowpkg"
)

var mygoDialogSaveFlow = func(opts mygo.SaveDialogOptions) (string, error) {
	return mygo.Dialog.Save(opts)
}

func (d *desk) exportCurrentFlow() {
	// Export the current editor state, including edits made since the last
	// explicit save.
	if !d.saveFlowDraft(true) {
		return
	}
	d.exportFlowByID(d.flowDraft.ID)
}

func (d *desk) exportFlowByID(id string) {
	o, ok := d.flowByID(id)
	if !ok {
		d.toastErr(L("编排包不存在"))
		return
	}
	go func() {
		defer d.recoverBackground("flow_transfer")
		out, err := mygoDialogSaveFlow(mygo.SaveDialogOptions{
			Parent:      d.win,
			Title:       L("导出编排包"),
			DefaultPath: flowpkg.FileName(o),
			ButtonLabel: L("导出"),
			Filters: []mygo.FileFilter{
				{Name: L("Fletra 编排包"), Extensions: []string{"fletraflow", "mysshflow"}},
				{Name: L("ZIP 压缩包"), Extensions: []string{"zip"}},
			},
		})
		if err != nil {
			d.updateToast(func() { d.toastErr(err.Error()) })
			return
		}
		if strings.TrimSpace(out) == "" {
			return
		}
		if err := flowpkg.Export(d.app.Dir, o, out); err != nil {
			d.updateToast(func() { d.toastErr(L("导出编排包失败：") + err.Error()) })
			return
		}
		d.updateToast(func() { d.toast(L("编排包已导出到 ") + out) })
	}()
}

func (d *desk) importFlowPackage() {
	go func() {
		defer d.recoverBackground("flow_transfer")
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: d.win,
			Title:  L("导入编排包"),
			Filters: []mygo.FileFilter{
				{Name: L("Fletra 编排包"), Extensions: []string{"fletraflow", "mysshflow", "zip"}},
			},
		})
		if err != nil {
			d.updateToast(func() { d.toastErr(err.Error()) })
			return
		}
		if len(paths) == 0 {
			return
		}
		flow, err := flowpkg.Import(d.app.Dir, paths[0])
		if err != nil {
			d.updateToast(func() { d.toastErr(L("导入编排包失败：") + err.Error()) })
			return
		}
		d.update(func() {
			if err := d.app.Store.UpsertOrchestration(flow); err != nil {
				d.toastErr(L("保存导入的编排包失败：") + err.Error())
				return
			}
			d.reloadFlows()
			d.openFlow(flow.ID)
			d.toast(L("已导入编排包「") + flow.Name + L("」，请到「任务」选择主机"))
		})
	}()
}
