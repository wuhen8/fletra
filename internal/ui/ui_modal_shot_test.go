package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestUIModalShot(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	saveHost(t, d.app, HostInput{Name: "prod-web-1", Address: "10.0.0.11", Port: 22, Username: "deploy", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: "web"})
	d.reloadHosts()
	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)

	d.openNewHost()
	d.hostForm.Name = "prod-db-2"
	d.hostForm.Address = "10.0.0.21"
	d.hostForm.Username = "root"
	frameT(d, tt)
	writeTesterShot(t, "/tmp/ui-modal-host.png", tt)

	d.hostModal = false
	d.credForm = credentialForm{Name: "运维账号", Username: "deploy", AuthMode: AuthPassword, Password: "secret"}
	d.credModal = true
	frameT(d, tt)
	writeTesterShot(t, "/tmp/ui-modal-cred.png", tt)

	d.credModal = false
	d.confirm = confirmState{Open: true, Danger: true, Title: L("删除选中的 2 台主机？"), Message: L("这 2 台主机的连接会立即断开，主机配置和保存的密码会被删除。"), ConfirmLabel: L("删除"), CheckboxLabel: L("同时删除已保存的密码")}
	frameT(d, tt)
	writeTesterShot(t, "/tmp/ui-modal-confirm.png", tt)

	d.confirm = confirmState{}
	d.prompt = promptState{Open: true, Title: L("重命名分组"), Label: L("分组名称"), Value: "web"}
	frameT(d, tt)
	writeTesterShot(t, "/tmp/ui-modal-prompt.png", tt)

	d.prompt = promptState{}
	d.hostKeyCurrent = &hostKeyPromptRequest{address: "10.0.0.11:22", fingerprint: "SHA256:5uYQ0h2n0bK7mZ3fQ8rWc1sT4vX6yL9pA2dG5jH8kM0", keyType: "ssh-ed25519"}
	d.hostKeyModal = true
	frameT(d, tt)
	writeTesterShot(t, "/tmp/ui-modal-hostkey.png", tt)

	d.hostKeyModal = false
	d.hostKeyCurrent = nil
	d.commandsModal = true
	d.commandForm = commandForm{Name: "登录跳板机", Command: "ssh root@10.0.0.1\n{{@enter}}"}
	frameT(d, tt)
	writeTesterShot(t, "/tmp/ui-modal-commands.png", tt)

	d.commandsModal = true
	d.blockSecretPicker = true
	frameT(d, tt)
	writeTesterShot(t, "/tmp/ui-modal-picker.png", tt)

	d.blockSecretPicker = false
	d.commandsModal = false
	d.secretModal = true
	d.secretForm = secretForm{Name: "prod_db_password"}
	frameT(d, tt)
	writeTesterShot(t, "/tmp/ui-modal-secret.png", tt)

	d.secretModal = false
	d.openSettings()
	d.settingsTab = "secrets"
	d.secretForm = secretForm{Name: "prod_db_password", Value: "s3cr3t-value"}
	d.secretModal = true
	frameT(d, tt)
	writeTesterShot(t, "/tmp/ui-modal-secret.png", tt)

	d.secretModal = false
	d.screen = screenOverview
	d.csvModal = true
	frameT(d, tt)
	writeTesterShot(t, "/tmp/ui-modal-csv.png", tt)

	d.csvModal = false
	d.hostForm = hostForm{Protocol: ProtocolAgent, AgentID: "agent-7f3a", Name: "edge-01"}
	d.hostModal = true
	frameT(d, tt)
	writeTesterShot(t, "/tmp/ui-modal-agent.png", tt)

	d.hostModal = false
	d.hostForm = hostForm{}
	d.authModal = true
	d.authHostID = "prod-web-1"
	frameT(d, tt)
	writeTesterShot(t, "/tmp/ui-modal-auth.png", tt)

	d.authModal = false
	d.confirm = confirmState{
		Open:          true,
		Danger:        true,
		Title:         L("关闭 2 个终端"),
		Message:       L("要关闭这 2 个终端吗？正在运行的任务会被终止，未保存的工作可能会丢失。"),
		ConfirmLabel:  L("关闭终端"),
		CheckboxLabel: L("下次不再询问"),
	}
	frameT(d, tt)
	writeTesterShot(t, "/tmp/ui-modal-close-tabs.png", tt)
}
