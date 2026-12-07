package main

import "strings"

// normalizedProtocol maps an empty or unknown value to SSH. New host records
// always carry a concrete protocol; this keeps programmatic inputs predictable.
func normalizedProtocol(v string) string {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case ProtocolTelnet:
		return ProtocolTelnet
	case ProtocolSerial:
		return ProtocolSerial
	case ProtocolFTP:
		return ProtocolFTP
	case ProtocolAgent:
		return ProtocolAgent
	default:
		return ProtocolSSH
	}
}

func protocolOf(h HostSummary) string { return normalizedProtocol(h.Protocol) }

func isSSHProtocol(v string) bool { return normalizedProtocol(v) == ProtocolSSH }
func isFTPProtocol(v string) bool { return normalizedProtocol(v) == ProtocolFTP }
func isAgentProtocol(v string) bool {
	return normalizedProtocol(v) == ProtocolAgent
}

func protocolLabel(v string) string {
	switch normalizedProtocol(v) {
	case ProtocolTelnet:
		return "Telnet"
	case ProtocolSerial:
		return L("串口")
	case ProtocolFTP:
		return "FTP"
	case ProtocolAgent:
		return "Agent"
	default:
		return "SSH"
	}
}

func defaultHostPort(protocol string) int {
	switch normalizedProtocol(protocol) {
	case ProtocolTelnet:
		return 23
	case ProtocolSerial:
		return 0
	case ProtocolFTP:
		return 21
	case ProtocolAgent:
		return 0
	default:
		return 22
	}
}

func validSerialBaud(v int) bool {
	switch v {
	case 1200, 2400, 4800, 9600, 19200, 38400, 57600, 115200, 230400:
		return true
	}
	return false
}

func validSerialDataBits(v int) bool { return v >= 5 && v <= 8 }
func validSerialStopBits(v int) bool { return v == 1 || v == 2 }
func validSerialParity(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case SerialParityNone, SerialParityOdd, SerialParityEven:
		return true
	}
	return false
}
func validSerialFlow(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case SerialFlowNone, SerialFlowHardware, SerialFlowSoftware:
		return true
	}
	return false
}

func serialParityLabel(v string) string {
	switch strings.ToLower(v) {
	case SerialParityOdd:
		return L("奇校验")
	case SerialParityEven:
		return L("偶校验")
	default:
		return L("无校验")
	}
}

func serialFlowLabel(v string) string {
	switch strings.ToLower(v) {
	case SerialFlowHardware:
		return L("硬件 RTS/CTS")
	case SerialFlowSoftware:
		return L("软件 XON/XOFF")
	default:
		return L("无流控")
	}
}

func serialParityValue(label string) string {
	switch label {
	case L("奇校验"):
		return SerialParityOdd
	case L("偶校验"):
		return SerialParityEven
	default:
		return SerialParityNone
	}
}

func serialFlowValue(label string) string {
	switch label {
	case L("硬件 RTS/CTS"):
		return SerialFlowHardware
	case L("软件 XON/XOFF"):
		return SerialFlowSoftware
	default:
		return SerialFlowNone
	}
}

func serialFrameLine(h HostSummary) string {
	parity := "N"
	switch h.SerialParity {
	case SerialParityOdd:
		parity = "O"
	case SerialParityEven:
		parity = "E"
	}
	return itoa(h.SerialBaud) + " " + itoa(h.SerialDataBits) + parity + itoa(h.SerialStopBits)
}

func serialSettingsLine(h HostSummary) string {
	return strings.TrimSpace(serialFrameLine(h) + " " + serialFlowLabel(h.SerialFlow))
}

func serialDeviceName(port string) string {
	port = strings.TrimSpace(port)
	if i := strings.LastIndexAny(port, `/\\`); i >= 0 {
		return port[i+1:]
	}
	return port
}

// hostTileDetail is the secondary host-list line for protocol tiles. The tile
// already names the protocol, so repeating "Telnet" or "FTP" only steals room
// from the endpoint; serial paths drop /dev and flow control, which remain in
// the row tooltip and the host editor.
func hostTileDetail(h HostSummary) string {
	switch protocolOf(h) {
	case ProtocolSerial:
		device := serialDeviceName(h.SerialPort)
		if device == "" {
			device = hostAddr(h)
		}
		return device + " · " + serialFrameLine(h)
	case ProtocolAgent:
		return "MQTT · " + hostAddr(h)
	default:
		return hostLogin(h)
	}
}

// sshOnlyIDs drops Telnet/serial hosts from actions that require SSH (batch
// login, command execution, SFTP and orchestration).
func (d *desk) sshOnlyIDs(ids []string) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if h, ok := d.host(id); ok && isSSHProtocol(h.Protocol) {
			out = append(out, id)
		}
	}
	return out
}
