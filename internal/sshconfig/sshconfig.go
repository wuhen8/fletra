package sshconfig

import (
	"bufio"
	"fmt"
	"os"
	"os/user"
	"path"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/wuhen8/fletra/internal/i18n"
)

// SSHConfigHost is one concrete Host entry from ssh_config, after applying
// wildcard/default blocks and expanding the common % tokens.
type SSHConfigHost struct {
	Alias           string
	HostName        string
	User            string
	Port            int
	IdentityFile    string
	CertificateFile string
	ProxyJump       string
	// ProxyCommand is imported but never executed until the user confirms it
	// in the host editor.
	ProxyCommand      string
	KeepAliveInterval int
	KeepAliveCountMax int
	KeepAliveDisabled bool
	Warnings          []string
	Source            string
	Line              int
}

// SSHConfigImport is the result of reading an ssh_config file.
type SSHConfigImport struct {
	Path     string
	Hosts    []SSHConfigHost
	Warnings []string
}

type sshConfigBlock struct {
	patterns []string
	values   map[string]string
	source   string
	line     int
}

// ParseSSHConfig reads OpenSSH's config syntax and returns concrete host
// aliases. It applies Include, wildcard blocks, first-value-wins and the
// usual HostName/User/Port/IdentityFile/CertificateFile directives. ProxyJump
// is imported and used; ProxyCommand is imported but stays disabled until the
// user confirms it in the host editor.
func ParseSSHConfig(path string) (SSHConfigImport, error) {
	expanded := expandHome(path)
	abs, err := filepath.Abs(expanded)
	if err != nil {
		abs = expanded
	}
	if _, err := os.Stat(abs); err != nil {
		return SSHConfigImport{}, fmt.Errorf("%s: %w", i18n.L("读取 SSH 配置失败"), err)
	}
	var blocks []*sshConfigBlock
	var warnings []string
	if err := readSSHConfig(abs, map[string]bool{}, &blocks, &warnings); err != nil {
		return SSHConfigImport{}, err
	}

	aliases := concreteSSHAliases(blocks)
	hosts := make([]SSHConfigHost, 0, len(aliases))
	for _, a := range aliases {
		hc := SSHConfigHost{Alias: a.alias, Source: a.source, Line: a.line}
		seen := map[string]bool{}
		for _, b := range blocks {
			if !sshBlockMatches(b.patterns, hc.Alias) {
				continue
			}
			for key, val := range b.values {
				if seen[key] {
					continue
				}
				seen[key] = true
				switch key {
				case "hostname":
					hc.HostName = expandSSHValue(val, hc.Alias, localSSHUser(), "")
				case "user":
					hc.User = expandSSHValue(val, hc.Alias, localSSHUser(), "")
				case "port":
					if n, err := strconv.Atoi(val); err == nil && n > 0 && n <= 65535 {
						hc.Port = n
					} else {
						hc.Warnings = append(hc.Warnings, i18n.L("端口无效，已使用 22：")+val)
					}
				case "identityfile":
					hc.IdentityFile = expandSSHPath(val, hc.Alias, hc.User)
				case "certificatefile":
					hc.CertificateFile = expandSSHPath(val, hc.Alias, hc.User)
				case "proxyjump":
					if !strings.EqualFold(val, "none") && strings.TrimSpace(val) != "" {
						hc.ProxyJump = val
					}
				case "proxycommand":
					if !strings.EqualFold(val, "none") && strings.TrimSpace(val) != "" {
						hc.ProxyCommand = val
					}
				case "serveraliveinterval":
					if seconds, ok := parseSSHSeconds(val); ok {
						hc.KeepAliveInterval = seconds
						hc.KeepAliveDisabled = seconds == 0
					} else {
						hc.Warnings = append(hc.Warnings, i18n.L("ServerAliveInterval 无效，已忽略：")+val)
					}
				case "serveralivecountmax":
					if count, err := strconv.Atoi(strings.TrimSpace(val)); err == nil && count >= 0 {
						hc.KeepAliveCountMax = count
					} else {
						hc.Warnings = append(hc.Warnings, i18n.L("ServerAliveCountMax 无效，已忽略：")+val)
					}
				}
			}
		}
		if hc.HostName == "" {
			hc.HostName = hc.Alias
		}
		if hc.Port == 0 {
			hc.Port = 22
		}
		if hc.User == "" {
			hc.User = localSSHUser()
		}
		if hc.IdentityFile != "" {
			hc.IdentityFile = expandSSHPath(hc.IdentityFile, hc.HostName, hc.User)
		}
		if hc.CertificateFile != "" {
			hc.CertificateFile = expandSSHPath(hc.CertificateFile, hc.HostName, hc.User)
		}
		if hc.IdentityFile != "" {
			if _, err := os.Stat(hc.IdentityFile); err != nil {
				hc.Warnings = append(hc.Warnings, i18n.L("私钥文件不存在：")+hc.IdentityFile)
			}
		}
		if hc.CertificateFile != "" {
			if _, err := os.Stat(hc.CertificateFile); err != nil {
				hc.Warnings = append(hc.Warnings, i18n.L("证书文件不存在：")+hc.CertificateFile)
			}
		}
		if hc.ProxyJump != "" && hc.ProxyCommand != "" {
			// OpenSSH gives ProxyJump precedence when both are present.
			// Mirror that instead of importing a route the client would not use.
			hc.Warnings = append(hc.Warnings, i18n.L("ProxyJump 与 ProxyCommand 同时存在，已按 OpenSSH 规则使用 ProxyJump"))
			hc.ProxyCommand = ""
		}
		hosts = append(hosts, hc)
	}
	for _, hc := range hosts {
		for _, warning := range hc.Warnings {
			warnings = append(warnings, hc.Alias+"："+warning)
		}
	}
	if len(hosts) == 0 {
		warnings = append(warnings, i18n.L("没有找到可导入的具体 Host；Host *、通配符块不会作为主机导入"))
	}
	return SSHConfigImport{Path: abs, Hosts: hosts, Warnings: warnings}, nil
}

func readSSHConfig(filename string, seen map[string]bool, blocks *[]*sshConfigBlock, warnings *[]string) error {
	abs, err := filepath.Abs(filename)
	if err != nil {
		abs = filename
	}
	if seen[abs] {
		return nil
	}
	seen[abs] = true
	f, err := os.Open(abs)
	if err != nil {
		return err
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	sc.Buffer(make([]byte, 0, 64*1024), 1024*1024)
	var current *sshConfigBlock
	var global *sshConfigBlock
	skipping := false
	lineNo := 0
	for sc.Scan() {
		lineNo++
		raw := strings.TrimSpace(stripSSHComment(sc.Text()))
		if raw == "" {
			continue
		}
		key, val := splitSSHDirective(raw)
		switch key {
		case "host":
			skipping = false
			patterns := splitSSHFields(val)
			if len(patterns) == 0 {
				current = nil
				continue
			}
			current = &sshConfigBlock{patterns: patterns, values: map[string]string{}, source: abs, line: lineNo}
			*blocks = append(*blocks, current)
		case "match":
			*warnings = append(*warnings, fmt.Sprintf(i18n.L("%s:%d 的 Match 条件未导入"), abs, lineNo))
			current = nil
			skipping = true
		case "include":
			if current != nil {
				*warnings = append(*warnings, fmt.Sprintf(i18n.L("%s:%d 在 Host 块内 Include，已按顶层配置读取"), abs, lineNo))
			}
			dir := filepath.Dir(abs)
			for _, pattern := range splitSSHFields(val) {
				p := expandHome(expandSSHValue(pattern, "", "", ""))
				if !filepath.IsAbs(p) {
					p = filepath.Join(dir, p)
				}
				matches, _ := filepath.Glob(p)
				sort.Strings(matches)
				for _, m := range matches {
					if err := readSSHConfig(m, seen, blocks, warnings); err != nil {
						*warnings = append(*warnings, fmt.Sprintf(i18n.L("Include %s 读取失败：%v"), m, err))
					}
				}
			}
		default:
			if skipping {
				continue
			}
			if current != nil {
				if _, exists := current.values[key]; !exists {
					current.values[key] = val
				}
				continue
			}
			// A directive outside a Host block is a global default. Keep it
			// as an early Host * block so first-value-wins works.
			if global == nil {
				global = &sshConfigBlock{patterns: []string{"*"}, values: map[string]string{}, source: abs, line: lineNo}
				*blocks = append(*blocks, global)
			}
			if _, exists := global.values[key]; !exists {
				global.values[key] = val
			}
		}
	}
	return sc.Err()
}

func stripSSHComment(s string) string {
	var quote rune
	for i, r := range s {
		if quote != 0 {
			if r == quote {
				quote = 0
			}
			continue
		}
		if r == '\'' || r == '"' {
			quote = r
			continue
		}
		if r == '#' {
			return s[:i]
		}
	}
	return s
}

func splitSSHDirective(s string) (string, string) {
	if i := strings.IndexByte(s, '='); i >= 0 {
		return strings.ToLower(strings.TrimSpace(s[:i])), trimSSHValue(s[i+1:])
	}
	i := strings.IndexAny(s, " \t")
	if i < 0 {
		return strings.ToLower(s), ""
	}
	return strings.ToLower(strings.TrimSpace(s[:i])), trimSSHValue(s[i+1:])
}

func trimSSHValue(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && ((s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'')) {
		s = s[1 : len(s)-1]
	}
	return strings.TrimSpace(s)
}

func splitSSHFields(s string) []string {
	var out []string
	var b strings.Builder
	var quote rune
	flush := func() {
		if b.Len() > 0 {
			out = append(out, b.String())
			b.Reset()
		}
	}
	for _, r := range s {
		if quote != 0 {
			if r == quote {
				quote = 0
			} else {
				b.WriteRune(r)
			}
			continue
		}
		switch r {
		case '\'', '"':
			quote = r
		case ' ', '\t':
			flush()
		default:
			b.WriteRune(r)
		}
	}
	flush()
	return out
}

func sshBlockMatches(patterns []string, alias string) bool {
	// OpenSSH matches Host patterns case-insensitively, while the alias
	// itself keeps its original spelling in config.json.
	alias = strings.ToLower(alias)
	positive := false
	for _, p := range patterns {
		neg := strings.HasPrefix(p, "!")
		p = strings.ToLower(strings.TrimPrefix(p, "!"))
		matched, _ := path.Match(p, alias)
		if neg && matched {
			return false
		}
		if !neg && matched {
			positive = true
		}
	}
	return positive
}

type sshAlias struct {
	alias  string
	source string
	line   int
}

func concreteSSHAliases(blocks []*sshConfigBlock) []sshAlias {
	seen := map[string]bool{}
	var out []sshAlias
	for _, b := range blocks {
		for _, p := range b.patterns {
			if strings.HasPrefix(p, "!") || p == "" || p == "*" {
				continue
			}
			if strings.ContainsAny(p, "*?[") || strings.Contains(p, "%") {
				continue
			}
			if seen[p] {
				continue
			}
			seen[p] = true
			out = append(out, sshAlias{alias: p, source: b.source, line: b.line})
		}
	}
	return out
}

func LocalSSHUser() string {
	if u, err := user.Current(); err == nil && u.Username != "" {
		return u.Username
	}
	if v := os.Getenv("USER"); v != "" {
		return v
	}
	return os.Getenv("USERNAME")
}

func localSSHUser() string {
	return LocalSSHUser()
}

// parseSSHSeconds accepts OpenSSH's time syntax: a bare number of seconds or
// a Go duration such as 1m30s. Negative and fractional-second values are not
// useful for keepalive and are treated as invalid.
func parseSSHSeconds(value string) (int, bool) {
	value = strings.ToLower(strings.TrimSpace(value))
	if value == "" {
		return 0, false
	}
	if seconds, err := strconv.Atoi(value); err == nil {
		if seconds < 0 || seconds > 86400 {
			return 0, false
		}
		return seconds, true
	}
	duration, err := time.ParseDuration(value)
	if err != nil || duration < 0 || duration%time.Second != 0 {
		return 0, false
	}
	seconds := int(duration / time.Second)
	if seconds > 86400 {
		return 0, false
	}
	return seconds, true
}

func expandHome(p string) string {
	if p == "" {
		return ""
	}
	if p == "~" {
		home, _ := os.UserHomeDir()
		return home
	}
	if strings.HasPrefix(p, "~/") || (runtime.GOOS == "windows" && strings.HasPrefix(p, `~\`)) {
		home, _ := os.UserHomeDir()
		return filepath.Join(home, p[2:])
	}
	return p
}

func expandSSHValue(v, alias, username, hostname string) string {
	home, _ := os.UserHomeDir()
	if hostname == "" {
		hostname = alias
	}
	if username == "" {
		username = localSSHUser()
	}
	r := strings.NewReplacer(
		"%%", "%",
		"%d", home,
		"%h", hostname,
		"%n", alias,
		"%r", localSSHUser(),
		"%u", username,
	)
	return r.Replace(v)
}

func expandSSHPath(v, alias, username string) string {
	v = trimSSHValue(v)
	v = expandSSHValue(v, alias, username, alias)
	v = expandHome(v)
	if v != "" && !filepath.IsAbs(v) && !strings.HasPrefix(v, "~/") {
		if home, err := os.UserHomeDir(); err == nil {
			v = filepath.Join(home, v)
		}
	}
	return v
}
