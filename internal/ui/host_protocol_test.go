package ui

import (
	"bytes"
	"context"
	"io"
	"net"
	"strings"
	"testing"
	"time"

	"github.com/wuhen8/fletra/internal/hostdisplay"

	"github.com/egoist/mygo/ui"
	"github.com/wuhen8/fletra/internal/core"
	"github.com/wuhen8/fletra/internal/hostproto"
)

func saveTestHost(t *testing.T, d *desk, in HostInput) HostSummary {
	t.Helper()
	out, err := NewHosts(d.app).Save(in)
	if err != nil {
		t.Fatalf("Save(%+v): %v", in, err)
	}
	return out
}

func TestHostProtocolDefaultsAndSerialValidation(t *testing.T) {
	d := newTestDesk(t)
	telnet := saveTestHost(t, d, HostInput{
		Name: "console", Protocol: ProtocolTelnet, Address: "127.0.0.1", AuthMode: AuthAuto,
	})
	if telnet.Protocol != ProtocolTelnet || telnet.Port != 23 {
		t.Fatalf("telnet summary = %+v", telnet)
	}
	if strings.TrimSpace(telnet.AuthLabel) != "Telnet" {
		t.Fatalf("telnet auth label = %q", telnet.AuthLabel)
	}
	if hostdisplay.ProtocolLine(telnet) != "Telnet · 127.0.0.1" {
		t.Fatalf("telnet line = %q", hostdisplay.ProtocolLine(telnet))
	}

	ftp := saveTestHost(t, d, HostInput{
		Name: "files", Protocol: ProtocolFTP, Address: "ftp.example.com", AuthMode: AuthAuto,
		Username: "deploy",
	})
	if ftp.Protocol != ProtocolFTP || ftp.Port != 21 || ftp.Username != "deploy" {
		t.Fatalf("ftp summary = %+v", ftp)
	}
	if hostdisplay.Addr(ftp) != "ftp.example.com" || hostdisplay.ProtocolLine(ftp) != "FTP · deploy@ftp.example.com" {
		t.Fatalf("ftp display = %q / %q", hostdisplay.Addr(ftp), hostdisplay.ProtocolLine(ftp))
	}
	if strings.TrimSpace(ftp.AuthLabel) != "FTP" {
		t.Fatalf("ftp auth label = %q", ftp.AuthLabel)
	}

	serial := saveTestHost(t, d, HostInput{
		Name: "board", Protocol: ProtocolSerial, SerialPort: "/dev/ttyUSB0",
		SerialBaud: 115200, SerialDataBits: 8, SerialStopBits: 1,
		SerialParity: SerialParityNone, SerialFlow: SerialFlowHardware,
	})
	if serial.Protocol != ProtocolSerial || serial.Port != 0 || serial.SerialBaud != 115200 {
		t.Fatalf("serial summary = %+v", serial)
	}
	if hostdisplay.Addr(serial) != "/dev/ttyUSB0" {
		t.Fatalf("serial endpoint = %q", hostdisplay.Addr(serial))
	}
	if hostproto.SerialSettingsLine(serial) != "115200 8N1 "+hostproto.SerialFlowLabel(SerialFlowHardware) {
		t.Fatalf("serial settings = %q", hostproto.SerialSettingsLine(serial))
	}

	hc, err := d.app.Store.Host(serial.ID)
	if err != nil {
		t.Fatal(err)
	}
	if hc.Protocol != ProtocolSerial || hc.SerialPort != "/dev/ttyUSB0" || hc.SerialFlow != SerialFlowHardware {
		t.Fatalf("stored serial host = %+v", hc)
	}

	if _, err := NewHosts(d.app).Save(HostInput{
		Protocol: ProtocolSerial, SerialBaud: 115200, SerialDataBits: 8, SerialStopBits: 1,
	}); err == nil {
		t.Fatal("serial host without a device was accepted")
	}
	if _, err := NewHosts(d.app).Save(HostInput{
		Protocol: ProtocolSerial, SerialPort: "/dev/ttyUSB0", SerialBaud: 12345,
	}); err == nil {
		t.Fatal("unsupported baud rate was accepted")
	}
}

func TestTelnetTerminalNegotiatesAndCarriesData(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	accepted := make(chan net.Conn, 1)
	go func() {
		c, err := ln.Accept()
		if err == nil {
			accepted <- c
		}
	}()

	d := newTestDesk(t)
	h := core.NewHub(d.app.Store)
	defer h.DisconnectAll()
	port := ln.Addr().(*net.TCPAddr).Port
	host := saveTestHost(t, d, HostInput{Name: "telnet", Protocol: ProtocolTelnet, Address: "127.0.0.1", Port: port})

	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	info, err := h.OpenTerminal(ctx, host.ID, 80, 24)
	if err != nil {
		t.Fatal(err)
	}
	term, err := h.Terminal(info.ShellID)
	if err != nil {
		t.Fatal(err)
	}
	output := make(chan string, 4)
	backlog := term.AttachOutput(func(data []byte) {
		select {
		case output <- string(data):
		default:
		}
	})
	if len(backlog) != 0 {
		t.Fatalf("unexpected backlog: %q", backlog)
	}
	closed := make(chan string, 1)
	term.SetClosed(func(reason string) { closed <- reason })

	server := <-accepted
	defer server.Close()
	_ = server.SetDeadline(time.Now().Add(5 * time.Second))
	initial := make([]byte, 30)
	if _, err := io.ReadFull(server, initial); err != nil {
		t.Fatalf("initial negotiation: %v", err)
	}
	if !bytes.Contains(initial, []byte{telnetIAC, telnetWILL, telnetOptTTYPE}) ||
		!bytes.Contains(initial, []byte{telnetIAC, telnetWILL, telnetOptNAWS}) ||
		!bytes.Contains(initial, []byte{telnetIAC, telnetDO, telnetOptECHO}) {
		t.Fatalf("initial negotiation = % x", initial)
	}

	// Ask for a terminal type and confirm the client answers with xterm.
	_, _ = server.Write([]byte{telnetIAC, telnetDO, telnetOptTTYPE, telnetIAC, telnetSB, telnetOptTTYPE, 1, telnetIAC, telnetSE})
	reply := readUntil(t, server, []byte("xterm-256color"))
	if !bytes.Contains(reply, []byte{telnetSB, telnetOptTTYPE, 0}) {
		t.Fatalf("terminal-type reply = % x", reply)
	}

	_, _ = server.Write([]byte("login: "))
	select {
	case got := <-output:
		if !strings.Contains(got, "login: ") {
			t.Fatalf("output = %q", got)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for Telnet output")
	}

	if err := term.Write([]byte("hello\r")); err != nil {
		t.Fatal(err)
	}
	input := make([]byte, 6)
	if _, err := io.ReadFull(server, input); err != nil {
		t.Fatalf("input read: %v", err)
	}
	if string(input) != "hello\r" {
		t.Fatalf("input = %q", input)
	}

	if err := term.Resize(120, 40); err != nil {
		t.Fatal(err)
	}
	naws := make([]byte, 9)
	if _, err := io.ReadFull(server, naws); err != nil {
		t.Fatalf("NAWS read: %v", err)
	}
	if !bytes.Equal(naws, []byte{telnetIAC, telnetSB, telnetOptNAWS, 0, 120, 0, 40, telnetIAC, telnetSE}) {
		t.Fatalf("NAWS = % x", naws)
	}

	if !h.Status(host.ID).Connected {
		t.Fatal("Telnet host is not reported connected")
	}
	term.Close()
	select {
	case <-closed:
	case <-time.After(2 * time.Second):
		t.Fatal("close callback did not run")
	}
	if !term.Closed() {
		t.Fatal("terminal still open")
	}
}

func readUntil(t *testing.T, conn net.Conn, marker []byte) []byte {
	t.Helper()
	var got []byte
	buf := make([]byte, 4096)
	for len(got) < 65536 {
		n, err := conn.Read(buf)
		if n > 0 {
			got = append(got, buf[:n]...)
		}
		if bytes.Contains(got, marker) {
			return got
		}
		if err != nil {
			t.Fatalf("read until %q: %v (got % x)", marker, err, got)
		}
	}
	t.Fatalf("marker %q not found", marker)
	return nil
}

func TestHostEditorSwitchesProtocolFields(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	d.openNewHost()
	if d.hostForm.Protocol != ProtocolSSH || d.hostForm.Port != "22" {
		t.Fatalf("new host defaults = %+v", d.hostForm)
	}
	d.hostForm.Protocol = ProtocolFTP
	d.hostForm.Address = "ftp.example.com"
	d.hostForm.Port = "21"
	d.hostForm.Username = "deploy"
	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	if !tt.HasText("FTP 为明文协议，使用被动模式，仅提供文件管理。") || !tt.HasText("用户名") || !tt.HasText("端口") {
		t.Fatalf("FTP fields missing from host editor: %v", tt.Texts())
	}
	if tt.HasText("登录凭据") || tt.HasText("SSH 证书（可选）") || tt.HasText("跳板机（可选）") {
		t.Fatalf("SSH-only fields shown for FTP host")
	}
	d.hostForm.Protocol = ProtocolSerial
	d.hostForm.Address = ""
	d.hostForm.Port = ""
	d.hostForm.SerialPort = "/dev/ttyUSB0"
	d.hostForm.SerialBaud = "115200"
	d.hostForm.SerialDataBits = "8"
	d.hostForm.SerialStopBits = "1"
	d.hostForm.SerialParity = SerialParityNone
	d.hostForm.SerialFlow = SerialFlowNone
	tt = ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	if !tt.HasText("串口设备") || !tt.HasText("波特率") || !tt.HasText("流控") {
		t.Fatalf("serial fields missing from host editor: %v", tt.Texts())
	}
	if tt.HasText("登录凭据") || tt.HasText("SSH 证书（可选）") {
		t.Fatalf("SSH-only fields shown for serial host")
	}
}

func TestFTPHostUsesFileWorkspace(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	h := saveTestHost(t, d, HostInput{
		Name: "files", Protocol: ProtocolFTP, Address: "ftp.example.com", Port: 21,
		Username: "deploy", AuthMode: AuthAuto,
	})
	d.reloadHosts()
	d.openHost(h.ID)
	v := d.prepareSFTPView(h.ID)
	v.filesLoaded = true
	v.filesLoading = false
	v.filesDir = "/"
	v.filesHome = "/"
	v.files = []FileEntry{
		{Name: "hello.txt", Path: "/hello.txt", Size: 4, Mode: "-rw-r--r--", IsDir: false},
		{Name: "docs", Path: "/docs", Mode: "drwxr-xr-x", IsDir: true},
	}
	v.fileAt = -1
	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	if !tt.HasText("远程目录") || !tt.HasText("上传文件夹") {
		t.Fatalf("FTP file workspace missing: %v", tt.Texts())
	}
	if tt.HasText("终端区域") || tt.HasText("打开交互式终端") || tt.HasText("连接主机") || tt.HasText("编辑主机") {
		t.Fatalf("redundant terminal/edit UI shown for FTP host: %v", tt.Texts())
	}
}
