package main

import "github.com/wuhen8/fletra/internal/hostproto"

// Compatibility shims while the root package is being split. UI code keeps its
// existing protocol helper names; the implementation lives in internal/hostproto.

func normalizedProtocol(v string) string { return hostproto.NormalizeProtocol(v) }

func protocolOf(h HostSummary) string { return hostproto.ProtocolOf(h) }

func isSSHProtocol(v string) bool { return hostproto.IsSSH(v) }

func isFTPProtocol(v string) bool { return hostproto.IsFTP(v) }

func isAgentProtocol(v string) bool { return hostproto.IsAgent(v) }

func protocolLabel(v string) string { return hostproto.Label(v) }

func defaultHostPort(protocol string) int { return hostproto.DefaultPort(protocol) }

func validSerialBaud(v int) bool { return hostproto.ValidSerialBaud(v) }

func validSerialDataBits(v int) bool { return hostproto.ValidSerialDataBits(v) }

func validSerialStopBits(v int) bool { return hostproto.ValidSerialStopBits(v) }

func validSerialParity(v string) bool { return hostproto.ValidSerialParity(v) }

func validSerialFlow(v string) bool { return hostproto.ValidSerialFlow(v) }

func serialParityLabel(v string) string { return hostproto.SerialParityLabel(v) }

func serialFlowLabel(v string) string { return hostproto.SerialFlowLabel(v) }

func serialParityValue(label string) string { return hostproto.SerialParityValue(label) }

func serialFlowValue(label string) string { return hostproto.SerialFlowValue(label) }

func serialFrameLine(h HostSummary) string { return hostproto.SerialFrameLine(h) }

func serialSettingsLine(h HostSummary) string { return hostproto.SerialSettingsLine(h) }

func serialDeviceName(port string) string { return hostproto.SerialDeviceName(port) }

// hostTileDetail is the secondary host-list line for protocol tiles.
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

// sshOnlyIDs drops Telnet/serial hosts from actions that require SSH.
func (d *desk) sshOnlyIDs(ids []string) []string {
	out := make([]string, 0, len(ids))
	for _, id := range ids {
		if h, ok := d.host(id); ok && isSSHProtocol(h.Protocol) {
			out = append(out, id)
		}
	}
	return out
}
