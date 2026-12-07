package main

import "testing"

func TestUIHostSerialFormShot(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	d.openNewHost()
	d.hostForm.Name = "调试板"
	d.hostForm.Protocol = ProtocolSerial
	d.hostForm.SerialPort = "/dev/ttyUSB0"
	d.serialPorts = []string{"/dev/ttyUSB0", "/dev/ttyACM0"}
	writeShot(t, "/tmp/ui-host-serial-form.png", d.view, 1358, 855)
}

func TestUIHostTelnetFormShot(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	d.openNewHost()
	d.hostForm.Name = "旧设备 Telnet"
	d.hostForm.Protocol = ProtocolTelnet
	d.hostForm.Address = "10.0.0.30"
	d.hostForm.Port = "23"
	writeShot(t, "/tmp/ui-host-telnet-form.png", d.view, 1358, 855)
}

func TestUIHostSerialConnectedShot(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveTestHost(t, d, HostInput{
		Name: "调试板", Protocol: ProtocolSerial, SerialPort: "/dev/ttyUSB0",
		SerialBaud: 115200, SerialDataBits: 8, SerialStopBits: 1,
		SerialParity: SerialParityNone, SerialFlow: SerialFlowNone,
	})
	d.reloadHosts()
	d.openHost(h.ID)
	ts := d.termFor(h.ID)
	ts.shell = shotTermWriter{}
	ts.emu.Write([]byte("U-Boot 2024.01\r\n=> "))
	d.status[h.ID] = "connected"
	writeShot(t, "/tmp/ui-host-serial.png", d.view, 1358, 855)
}

func TestUIHostTelnetConnectedShot(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveTestHost(t, d, HostInput{
		Name: "旧设备 Telnet", Protocol: ProtocolTelnet, Address: "10.0.0.30", Port: 23,
	})
	d.reloadHosts()
	d.openHost(h.ID)
	ts := d.termFor(h.ID)
	ts.shell = shotTermWriter{}
	ts.emu.Write([]byte("Welcome to legacy appliance\r\nlogin: admin\r\nPassword: "))
	d.status[h.ID] = "connected"
	writeShot(t, "/tmp/ui-host-telnet.png", d.view, 1358, 855)
}
