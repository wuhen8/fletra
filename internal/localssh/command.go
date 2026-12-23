package localssh

import (
	"fmt"
	"path"
	"strconv"
	"strings"
)

// Target is what a shell's ssh command says to connect to. It is a
// one-off target for the local terminal, not a reference to a saved host.
type Target struct {
	Host      string
	User      string
	Port      int
	HasPort   bool
	KeyPath   string
	ProxyJump string
}

// Display renders user@host:port for titles and temporary host names.
func (t Target) Display() string {
	host := t.Host
	if t.HasPort && t.Port != 22 {
		host = fmt.Sprintf("%s:%d", t.Host, t.Port)
	}
	if t.User != "" {
		return t.User + "@" + host
	}
	return host
}

func commandWord(s string) bool {
	return path.Base(strings.TrimSpace(s)) == "ssh"
}

// ParseCommand recognizes an ssh invocation typed into the local terminal and extracts its target.
func ParseCommand(line string) (Target, bool) {
	fields := strings.Fields(strings.TrimSpace(line))
	i := 0
	for i < len(fields) {
		switch fields[i] {
		case "sudo", "command", "exec", "nohup", "time":
			i++
		default:
			goto command
		}
	}
command:
	if i >= len(fields) || !commandWord(fields[i]) {
		return Target{}, false
	}
	i++

	var out Target
	var target string
	for i < len(fields) {
		arg := fields[i]
		if arg == "--" {
			i++
			if i < len(fields) {
				target = fields[i]
			}
			break
		}
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			target = arg
			break
		}
		if arg != "-p" && strings.HasPrefix(arg, "-p") && len(arg) > 2 {
			if n, err := strconv.Atoi(arg[2:]); err == nil && n > 0 && n <= 65535 {
				out.Port, out.HasPort = n, true
			}
			i++
			continue
		}
		if arg != "-l" && strings.HasPrefix(arg, "-l") && len(arg) > 2 {
			out.User = strings.TrimSpace(arg[2:])
			i++
			continue
		}
		if arg != "-i" && strings.HasPrefix(arg, "-i") && len(arg) > 2 {
			out.KeyPath = strings.TrimSpace(arg[2:])
			i++
			continue
		}
		if arg != "-J" && strings.HasPrefix(arg, "-J") && len(arg) > 2 {
			out.ProxyJump = strings.TrimSpace(arg[2:])
			i++
			continue
		}
		switch arg {
		case "-p":
			i++
			if i >= len(fields) {
				return Target{}, false
			}
			if n, err := strconv.Atoi(fields[i]); err == nil && n > 0 && n <= 65535 {
				out.Port, out.HasPort = n, true
			}
		case "-l":
			i++
			if i >= len(fields) {
				return Target{}, false
			}
			out.User = strings.TrimSpace(fields[i])
		case "-i":
			i++
			if i >= len(fields) {
				return Target{}, false
			}
			out.KeyPath = strings.TrimSpace(fields[i])
		case "-J":
			i++
			if i >= len(fields) {
				return Target{}, false
			}
			out.ProxyJump = strings.TrimSpace(fields[i])
		case "-o":
			i++
			if i >= len(fields) {
				return Target{}, false
			}
			applyOption(&out, fields[i])
		default:
			if strings.HasPrefix(arg, "-o") && len(arg) > 2 {
				applyOption(&out, arg[2:])
			} else if optionTakesValue(arg) {
				i++
				if i >= len(fields) {
					return Target{}, false
				}
			}
		}
		i++
	}
	if target == "" {
		return Target{}, false
	}
	if strings.HasPrefix(target, "ssh://") {
		target = strings.TrimPrefix(target, "ssh://")
		if at := strings.LastIndex(target, "@"); at >= 0 {
			if out.User == "" {
				out.User = target[:at]
			}
			target = target[at+1:]
		}
		if host, port, ok := splitHostPort(target); ok {
			target = host
			out.Port, out.HasPort = port, true
		}
	} else if at := strings.LastIndex(target, "@"); at >= 0 {
		if out.User == "" {
			out.User = target[:at]
		}
		target = target[at+1:]
	} else if host, port, ok := splitHostPort(target); ok {
		target = host
		out.Port, out.HasPort = port, true
	}
	target = strings.Trim(strings.TrimSpace(target), "[]\"'")
	if target == "" || strings.ContainsAny(target, " \t") {
		return Target{}, false
	}
	out.Host = target
	return out, true
}

func applyOption(out *Target, option string) {
	key, value, ok := strings.Cut(option, "=")
	if !ok {
		return
	}
	switch strings.ToLower(strings.TrimSpace(key)) {
	case "user":
		out.User = strings.TrimSpace(value)
	case "port":
		if n, err := strconv.Atoi(strings.TrimSpace(value)); err == nil && n > 0 && n <= 65535 {
			out.Port, out.HasPort = n, true
		}
	case "identityfile":
		out.KeyPath = strings.TrimSpace(value)
	case "proxyjump":
		out.ProxyJump = strings.TrimSpace(value)
	}
}

func optionTakesValue(arg string) bool {
	switch arg {
	case "-o", "-i", "-J", "-F", "-L", "-R", "-D", "-W", "-b", "-c",
		"-e", "-m", "-O", "-Q", "-S", "-w", "-E", "-I", "-Y":
		return true
	}
	return false
}

func splitHostPort(s string) (string, int, bool) {
	if strings.HasPrefix(s, "[") {
		end := strings.IndexByte(s, ']')
		if end < 0 {
			return s, 0, false
		}
		host := s[1:end]
		if len(s) == end+1 {
			return host, 0, false
		}
		if s[end+1] != ':' {
			return s, 0, false
		}
		port, err := strconv.Atoi(s[end+2:])
		if err != nil || port < 1 || port > 65535 {
			return s, 0, false
		}
		return host, port, true
	}
	if strings.Count(s, ":") != 1 {
		return s, 0, false
	}
	host, portText, ok := strings.Cut(s, ":")
	if !ok || host == "" {
		return s, 0, false
	}
	port, err := strconv.Atoi(portText)
	if err != nil || port < 1 || port > 65535 {
		return s, 0, false
	}
	return host, port, true
}

func IsExitCommand(line string) bool {
	fields := strings.Fields(strings.TrimSpace(line))
	if len(fields) == 0 {
		return false
	}
	switch fields[0] {
	case "exit", "logout":
		return true
	}
	return false
}
