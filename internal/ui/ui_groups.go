package ui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo"
)

var (
	groupMenuNewHost *mygo.MenuIcon
	groupMenuNew     *mygo.MenuIcon
	groupMenuRename  *mygo.MenuIcon
	groupMenuDelete  *mygo.MenuIcon
)

func init() {
	groupMenuNewHost, _ = mygo.NewMenuIconSVG(iconPlus, true)
	groupMenuNew, _ = mygo.NewMenuIconSVG(iconFolderPlus, true)
	groupMenuRename, _ = mygo.NewMenuIconSVG(iconEdit, true)
	groupMenuDelete, _ = mygo.NewMenuIconSVG(iconTrash, true)
}

func (d *desk) openNewHostInGroup(group string) {
	d.openNewHost()
	d.hostForm.Group = normalizeGroupName(group)
}

// promptNewGroup asks for a group name in place of the old group manager
// modal. The optional after callback runs once the group exists, so the host
// editor can leave its group field on the new group.
func (d *desk) promptNewGroup(after func(string)) {
	d.prompt = promptState{
		Open:  true,
		Title: L("新建分组"),
		Label: L("分组名称"),
		Action: func(raw string) {
			name := strings.TrimSpace(raw)
			if name == "" {
				d.toastErr(L("请输入分组名称"))
				return
			}
			name = normalizeGroupName(name)
			if name == "" {
				d.toastErr(L("「未分组」是默认分组，不能作为新分组名称"))
				return
			}
			if err := d.app.Store.AddGroup(name); err != nil {
				d.toastErr(err.Error())
				return
			}
			d.groupExpandedSet(name, true)
			if after != nil {
				after(name)
			}
			d.reloadHosts()
			d.toast(fmt.Sprintf(L("已创建分组「%s」"), name))
		},
	}
	d.invalidateModals()

}

func (d *desk) promptRenameGroup(oldName string) {
	oldName = normalizeGroupName(oldName)
	if oldName == "" {
		d.toastErr(L("「未分组」是默认分组，不能重命名"))
		return
	}
	d.prompt = promptState{
		Open:  true,
		Title: L("重命名分组"),
		Label: L("分组名称"),
		Value: oldName,
		Action: func(raw string) {
			name := strings.TrimSpace(raw)
			if name == "" {
				d.toastErr(L("分组名称不能为空"))
				return
			}
			name = normalizeGroupName(name)
			if name == "" {
				d.toastErr(L("「未分组」是默认分组，不能作为分组名称"))
				return
			}
			if name == oldName {
				return
			}
			if err := d.app.Store.RenameGroup(oldName, name); err != nil {
				d.toastErr(err.Error())
				return
			}
			if d.groupPick == oldName {
				d.groupPick = name
			}
			if d.expandedGroups[oldName] {
				delete(d.expandedGroups, oldName)
				d.expandedGroups[name] = true
			}
			d.settings = d.app.Store.Settings()
			d.reloadHosts()
			d.toast(fmt.Sprintf(L("已将分组「%s」重命名为「%s」"), oldName, name))
		},
	}
	d.invalidateModals()

}

func (d *desk) groupExpandedSet(name string, expanded bool) {
	if d.expandedGroups == nil {
		d.expandedGroups = map[string]bool{}
	}
	d.expandedGroups[name] = expanded
}

func (d *desk) removeGroupNow(name string) {
	name = normalizeGroupName(name)
	if name == "" {
		d.toastErr(L("「未分组」是默认分组，不能删除"))
		return
	}
	if err := d.app.Store.RemoveGroup(name); err != nil {
		d.toastErr(err.Error())
		return
	}
	if d.groupPick == name {
		d.groupPick = ""
	}
	delete(d.expandedGroups, name)
	d.reloadHosts()
	d.settings = d.app.Store.Settings()
	d.toast(fmt.Sprintf(L("已删除分组「%s」，组内主机已移到未分组"), name))
}
