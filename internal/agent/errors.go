package agent

import (
	"errors"

	"github.com/wuhen8/fletra/internal/i18n"
)

var errTerminalClosed = errors.New(i18n.L("终端已关闭"))
