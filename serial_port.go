package main

import "github.com/wuhen8/fletra/internal/serialport"

// Compatibility layer for the serial device implementations.

type serialPort = serialport.Port

type serialControlLine = serialport.ControlLine

const (
	serialLineDTR = serialport.LineDTR
	serialLineRTS = serialport.LineRTS
)

func serialPortCandidates() []string { return serialport.Candidates() }

func openSerialDevice(device string, host HostConfig) (serialPort, error) {
	return serialport.Open(device, host)
}
