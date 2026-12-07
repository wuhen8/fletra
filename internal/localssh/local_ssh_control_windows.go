//go:build windows

package localssh

import (
	"errors"

	"github.com/wuhen8/fletra/internal/i18n"
)

func New() (*Control, error) {
	return nil, errors.New(i18n.L("Windows 原生 OpenSSH 不支持 ControlMaster 连接复用，本地终端不会自动打开 SFTP；请把目标添加为主机后使用 SFTP。"))
}
