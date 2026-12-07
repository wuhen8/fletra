package hostimport

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
)

var translate = func(source string) string {
	return source
}

// SetTranslator installs the application localizer for import diagnostics.
func SetTranslator(fn func(string) string) {
	if fn != nil {
		translate = fn
	}
}

// ImportedHost is one row read from a CSV/TSV host list. Password fields are
// plaintext in memory only and are written to the vault during import.
type ImportedHost struct {
	Row          int
	Name         string
	Address      string
	Port         int
	Username     string
	Password     string
	Credential   string
	CredentialID string
	Group        string
	RootPassword string
	KeyPath      string
	ProxyJump    string
	AutoTrust    bool
	Err          string
}

// HostImport is the parsed result of a CSV/TSV host list.
type HostImport struct {
	Hosts    []ImportedHost
	Warnings []string
	Header   []string
}

var hostHeaderAliases = map[string][]string{
	"name":         {"name", "alias", "label", "title", "名称", "别名", "主机名", "主机别名", "备注名"},
	"address":      {"host", "address", "hostname", "ip", "addr", "地址", "主机地址", "ip地址", "服务器", "服务器地址"},
	"port":         {"port", "端口"},
	"username":     {"username", "user", "login", "用户", "用户名", "普通用户", "普通用户名", "账号"},
	"password":     {"password", "pass", "passwd", "pwd", "密码", "普通密码", "普通用户密码", "用户密码", "登录密码"},
	"credential":   {"credential", "credentialname", "cred", "凭据", "凭据名称", "认证凭据"},
	"group":        {"group", "分组", "组", "分组名"},
	"rootpassword": {"rootpassword", "rootpass", "root密码", "root用户密码", "root执行密码", "root提权密码"},
	"keypath":      {"keypath", "keyfile", "identityfile", "privatekey", "key", "私钥", "密钥", "私钥路径", "普通用户密钥", "用户密钥"},
	"proxyjump":    {"proxyjump", "jump", "跳板机", "代理"},
	"autotrust":    {"autotrust", "autotrusthostkey", "trust", "trusthostkey", "是否信任", "自动信任", "信任", "信任指纹"},
}

func normalizeHeader(h string) string {
	h = strings.TrimSpace(strings.TrimPrefix(h, "\ufeff"))
	replacer := strings.NewReplacer(" ", "", "_", "", "-", "", ".", "", "\u3000", "")
	return strings.ToLower(replacer.Replace(h))
}

func headerField(header string) string {
	n := normalizeHeader(header)
	for field, aliases := range hostHeaderAliases {
		for _, alias := range aliases {
			if n == normalizeHeader(alias) {
				return field
			}
		}
	}
	return ""
}

// ParseHostCSVFile reads a CSV/TSV host list from path.
func ParseHostCSVFile(path, group string) (HostImport, error) {
	data, err := os.ReadFile(expandHome(path))
	if err != nil {
		return HostImport{}, fmt.Errorf("%s: %w", translate("读取文件失败"), err)
	}
	comma := ','
	if strings.EqualFold(strings.TrimSpace(pathExt(path)), ".tsv") {
		comma = '\t'
	} else {
		first := firstNonEmptyLine(data)
		if strings.Count(first, "\t") > 0 && strings.Count(first, ",") == 0 {
			comma = '\t'
		} else if strings.Count(first, ";") > 0 && strings.Count(first, ",") == 0 {
			comma = ';'
		}
	}
	return ParseHostCSV(data, comma, group)
}

// ParseHostCSV parses data. The first non-empty row must be a header row.
func ParseHostCSV(data []byte, comma rune, group string) (HostImport, error) {
	reader := csv.NewReader(bytes.NewReader(data))
	reader.Comma = comma
	reader.FieldsPerRecord = -1
	reader.TrimLeadingSpace = true
	reader.LazyQuotes = true
	records, err := reader.ReadAll()
	if err != nil {
		return HostImport{}, fmt.Errorf("%s: %w", translate("CSV 解析失败"), err)
	}
	if group == "" {
		group = "导入"
	}
	out := HostImport{}
	var header []string
	start := 0
	for i, rec := range records {
		if len(rec) == 0 {
			continue
		}
		hasData := false
		for _, cell := range rec {
			if strings.TrimSpace(cell) != "" {
				hasData = true
				break
			}
		}
		if !hasData {
			continue
		}
		header = rec
		start = i + 1
		break
	}
	if len(header) == 0 {
		return HostImport{}, fmt.Errorf("%s", translate("文件为空"))
	}

	mapping := map[string]int{}
	for idx, cell := range header {
		field := headerField(cell)
		if field == "" {
			if strings.TrimSpace(cell) != "" {
				out.Warnings = append(out.Warnings, fmt.Sprintf(translate("忽略未知列「%s」"), strings.TrimSpace(cell)))
			}
			continue
		}
		if _, ok := mapping[field]; ok {
			out.Warnings = append(out.Warnings, fmt.Sprintf(translate("列「%s」重复，使用第一列"), strings.TrimSpace(cell)))
			continue
		}
		mapping[field] = idx
	}
	if _, ok := mapping["address"]; !ok {
		return HostImport{}, fmt.Errorf("%s", translate("缺少主机地址列。表头示例：name,host,port,username,password,group,allow_root_login,root_password"))
	}
	out.Header = header

	count := 0
	for i := start; i < len(records); i++ {
		rec := records[i]
		if len(rec) == 0 {
			continue
		}
		allEmpty := true
		for _, cell := range rec {
			if strings.TrimSpace(cell) != "" {
				allEmpty = false
				break
			}
		}
		if allEmpty {
			continue
		}
		count++
		if count > 5000 {
			return HostImport{}, fmt.Errorf("%s", translate("单次最多导入 5000 台主机"))
		}
		cell := func(field string) string {
			idx, ok := mapping[field]
			if !ok || idx < 0 || idx >= len(rec) {
				return ""
			}
			return strings.TrimSpace(rec[idx])
		}
		row := i + 1
		ih := ImportedHost{
			Row:          row,
			Name:         cell("name"),
			Address:      cell("address"),
			Username:     cell("username"),
			Password:     cell("password"),
			Credential:   cell("credential"),
			Group:        cell("group"),
			RootPassword: cell("rootpassword"),
			KeyPath:      cell("keypath"),
			ProxyJump:    cell("proxyjump"),
			AutoTrust:    parseCSVBool(cell("autotrust")),
			Port:         22,
		}
		if ih.Address == "" {
			ih.Err = translate("缺少主机地址")
		}
		if p := cell("port"); p != "" {
			n, err := strconv.Atoi(p)
			if err != nil || n < 1 || n > 65535 {
				ih.Err = translate("端口需在 1 到 65535 之间")
			} else {
				ih.Port = n
			}
		}
		if ih.Name == "" {
			ih.Name = ih.Address
		}
		if ih.Group == "" {
			ih.Group = group
		}
		out.Hosts = append(out.Hosts, ih)
	}
	if len(out.Hosts) == 0 {
		return HostImport{}, fmt.Errorf("%s", translate("没有数据行"))
	}
	return out, nil
}

func parseCSVBool(v string) bool {
	switch strings.ToLower(strings.TrimSpace(v)) {
	case "1", "true", "yes", "y", "on", "是", "允许":
		return true
	default:
		return false
	}
}

func pathExt(path string) string {
	i := strings.LastIndex(path, ".")
	if i < 0 {
		return ""
	}
	return path[i:]
}

func firstNonEmptyLine(data []byte) string {
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(strings.TrimPrefix(line, "\ufeff"))
		if line != "" {
			return line
		}
	}
	return ""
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
