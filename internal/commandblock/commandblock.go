package commandblock

import (
	"errors"
	"fmt"
	"regexp"
	"strings"
	"time"

	"github.com/wuhen8/fletra/internal/i18n"
	"github.com/wuhen8/fletra/internal/secretname"
)

// Kind is one step in an interactive command block. Text steps
// are written as-is; the other steps only write to the terminal after their
// own conditions are met, so the executor never has to guess when to press
// Enter.
type Kind string

const (
	KindText   Kind = "text"
	KindSecret Kind = "secret"
	KindEnter  Kind = "enter"
	KindWait   Kind = "wait"
	KindExpect Kind = "expect"
	KindKey    Kind = "key"
)

// Action is one parsed step. Pattern is a plain, case-insensitive
// substring: prompts such as "Password:" are data, not regular expressions.
type Action struct {
	Kind     Kind
	Text     string
	Secret   string
	Pattern  string
	Timeout  time.Duration
	Optional bool
	Key      string
	Bytes    []byte
}

var standaloneSecretLinePattern = mustCompile(`^\{\{\s*secret\.([A-Za-z_][A-Za-z0-9_]*)\s*\}\}$`)

func mustCompile(expr string) *regexp.Regexp {
	return regexp.MustCompile(expr)
}

// Parse reads a command block as a sequence of terminal
// input steps. Plain text lines are formatting lines: their newlines are
// deliberately not sent. Every line break that must reach the terminal uses
// {{@enter}}. Escaped delimiters are kept for the text expander.
func Parse(src string) ([]Action, bool, error) {
	src = strings.ReplaceAll(src, "\r\n", "\n")
	lines := strings.Split(src, "\n")
	var actions []Action
	var text strings.Builder
	hasActions := false

	flushText := func() {
		if text.Len() == 0 {
			return
		}
		actions = append(actions, Action{Kind: KindText, Text: text.String()})
		text.Reset()
	}

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if trimmed == "" {
			continue
		}
		action, isAction, err := parseBlockActionLine(trimmed)
		if err != nil {
			return nil, false, err
		}
		if isAction {
			flushText()
			actions = append(actions, action)
			hasActions = true
			continue
		}
		if HasUnescapedActionOpen(trimmed) {
			return nil, false, errors.New(i18n.L("动作占位符必须单独占一行：%s", trimmed))
		}
		text.WriteString(line)
	}
	flushText()
	return actions, hasActions, nil
}

func parseBlockActionLine(trimmed string) (Action, bool, error) {
	// A backslash before the opening braces makes the whole token literal.
	if strings.HasPrefix(trimmed, `\{{`) || strings.HasPrefix(trimmed, `\{\{`) {
		return Action{}, false, nil
	}
	if strings.HasPrefix(trimmed, "{{@") {
		action, err := parseBlockActionToken(trimmed)
		if err != nil {
			return Action{}, false, err
		}
		return action, true, nil
	}
	if m := standaloneSecretLinePattern.FindStringSubmatch(trimmed); m != nil {
		name := secretname.Normalize(m[1])
		if name == "" || !secretname.NamePattern.MatchString(name) {
			return Action{}, false, errors.New(i18n.L("加密变量名无效：%s", m[1]))
		}
		return Action{Kind: KindSecret, Secret: name}, true, nil
	}
	return Action{}, false, nil
}

// ValidateActionToken parses a single action placeholder and reports the
// same syntax error shown by command block validation.
func ValidateActionToken(trimmed string) error {
	_, err := parseBlockActionToken(trimmed)
	return err
}

func parseBlockActionToken(trimmed string) (Action, error) {
	if !strings.HasPrefix(trimmed, "{{@") || !strings.HasSuffix(trimmed, "}}") {
		return Action{}, errors.New(i18n.L("动作占位符格式错误：%s", trimmed))
	}
	inner := strings.TrimSpace(trimmed[3 : len(trimmed)-2])
	fields, err := splitBlockFields(inner)
	if err != nil {
		return Action{}, err
	}
	if len(fields) == 0 {
		return Action{}, errors.New(i18n.L("动作占位符为空：%s", trimmed))
	}
	if len(fields) == 1 && strings.HasPrefix(fields[0], "secret.") {
		name := secretname.Normalize(strings.TrimPrefix(fields[0], "secret."))
		if name == "" || !secretname.NamePattern.MatchString(name) {
			return Action{}, errors.New(i18n.L("加密变量名无效：%s", fields[0]))
		}
		return Action{Kind: KindSecret, Secret: name}, nil
	}
	switch fields[0] {
	case "enter":
		if len(fields) != 1 {
			return Action{}, errors.New(i18n.L("回车动作不需要参数：%s", trimmed))
		}
		return Action{Kind: KindEnter}, nil
	case "wait":
		if len(fields) != 2 {
			return Action{}, fmt.Errorf("%s", i18n.L("等待动作需要一个时间，例如 {{@wait 2s}}"))
		}
		d, err := parseBlockDuration(fields[1])
		if err != nil {
			return Action{}, err
		}
		return Action{Kind: KindWait, Timeout: d}, nil
	case "expect", "expect?":
		if len(fields) < 2 || len(fields) > 3 {
			return Action{}, fmt.Errorf("%s", i18n.L("等待提示格式：{{@expect \"Password:\" 10s}}"))
		}
		timeout := 10 * time.Second
		if len(fields) == 3 {
			timeout, err = parseBlockDuration(fields[2])
			if err != nil {
				return Action{}, err
			}
		}
		if strings.TrimSpace(fields[1]) == "" {
			return Action{}, fmt.Errorf("%s", i18n.L("等待提示不能为空"))
		}
		return Action{
			Kind:     KindExpect,
			Pattern:  fields[1],
			Timeout:  timeout,
			Optional: fields[0] == "expect?",
		}, nil
	case "key":
		if len(fields) != 2 {
			return Action{}, fmt.Errorf("%s", i18n.L("按键动作需要一个键名，例如 {{@key tab}}"))
		}
		b, ok := blockKeyBytes(fields[1])
		if !ok {
			return Action{}, errors.New(i18n.L("不支持的按键：%s", fields[1]))
		}
		return Action{Kind: KindKey, Key: strings.ToLower(fields[1]), Bytes: b}, nil
	case "secret":
		if len(fields) != 2 || !strings.HasPrefix(fields[1], "secret.") {
			return Action{}, fmt.Errorf("%s", i18n.L("加密内容格式：{{@secret.变量名}}"))
		}
		name := secretname.Normalize(strings.TrimPrefix(fields[1], "secret."))
		if name == "" || !secretname.NamePattern.MatchString(name) {
			return Action{}, errors.New(i18n.L("加密变量名无效：%s", fields[1]))
		}
		return Action{Kind: KindSecret, Secret: name}, nil
	default:
		return Action{}, errors.New(i18n.L("不支持的动作：%s", fields[0]))
	}
}

// HasUnescapedActionOpen reports whether text contains a live {{@ action
// token outside escaped brace sequences.
func HasUnescapedActionOpen(s string) bool {
	for i := 0; i < len(s); {
		switch {
		case strings.HasPrefix(s[i:], `\{\{`):
			i += 4
		case strings.HasPrefix(s[i:], `\{{`):
			i += 3
		default:
			if strings.HasPrefix(s[i:], "{{@") {
				return true
			}
			i++
		}
	}
	return false
}

type secretRef struct {
	Name       string
	Start, End int
}

func blockEscapeAt(s string, i int) (string, int, bool) {
	switch {
	case strings.HasPrefix(s[i:], `\{\{`):
		return "{{", i + 4, true
	case strings.HasPrefix(s[i:], `\{{`):
		return "{{", i + 3, true
	case strings.HasPrefix(s[i:], `\}\}`):
		return "}}", i + 4, true
	case strings.HasPrefix(s[i:], `\}}`):
		return "}}", i + 3, true
	}
	return "", i, false
}

// unescapeBlockText turns escaped delimiters back into literal braces without
// resolving any secret. It is used for ordinary command blocks, where there
// are no interactive steps but a literal {{ still has to survive.
func UnescapeText(s string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		if literal, next, ok := blockEscapeAt(s, i); ok {
			b.WriteString(literal)
			i = next
			continue
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

func findUnescapedSecretRefs(s string) []secretRef {
	var refs []secretRef
	for i := 0; i < len(s); {
		if _, next, ok := blockEscapeAt(s, i); ok {
			i = next
			continue
		}
		if strings.HasPrefix(s[i:], "{{") {
			m := secretname.RefPattern.FindStringSubmatchIndex(s[i:])
			if m != nil && m[0] == 0 {
				refs = append(refs, secretRef{Name: secretname.Normalize(s[i+m[2] : i+m[3]]), Start: i, End: i + m[1]})
				i += m[1]
				continue
			}
		}
		i++
	}
	return refs
}

func HasUnescapedSecretRef(s string) bool {
	return len(findUnescapedSecretRefs(s)) > 0
}

func replaceUnescapedSecretRefs(s string, replace func(name string) string) string {
	var b strings.Builder
	for i := 0; i < len(s); {
		if literal, next, ok := blockEscapeAt(s, i); ok {
			b.WriteString(literal)
			i = next
			continue
		}
		if strings.HasPrefix(s[i:], "{{") {
			m := secretname.RefPattern.FindStringSubmatchIndex(s[i:])
			if m != nil && m[0] == 0 {
				b.WriteString(replace(secretname.Normalize(s[i+m[2] : i+m[3]])))
				i += m[1]
				continue
			}
		}
		b.WriteByte(s[i])
		i++
	}
	return b.String()
}

// expandTerminalSecretCommand replaces live {{secret.NAME}} references with
// their raw values and unescapes literal braces. It intentionally does not
// shell-quote: the command author controls quoting around the placeholder.
// This is the direct terminal path; no temporary script is generated.
func ExpandCommand(lookup func(name string) string, command string) (string, []string, error) {
	refs := findUnescapedSecretRefs(command)
	if len(refs) == 0 {
		return UnescapeText(command), nil, nil
	}
	values := make(map[string]string, len(refs))
	var missing []string
	for _, ref := range refs {
		if _, ok := values[ref.Name]; ok {
			continue
		}
		value := lookup(ref.Name)
		if value == "" {
			missing = append(missing, ref.Name)
			continue
		}
		values[ref.Name] = value
	}
	if len(missing) > 0 {
		return "", nil, errors.New(i18n.L("未找到加密变量：%s", strings.Join(missing, "、")))
	}
	out := replaceUnescapedSecretRefs(command, func(name string) string {
		return values[name]
	})
	list := make([]string, 0, len(values))
	for name := range values {
		list = append(list, values[name])
	}
	return out, list, nil
}

func parseBlockDuration(s string) (time.Duration, error) {
	s = strings.TrimSpace(s)
	if s == "" {
		return 0, fmt.Errorf("%s", i18n.L("等待时间不能为空"))
	}
	d, err := time.ParseDuration(s)
	if err != nil {
		// Bare numbers are seconds; this keeps {{@wait 3}} readable.
		d, err = time.ParseDuration(s + "s")
	}
	if err != nil || d <= 0 {
		return 0, errors.New(i18n.L("等待时间格式错误：%s", s))
	}
	return d, nil
}

func splitBlockFields(s string) ([]string, error) {
	var out []string
	for i := 0; i < len(s); {
		for i < len(s) && (s[i] == ' ' || s[i] == '\t') {
			i++
		}
		if i >= len(s) {
			break
		}
		if s[i] == '"' || s[i] == '\'' {
			quote := s[i]
			i++
			var b strings.Builder
			closed := false
			for i < len(s) {
				if s[i] == '\\' && i+1 < len(s) {
					i++
					b.WriteByte(s[i])
					i++
					continue
				}
				if s[i] == quote {
					i++
					closed = true
					break
				}
				b.WriteByte(s[i])
				i++
			}
			if !closed {
				return nil, fmt.Errorf("%s", i18n.L("动作参数缺少结束引号"))
			}
			out = append(out, b.String())
			continue
		}
		start := i
		for i < len(s) && s[i] != ' ' && s[i] != '\t' {
			i++
		}
		out = append(out, s[start:i])
	}
	return out, nil
}

func blockKeyBytes(name string) ([]byte, bool) {
	switch strings.ToLower(strings.TrimSpace(name)) {
	case "enter", "return":
		return []byte("\r"), true
	case "tab":
		return []byte("\t"), true
	case "esc", "escape":
		return []byte("\x1b"), true
	case "ctrl-c", "ctrl+c", "^c":
		return []byte("\x03"), true
	case "ctrl-d", "ctrl+d", "^d":
		return []byte("\x04"), true
	case "backspace":
		return []byte("\x7f"), true
	case "up":
		return []byte("\x1b[A"), true
	case "down":
		return []byte("\x1b[B"), true
	case "left":
		return []byte("\x1b[D"), true
	case "right":
		return []byte("\x1b[C"), true
	}
	return nil, false
}

// expandInteractiveText resolves inline secret references and unescapes
// literal delimiters. Action tokens inside a text line are rejected: keeping
// actions on their own lines makes the execution order unambiguous.
func ExpandText(lookup func(name string) string, text string) (string, []string, error) {
	var out strings.Builder
	var values []string
	for i := 0; i < len(text); {
		switch {
		case strings.HasPrefix(text[i:], `\{\{`):
			out.WriteString("{{")
			i += 4
			continue
		case strings.HasPrefix(text[i:], `\{{`):
			out.WriteString("{{")
			i += 3
			continue
		case strings.HasPrefix(text[i:], `\}\}`):
			out.WriteString("}}")
			i += 4
			continue
		case strings.HasPrefix(text[i:], `\}}`):
			out.WriteString("}}")
			i += 3
			continue
		case strings.HasPrefix(text[i:], "{{@"):
			return "", nil, fmt.Errorf("%s", i18n.L("动作占位符必须单独占一行"))
		case strings.HasPrefix(text[i:], "{{"):
			m := secretname.RefPattern.FindStringSubmatchIndex(text[i:])
			if m == nil || m[0] != 0 {
				out.WriteByte(text[i])
				i++
				continue
			}
			name := secretname.Normalize(text[i+m[2] : i+m[3]])
			value := lookup(name)
			if value == "" {
				return "", nil, errors.New(i18n.L("未找到加密变量：%s", name))
			}
			out.WriteString(value)
			values = append(values, value)
			i += m[1]
			continue
		}
		out.WriteByte(text[i])
		i++
	}
	return out.String(), values, nil
}

// interactiveBlockPreview renders the parsed action list for the editor.
// It never resolves secret values.
func Preview(src string) ([]string, bool, error) {
	actions, hasActions, err := Parse(src)
	if err != nil || !hasActions {
		return nil, hasActions, err
	}
	out := make([]string, 0, len(actions))
	for _, a := range actions {
		switch a.Kind {
		case KindText:
			out = append(out, i18n.L("输入：")+ClipPreview(a.Text))
		case KindSecret:
			out = append(out, i18n.L("发送加密内容：")+a.Secret)
		case KindEnter:
			out = append(out, i18n.L("发送回车"))
		case KindWait:
			out = append(out, fmt.Sprintf(i18n.L("等待 %s"), a.Timeout))
		case KindExpect:
			optional := ""
			if a.Optional {
				optional = i18n.L("（可选）")
			}
			out = append(out, fmt.Sprintf(i18n.L("等待输出「%s」%s，超时 %s"), a.Pattern, optional, a.Timeout))
		case KindKey:
			out = append(out, i18n.L("发送按键：")+a.Key)
		}
	}
	return out, true, nil
}

func ClipPreview(s string) string {
	s = strings.ReplaceAll(s, "\n", " ")
	if len([]rune(s)) > 48 {
		return string([]rune(s)[:48]) + "…"
	}
	return s
}
