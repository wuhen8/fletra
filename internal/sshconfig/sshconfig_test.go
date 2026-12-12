package sshconfig

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseSSHConfig(t *testing.T) {
	dir := t.TempDir()
	extra := filepath.Join(dir, "extra.conf")
	if err := os.WriteFile(extra, []byte("Host inc\n  HostName inc.example.com\n  User incuser\n  IdentityFile ~/.ssh/id_inc\n"), 0600); err != nil {
		t.Fatal(err)
	}
	main := filepath.Join(dir, "config")
	body := `Include extra.conf

Host prod
  HostName prod.example.com
  User deploy
  Port 2222
  IdentityFile "~/.ssh/id_prod"
  CertificateFile "~/.ssh/id_prod-cert.pub"

Host staging
  HostName %h.internal
  User admin

Host *.internal
  User wildcard

Host *
  User fallback
  IdentityFile ~/.ssh/id_default

Host proxied
  ProxyJump bastion
`
	if err := os.WriteFile(main, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := ParseSSHConfig(main)
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Hosts) != 4 {
		t.Fatalf("hosts = %+v", got.Hosts)
	}
	byAlias := map[string]SSHConfigHost{}
	for _, h := range got.Hosts {
		byAlias[h.Alias] = h
	}
	prod := byAlias["prod"]
	if prod.HostName != "prod.example.com" || prod.User != "deploy" || prod.Port != 2222 {
		t.Fatalf("prod = %+v", prod)
	}
	if !strings.HasSuffix(prod.IdentityFile, filepath.Join(".ssh", "id_prod")) {
		t.Fatalf("prod key = %q", prod.IdentityFile)
	}
	if !strings.HasSuffix(prod.CertificateFile, "id_prod-cert.pub") {
		t.Fatalf("prod cert = %q", prod.CertificateFile)
	}
	staging := byAlias["staging"]
	if staging.HostName != "staging.internal" || staging.User != "admin" || staging.Port != 22 {
		t.Fatalf("staging = %+v", staging)
	}
	if byAlias["inc"].User != "incuser" {
		t.Fatalf("include not applied: %+v", byAlias["inc"])
	}
	if byAlias["proxied"].ProxyJump != "bastion" {
		t.Fatalf("proxyjump not captured: %+v", byAlias["proxied"])
	}
	for _, h := range got.Hosts {
		if h.Alias == "*" || strings.Contains(h.Alias, "*") {
			t.Fatalf("wildcard imported as host: %+v", h)
		}
	}
}

func TestParseSSHConfigKeepAlive(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "config")
	body := `Host tuned
  HostName tuned.example.com
  ServerAliveInterval 45
  ServerAliveCountMax 5

Host off
  HostName off.example.com
  ServerAliveInterval 0

Host minutes
  HostName minutes.example.com
  ServerAliveInterval 1m30s
`
	if err := os.WriteFile(cfg, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := ParseSSHConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	byAlias := map[string]SSHConfigHost{}
	for _, h := range got.Hosts {
		byAlias[h.Alias] = h
	}
	tuned := byAlias["tuned"]
	if tuned.KeepAliveInterval != 45 || tuned.KeepAliveCountMax != 5 || tuned.KeepAliveDisabled {
		t.Fatalf("tuned keepalive = %+v", tuned)
	}
	off := byAlias["off"]
	if off.KeepAliveInterval != 0 || !off.KeepAliveDisabled {
		t.Fatalf("off keepalive = %+v", off)
	}
	minutes := byAlias["minutes"]
	if minutes.KeepAliveInterval != 90 {
		t.Fatalf("minutes keepalive = %+v", minutes)
	}
}

func TestParseSSHConfigProxyCommand(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "config")
	body := `Host command-only
  HostName cmd.example.com
  ProxyCommand ssh -W %h:%p bastion

Host both
  HostName both.example.com
  ProxyJump first
  ProxyCommand ssh -W %h:%p second
`
	if err := os.WriteFile(cfg, []byte(body), 0600); err != nil {
		t.Fatal(err)
	}
	got, err := ParseSSHConfig(cfg)
	if err != nil {
		t.Fatal(err)
	}
	byAlias := map[string]SSHConfigHost{}
	for _, h := range got.Hosts {
		byAlias[h.Alias] = h
	}
	if h := byAlias["command-only"]; h.ProxyCommand != "ssh -W %h:%p bastion" || h.ProxyJump != "" {
		t.Fatalf("command-only = %+v", h)
	}
	if h := byAlias["both"]; h.ProxyJump != "first" || h.ProxyCommand != "" {
		t.Fatalf("both = %+v", h)
	}
	joined := strings.Join(got.Warnings, " ")
	if !strings.Contains(joined, "默认不执行") || !strings.Contains(joined, "使用 ProxyJump") {
		t.Fatalf("warnings = %v", got.Warnings)
	}
}
