package hostproto

import (
	"strconv"
	"strings"

	"github.com/wuhen8/fletra/internal/i18n"
	"github.com/wuhen8/fletra/internal/model"
)

// NormalizeProtocol maps an empty or unknown value to SSH. New host records
// always carry a concrete protocol; this keeps programmatic inputs predictable.
func NormalizeProtocol(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case model.ProtocolTelnet:
		return model.ProtocolTelnet
	case model.ProtocolSerial:
		return model.ProtocolSerial
	case model.ProtocolFTP:
		return model.ProtocolFTP
	case model.ProtocolAgent:
		return model.ProtocolAgent
	default:
		return model.ProtocolSSH
	}
}

func ProtocolOf(h model.HostSummary) string { return NormalizeProtocol(h.Protocol) }

func IsSSH(v string) bool { return NormalizeProtocol(v) == model.ProtocolSSH }
func IsFTP(v string) bool { return NormalizeProtocol(v) == model.ProtocolFTP }
func IsAgent(v string) bool {
	return NormalizeProtocol(v) == model.ProtocolAgent
}

func Label(v string) string {
	switch NormalizeProtocol(v) {
	case model.ProtocolTelnet:
		return "Telnet"
	case model.ProtocolSerial:
		return i18n.L("串口")
	case model.ProtocolFTP:
		return "FTP"
	case model.ProtocolAgent:
		return "Agent"
	default:
		return "SSH"
	}
}

func DefaultPort(protocol string) int {
	switch NormalizeProtocol(protocol) {
	case model.ProtocolTelnet:
		return 23
	case model.ProtocolSerial:
		return 0
	case model.ProtocolFTP:
		return 21
	case model.ProtocolAgent:
		return 0
	default:
		return 22
	}
}

func ValidSerialBaud(v int) bool {
	switch v {
	case 1200, 2400, 4800, 9600, 19200, 38400, 57600, 115200, 230400:
		return true
	}
	return false
}

func ValidSerialDataBits(v int) bool { return v >= 5 && v <= 8 }
func ValidSerialStopBits(v int) bool { return v == 1 || v == 2 }
func ValidSerialParity(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case model.SerialParityNone, model.SerialParityOdd, model.SerialParityEven:
		return true
	}
	return false
}
func ValidSerialFlow(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case model.SerialFlowNone, model.SerialFlowHardware, model.SerialFlowSoftware:
		return true
	}
	return false
}

func SerialParityLabel(v string) string {
	switch strings.ToLower(v) {
	case model.SerialParityOdd:
		return i18n.L("奇校验")
	case model.SerialParityEven:
		return i18n.L("偶校验")
	default:
		return i18n.L("无校验")
	}
}

func SerialFlowLabel(v string) string {
	switch strings.ToLower(v) {
	case model.SerialFlowHardware:
		return i18n.L("硬件 RTS/CTS")
	case model.SerialFlowSoftware:
		return i18n.L("软件 XON/XOFF")
	default:
		return i18n.L("无流控")
	}
}

func SerialParityValue(label string) string {
	switch label {
	case i18n.L("奇校验"):
		return model.SerialParityOdd
	case i18n.L("偶校验"):
		return model.SerialParityEven
	default:
		return model.SerialParityNone
	}
}

func SerialFlowValue(label string) string {
	switch label {
	case i18n.L("硬件 RTS/CTS"):
		return model.SerialFlowHardware
	case i18n.L("软件 XON/XOFF"):
		return model.SerialFlowSoftware
	default:
		return model.SerialFlowNone
	}
}

func SerialFrameLine(h model.HostSummary) string {
	parity := "N"
	switch h.SerialParity {
	case model.SerialParityOdd:
		parity = "O"
	case model.SerialParityEven:
		parity = "E"
	}
	return strconv.Itoa(h.SerialBaud) + " " + strconv.Itoa(h.SerialDataBits) + parity + strconv.Itoa(h.SerialStopBits)
}

func SerialSettingsLine(h model.HostSummary) string {
	return strings.TrimSpace(SerialFrameLine(h) + " " + SerialFlowLabel(h.SerialFlow))
}

func SerialDeviceName(port string) string {
	port = strings.TrimSpace(port)
	if i := strings.LastIndexAny(port, `/\\`); i >= 0 {
		return port[i+1:]
	}
	return port
}
