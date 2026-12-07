//go:build windows

package main

import "errors"

func newLocalSSHControl() (*localSSHControl, error) {
	return nil, errors.New(L("Windows 原生 OpenSSH 不支持 ControlMaster 连接复用，本地终端不会自动打开 SFTP；请把目标添加为主机后使用 SFTP。"))
}
