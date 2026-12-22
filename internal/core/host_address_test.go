package core

import "testing"

func TestHostAddress(t *testing.T) {
	cases := []struct {
		host HostConfig
		want string
	}{
		{HostConfig{Address: "example.com", Port: 2222, Protocol: ProtocolSSH}, "example.com:2222"},
		{HostConfig{Address: "example.com", Protocol: ProtocolTelnet}, "example.com:23"},
		{HostConfig{Address: " 127.0.0.1 ", Port: 22}, "127.0.0.1:22"},
		{HostConfig{Address: "[::1]", Port: 22}, "[::1]:22"},
	}
	for _, tc := range cases {
		if got := hostAddress(tc.host); got != tc.want {
			t.Fatalf("hostAddress(%+v) = %q, want %q", tc.host, got, tc.want)
		}
	}
}
