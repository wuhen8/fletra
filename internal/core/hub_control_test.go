package core

import (
	"strings"
	"testing"
)

func TestLocalSSHTargetBracketsIPv6(t *testing.T) {
	cases := []struct {
		name string
		host HostConfig
		want string
	}{
		{"bare ipv6", HostConfig{Address: "::1", Username: "root"}, "root@[::1]"},
		{"bracketed ipv6", HostConfig{Address: "[2001:db8::1]"}, "[2001:db8::1]"},
		{"hostname", HostConfig{Address: "example.com", Username: "root"}, "root@example.com"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, err := localSSHTarget(tc.host)
			if err != nil {
				t.Fatal(err)
			}
			if got != tc.want {
				t.Fatalf("target = %q, want %q", got, tc.want)
			}
		})
	}
}

func TestLocalSSHTargetRejectsAmbiguousTargets(t *testing.T) {
	cases := []HostConfig{
		{Address: "example.com:2222"},
		{Address: "example.com", Username: "user@example.com"},
		{Address: "example.com", Username: "-oProxyCommand=bad"},
		{Address: "-oProxyCommand=bad"},
		{Address: "host name"},
	}
	for _, host := range cases {
		if got, err := localSSHTarget(host); err == nil {
			t.Fatalf("localSSHTarget(%+v) = %q, want error", host, got)
		}
	}
}

func TestTempCommandArgsReuseControlSocket(t *testing.T) {
	args, err := tempCommandArgs("/tmp/fletra-ctl.sock", HostConfig{Address: "example.com", Port: 2222, Username: "deploy"}, "echo one\necho two")
	if err != nil {
		t.Fatal(err)
	}
	got := strings.Join(args, " ")
	for _, want := range []string{"-S /tmp/fletra-ctl.sock", "-T", "ControlMaster=no", "ControlPath=/tmp/fletra-ctl.sock", "-p 2222", "deploy@example.com", "echo one\necho two"} {
		if !strings.Contains(got, want) {
			t.Fatalf("args = %q, missing %q", got, want)
		}
	}
	if args[len(args)-1] != "echo one\necho two" {
		t.Fatalf("command was split: %q", args)
	}
}
