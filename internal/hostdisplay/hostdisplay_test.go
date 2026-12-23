package hostdisplay

import (
	"testing"

	"github.com/wuhen8/fletra/internal/model"
)

func TestProtocolLinesAndAddresses(t *testing.T) {
	telnet := model.HostSummary{Protocol: model.ProtocolTelnet, Address: "127.0.0.1"}
	if Addr(telnet) != "127.0.0.1" || ProtocolLine(telnet) != "Telnet · 127.0.0.1" {
		t.Fatalf("telnet = %q / %q", Addr(telnet), ProtocolLine(telnet))
	}
	ftp := model.HostSummary{Protocol: model.ProtocolFTP, Address: "ftp.example.com", Username: "deploy", Port: 2121}
	if Addr(ftp) != "ftp.example.com:2121" || ProtocolLine(ftp) != "FTP · deploy@ftp.example.com:2121" {
		t.Fatalf("ftp = %q / %q", Addr(ftp), ProtocolLine(ftp))
	}
	serial := model.HostSummary{Protocol: model.ProtocolSerial, SerialPort: "/dev/ttyUSB0",
		SerialBaud: 115200, SerialDataBits: 8, SerialStopBits: 1,
		SerialParity: model.SerialParityNone, SerialFlow: model.SerialFlowHardware}
	if Addr(serial) != "/dev/ttyUSB0" {
		t.Fatalf("serial endpoint = %q", Addr(serial))
	}
	if Login(serial) != "/dev/ttyUSB0" {
		t.Fatalf("serial login = %q", Login(serial))
	}
	ssh := model.HostSummary{Protocol: model.ProtocolSSH, Address: "10.0.0.5", Port: 2222, Username: "root", ProxyJump: "bastion"}
	if Addr(ssh) != "10.0.0.5:2222" || Login(ssh) != "root@10.0.0.5:2222" || ProtocolLine(ssh) != "root@10.0.0.5:2222 · 跳板机 bastion" {
		t.Fatalf("ssh = %q / %q / %q", Addr(ssh), Login(ssh), ProtocolLine(ssh))
	}
}

func TestAuthLabels(t *testing.T) {
	if AuthModeLabel(model.AuthPassword) != "仅密码" || AuthModeLabel(model.AuthAuto) != "自动" {
		t.Fatal("auth mode label mismatch")
	}
	h := model.HostSummary{Protocol: model.ProtocolSSH, CredentialID: "c1"}
	if AuthShort(h) != "凭据" {
		t.Fatalf("auth short = %q", AuthShort(h))
	}
	if got := ResultAuthLabel(model.ConnectResult{Auth: "key", AuthSource: "default"}); got != "密钥 · 默认" {
		t.Fatalf("result auth = %q", got)
	}
	if ShortFingerprint("") == "" || ShortFingerprint("short") != "short" {
		t.Fatal("short fingerprint mismatch")
	}
}
