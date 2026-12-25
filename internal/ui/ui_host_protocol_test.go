package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
)

func TestHostTileDetailDropsProtocolPrefix(t *testing.T) {
	tests := []struct {
		name string
		host HostSummary
		want string
	}{
		{"ssh", HostSummary{Protocol: ProtocolSSH, Address: "10.0.0.11", Username: "root"}, "root@10.0.0.11"},
		{"telnet", HostSummary{Protocol: ProtocolTelnet, Address: "10.0.0.2", Username: "admin"}, "admin@10.0.0.2"},
		{"ftp", HostSummary{Protocol: ProtocolFTP, Address: "10.0.0.30", Username: "ftp"}, "ftp@10.0.0.30"},
		{"serial", HostSummary{Protocol: ProtocolSerial, SerialPort: "/dev/tty.usbserial-210", SerialBaud: 115200, SerialDataBits: 8, SerialStopBits: 1, SerialParity: SerialParityNone, SerialFlow: SerialFlowHardware}, "tty.usbserial-210 · 115200 8N1"},
		{"windows serial", HostSummary{Protocol: ProtocolSerial, SerialPort: "COM3", SerialBaud: 115200, SerialDataBits: 8, SerialStopBits: 1, SerialParity: SerialParityNone, SerialFlow: SerialFlowNone}, "COM3 · 115200 8N1"},
		{"agent", HostSummary{Protocol: ProtocolAgent, Address: "10.0.0.47"}, "MQTT · 10.0.0.47"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			if got := hostTileDetail(tc.host); got != tc.want {
				t.Fatalf("hostTileDetail = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestHostProtocolIconsAreDistinct(t *testing.T) {
	protocols := []string{ProtocolSSH, ProtocolTelnet, ProtocolSerial, ProtocolFTP, ProtocolAgent}
	seen := map[*ui.SVG]string{}
	for _, protocol := range protocols {
		icon := hostProtocolIcon(protocol)
		if icon == nil {
			t.Fatalf("no icon for %s", protocol)
		}
		if prev, ok := seen[icon]; ok {
			t.Fatalf("%s and %s share an icon", prev, protocol)
		}
		seen[icon] = protocol
	}
}

func TestBottomHostsListShowsProtocolDetails(t *testing.T) {
	d := newTestDesk(t)
	defer d.app.Close()
	saveTestHost(t, d, HostInput{Name: "prod-web-01", Address: "10.0.0.11", Port: 22, Username: "root", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: "prod"})
	saveTestHost(t, d, HostInput{Name: "core-sw-01", Protocol: ProtocolTelnet, Address: "10.0.0.2", Port: 23, AuthMode: AuthAuto, Group: "prod"})
	saveTestHost(t, d, HostInput{Name: "serial-console", Protocol: ProtocolSerial, SerialPort: "/dev/tty.usbserial-210", SerialBaud: 115200, SerialDataBits: 8, SerialStopBits: 1, SerialParity: SerialParityNone, SerialFlow: SerialFlowNone, Group: "prod"})
	saveTestHost(t, d, HostInput{Name: "backup-ftp", Protocol: ProtocolFTP, Address: "10.0.0.30", Port: 21, Username: "ftp", AuthMode: AuthPassword, Password: "x", PasswordChanged: true, Group: "prod"})
	d.reloadHosts()
	d.goHome()
	d.bottomPanel = bottomPanelHosts
	tt := ui.NewTester(d.rootView, 1358, 855)
	frameT(d, tt)
	for _, label := range []string{"prod-web-01", "root@10.0.0.11", "core-sw-01", "10.0.0.2", "serial-console", "tty.usbserial-210 · 115200 8N1", "backup-ftp", "ftp@10.0.0.30", "SSH · 未连接", "Telnet · 未连接", "串口 · 未连接", "FTP · 未连接"} {
		rect, ok := tt.Find(label)
		if !ok {
			t.Fatalf("bottom host list label %q not found; labels: %v", label, tt.Texts())
		}
		if rect.W < 20 || rect.H < 10 {
			t.Fatalf("bottom host list label %q too small: %+v", label, rect)
		}
	}
}
