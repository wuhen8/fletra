package localssh

import "testing"

func TestParseLocalSSHCommand(t *testing.T) {
	cases := []struct {
		line  string
		host  string
		user  string
		port  int
		key   string
		proxy string
		ok    bool
	}{
		{"ssh root@10.0.0.5", "10.0.0.5", "root", 0, "", "", true},
		{"ssh -p 2222 deploy@db.example.com", "db.example.com", "deploy", 2222, "", "", true},
		{"ssh -p2222 deploy@db.example.com", "db.example.com", "deploy", 2222, "", "", true},
		{"ssh -i ~/.ssh/id_ed25519 -J bastion -o StrictHostKeyChecking=no root@10.0.0.5", "10.0.0.5", "root", 0, "~/.ssh/id_ed25519", "bastion", true},
		{"ssh -o User=deploy -o Port=2200 host", "host", "deploy", 2200, "", "", true},
		{"sudo ssh -T git@github.com", "github.com", "git", 0, "", "", true},
		{"/usr/bin/ssh [2001:db8::1]:2200", "2001:db8::1", "", 2200, "", "", true},
		{"ssh ssh://deploy@host.example.com:2200", "host.example.com", "deploy", 2200, "", "", true},
		{"ssh -v host uptime", "host", "", 0, "", "", true},
		{"sshd root@10.0.0.5", "", "", 0, "", "", false},
		{"echo ssh root@10.0.0.5", "", "", 0, "", "", false},
		{"ssh", "", "", 0, "", "", false},
	}
	for _, tc := range cases {
		got, ok := ParseCommand(tc.line)
		if ok != tc.ok {
			t.Fatalf("%q ok=%v want %v", tc.line, ok, tc.ok)
		}
		if !tc.ok {
			continue
		}
		if got.Host != tc.host || got.User != tc.user || got.KeyPath != tc.key || got.ProxyJump != tc.proxy {
			t.Fatalf("%q parsed %+v", tc.line, got)
		}
		if tc.port == 0 {
			if got.HasPort {
				t.Fatalf("%q unexpectedly has port %d", tc.line, got.Port)
			}
		} else if !got.HasPort || got.Port != tc.port {
			t.Fatalf("%q port = %d/%v, want %d", tc.line, got.Port, got.HasPort, tc.port)
		}
	}
}
