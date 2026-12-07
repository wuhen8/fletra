package main

import (
	"context"
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
)

const hostStatsRefresh = 5 * time.Second

type hostMount struct {
	Mount   string
	TotalKB uint64
	UsedKB  uint64
	AvailKB uint64
	UsedPct float64
}

type hostStats struct {
	Host       string
	OS         string
	Kernel     string
	Arch       string
	CPUModel   string
	CPUCores   int
	CPUPct     float64
	Load1      float64
	Load5      float64
	Load15     float64
	MemTotalKB uint64
	MemUsedKB  uint64
	MemPct     float64
	SwapTotal  uint64
	SwapUsed   uint64
	Disks      []hostMount
	DiskExtra  int
	DiskRead   float64
	DiskWrite  float64
	NetRxRate  float64
	NetTxRate  float64
	NetRxTotal uint64
	NetTxTotal uint64
	NetIfaces  string
	UptimeSec  uint64
	Processes  int
	Users      int
	TCPConns   int
	TempC      float64
	HasTemp    bool
}

type hostStatsState struct {
	Loading     bool
	Err         string
	Data        hostStats
	FetchedAt   time.Time
	LastAttempt time.Time
}

func (d *desk) hostStatsFor(id string) *hostStatsState {
	if d.hostStats == nil {
		d.hostStats = map[string]*hostStatsState{}
	}
	st := d.hostStats[id]
	if st == nil {
		st = &hostStatsState{}
		d.hostStats[id] = st
	}
	return st
}

func (d *desk) loadHostStats(h HostSummary, force bool) {
	st := d.hostStatsFor(h.ID)
	if st.Loading {
		return
	}
	if !force {
		if !st.FetchedAt.IsZero() && time.Since(st.FetchedAt) < hostStatsRefresh {
			return
		}
		if st.FetchedAt.IsZero() && !st.LastAttempt.IsZero() && time.Since(st.LastAttempt) < 10*time.Second {
			return
		}
	}
	st.Loading = true
	st.Err = ""
	st.LastAttempt = time.Now()
	go func() {
		defer d.recoverBackground("host.stats")
		ctx, cancel := context.WithTimeout(context.Background(), 20*time.Second)
		defer cancel()
		target, cleanup, err := d.app.ExecClient(ctx, h.ID, ExecAsUser)
		var out string
		if err == nil {
			defer cleanup()
			var mu sync.Mutex
			var b strings.Builder
			_, err = target.run(ctx, hostStatsCommand, func(kind string, data []byte) {
				if kind != "stdout" {
					return
				}
				mu.Lock()
				b.Write(data)
				mu.Unlock()
			}, time.Now(), nil)
			mu.Lock()
			out = b.String()
			mu.Unlock()
		}
		d.update(func() {
			st.Loading = false
			if err != nil {
				st.Err = err.Error()
				return
			}
			parsed, parseErr := parseHostStats(out)
			if parseErr != nil {
				st.Err = parseErr.Error()
				return
			}
			st.Data = parsed
			st.FetchedAt = time.Now()
		})
	}()
}

const hostStatsCommand = `export LC_ALL=C
printf 'host=%s\n' "$(hostname 2>/dev/null || echo unknown)"
if [ -r /etc/os-release ]; then . /etc/os-release; fi
printf 'os=%s\n' "${PRETTY_NAME:-$(uname -s 2>/dev/null)}"
printf 'kernel=%s\n' "$(uname -r 2>/dev/null)"
printf 'arch=%s\n' "$(uname -m 2>/dev/null)"
printf 'uptime=%s\n' "$(awk '{printf "%.0f", $1}' /proc/uptime 2>/dev/null)"
cores=$(nproc 2>/dev/null || awk '/^processor/{n++} END{print n+0}' /proc/cpuinfo 2>/dev/null)
printf 'cpu_cores=%s\n' "${cores:-0}"
cpu_model=$(awk -F': ' '/model name|^Model|Hardware/{print $2; exit}' /proc/cpuinfo 2>/dev/null)
printf 'cpu_model=%s\n' "$cpu_model"
set -- $(cat /proc/loadavg 2>/dev/null)
printf 'load1=%s\n' "${1:-0}"
printf 'load5=%s\n' "${2:-0}"
printf 'load15=%s\n' "${3:-0}"
mem_total=$(awk '/^MemTotal:/{printf "%.0f",$2}' /proc/meminfo 2>/dev/null)
mem_avail=$(awk '/^MemAvailable:/{printf "%.0f",$2}' /proc/meminfo 2>/dev/null)
mem_free=$(awk '/^MemFree:/{printf "%.0f",$2}' /proc/meminfo 2>/dev/null)
swap_total=$(awk '/^SwapTotal:/{printf "%.0f",$2}' /proc/meminfo 2>/dev/null)
swap_free=$(awk '/^SwapFree:/{printf "%.0f",$2}' /proc/meminfo 2>/dev/null)
printf 'mem_total=%s\n' "${mem_total:-0}"
printf 'mem_avail=%s\n' "${mem_avail:-${mem_free:-0}}"
printf 'swap_total=%s\n' "${swap_total:-0}"
printf 'swap_free=%s\n' "${swap_free:-0}"
printf 'users=%s\n' "$(who 2>/dev/null | wc -l | tr -d ' ')"
printf 'processes=%s\n' "$(ps -e 2>/dev/null | awk 'NR>1{n++} END{print n+0}')"
printf 'tcp_conns=%s\n' "$(awk 'FNR>1{n++} END{print n+0}' /proc/net/tcp /proc/net/tcp6 2>/dev/null)"
printf 'temp=%s\n' "$(awk '{printf "%.1f", $1/1000}' /sys/class/thermal/thermal_zone0/temp 2>/dev/null)"
printf 'net_ifaces=%s\n' "$(awk 'NR>2 {line=$0; sub(/^[ \t]+/,"",line); split(line,a,/[: ]+/); if(a[1]!="lo") printf "%s ",a[1]}' /proc/net/dev 2>/dev/null)"
cpu_total() { awk '/^cpu /{print $2+$3+$4+$5+$6+$7+$8+$9}' /proc/stat 2>/dev/null; }
cpu_idle() { awk '/^cpu /{print $5+$6}' /proc/stat 2>/dev/null; }
net_rx() { awk 'NR>2 {line=$0; sub(/^[ \t]+/,"",line); split(line,a,/[: ]+/); if(a[1]!="lo") rx+=a[2]} END{printf "%.0f",rx+0}' /proc/net/dev 2>/dev/null; }
net_tx() { awk 'NR>2 {line=$0; sub(/^[ \t]+/,"",line); split(line,a,/[: ]+/); if(a[1]!="lo") tx+=a[10]} END{printf "%.0f",tx+0}' /proc/net/dev 2>/dev/null; }
disk_read() { awk '$3 !~ /^(loop|ram|fd|dm-)/{r+=$6} END{print r+0}' /proc/diskstats 2>/dev/null; }
disk_write() { awk '$3 !~ /^(loop|ram|fd|dm-)/{w+=$10} END{print w+0}' /proc/diskstats 2>/dev/null; }
printf 'cpu_total_1=%s\n' "$(cpu_total)"
printf 'cpu_idle_1=%s\n' "$(cpu_idle)"
printf 'net_rx_1=%s\n' "$(net_rx)"
printf 'net_tx_1=%s\n' "$(net_tx)"
printf 'disk_read_1=%s\n' "$(disk_read)"
printf 'disk_write_1=%s\n' "$(disk_write)"
df -P -k 2>/dev/null | awk 'NR>1 {printf "disk=%s|%s|%s|%s\n",$6,$2,$3,$4}'
sleep 1
printf 'cpu_total_2=%s\n' "$(cpu_total)"
printf 'cpu_idle_2=%s\n' "$(cpu_idle)"
printf 'net_rx_2=%s\n' "$(net_rx)"
printf 'net_tx_2=%s\n' "$(net_tx)"
printf 'disk_read_2=%s\n' "$(disk_read)"
printf 'disk_write_2=%s\n' "$(disk_write)"
`

func parseHostStats(text string) (hostStats, error) {
	var st hostStats
	raw := map[string]string{}
	var disks []hostMount
	for _, line := range strings.Split(text, "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "disk=") {
			parts := strings.Split(strings.TrimPrefix(line, "disk="), "|")
			if len(parts) != 4 {
				continue
			}
			total := parseUint(parts[1])
			if total == 0 {
				continue
			}
			used := parseUint(parts[2])
			avail := parseUint(parts[3])
			disks = append(disks, hostMount{
				Mount: parts[0], TotalKB: total, UsedKB: used, AvailKB: avail,
				UsedPct: float64(used) / float64(total) * 100,
			})
			continue
		}
		k, v, ok := strings.Cut(line, "=")
		if ok {
			raw[k] = strings.TrimSpace(v)
		}
	}
	if len(raw) == 0 {
		return st, fmt.Errorf("%s", L("主机没有返回概况数据"))
	}
	st.Host = valueOrDefault(raw["host"], "—")
	st.OS = valueOrDefault(raw["os"], "—")
	st.Kernel = valueOrDefault(raw["kernel"], "—")
	st.Arch = valueOrDefault(raw["arch"], "—")
	st.CPUModel = valueOrDefault(raw["cpu_model"], st.Arch)
	st.CPUCores = int(parseUint(raw["cpu_cores"]))
	st.Load1 = parseFloat(raw["load1"])
	st.Load5 = parseFloat(raw["load5"])
	st.Load15 = parseFloat(raw["load15"])
	st.UptimeSec = parseUint(raw["uptime"])
	st.MemTotalKB = parseUint(raw["mem_total"])
	avail := parseUint(raw["mem_avail"])
	if avail == 0 {
		avail = parseUint(raw["mem_free"])
	}
	if st.MemTotalKB > 0 && avail <= st.MemTotalKB {
		st.MemUsedKB = st.MemTotalKB - avail
		st.MemPct = float64(st.MemUsedKB) / float64(st.MemTotalKB) * 100
	}
	st.SwapTotal = parseUint(raw["swap_total"])
	swapFree := parseUint(raw["swap_free"])
	if st.SwapTotal > 0 && swapFree <= st.SwapTotal {
		st.SwapUsed = st.SwapTotal - swapFree
	}
	st.Processes = int(parseUint(raw["processes"]))
	st.Users = int(parseUint(raw["users"]))
	st.TCPConns = int(parseUint(raw["tcp_conns"]))
	st.NetIfaces = strings.TrimSpace(raw["net_ifaces"])
	if v := raw["temp"]; v != "" {
		st.TempC = parseFloat(v)
		st.HasTemp = true
	}
	st.NetRxRate = deltaRate(raw["net_rx_1"], raw["net_rx_2"])
	st.NetTxRate = deltaRate(raw["net_tx_1"], raw["net_tx_2"])
	st.NetRxTotal = parseUint(raw["net_rx_2"])
	st.NetTxTotal = parseUint(raw["net_tx_2"])
	st.DiskRead = deltaRate(raw["disk_read_1"], raw["disk_read_2"]) * 512
	st.DiskWrite = deltaRate(raw["disk_write_1"], raw["disk_write_2"]) * 512
	total1 := parseFloat(raw["cpu_total_1"])
	total2 := parseFloat(raw["cpu_total_2"])
	idle1 := parseFloat(raw["cpu_idle_1"])
	idle2 := parseFloat(raw["cpu_idle_2"])
	if total2 > total1 {
		idle := math.Max(0, idle2-idle1)
		st.CPUPct = math.Max(0, math.Min(100, (1-idle/(total2-total1))*100))
	}
	st.Disks = cleanMounts(disks)
	if len(st.Disks) > 5 {
		st.DiskExtra = len(st.Disks) - 5
		st.Disks = st.Disks[:5]
	}
	return st, nil
}

func cleanMounts(in []hostMount) []hostMount {
	out := make([]hostMount, 0, len(in))
	for _, d := range in {
		if d.Mount == "/" || !isPseudoMount(d.Mount) {
			out = append(out, d)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if (out[i].Mount == "/") != (out[j].Mount == "/") {
			return out[i].Mount == "/"
		}
		return out[i].TotalKB > out[j].TotalKB
	})
	return out
}

func isPseudoMount(m string) bool {
	for _, p := range []string{"/dev", "/run", "/sys", "/proc", "/snap", "/boot/efi"} {
		if m == p || strings.HasPrefix(m, p+"/") {
			return true
		}
	}
	return false
}

func parseUint(s string) uint64 {
	v, _ := strconv.ParseUint(strings.TrimSpace(s), 10, 64)
	return v
}

func parseFloat(s string) float64 {
	v, _ := strconv.ParseFloat(strings.TrimSpace(s), 64)
	return v
}

func deltaRate(a, b string) float64 {
	v1, v2 := parseFloat(a), parseFloat(b)
	if v2 < v1 {
		return 0
	}
	return v2 - v1
}

func (d *desk) statsPanel(c *ui.Context, h HostSummary) {
	t := c.Theme()
	st := d.hostStatsFor(h.ID)
	if st.FetchedAt.IsZero() || time.Since(st.FetchedAt) >= hostStatsRefresh {
		d.loadHostStats(h, false)
	}
	ui.Scroll(c).Grow(1).FillWidth().Children(func() {
		ui.Column(c).Gap(9).Children(func() {
			d.hostConnectionCard(c, h)
			if st.Err != "" {
				ui.Row(c).Padding(9, 10).Gap(7).AlignItems(ui.Center).Radius(8).
					Background(t.Danger.Alpha(0.08)).Border(1, t.Danger.Alpha(0.25)).Children(func() {
					ui.Icon(c, iconAlert).Size(14, 14).TextColor(t.Danger)
					ui.Text(c, st.Err).FontSize(10).TextColor(t.Danger).Grow(1)
					if ui.Button(c, L("重试")).Clicked() {
						d.loadHostStats(h, true)
					}
				})
			}
			if st.FetchedAt.IsZero() {
				ui.Column(c).Padding(30).Gap(8).AlignItems(ui.Center).Justify(ui.Center).Children(func() {
					ui.Spinner(c)
					ui.Text(c, L("正在读取主机概况…")).FontSize(12).Bold()
					ui.Text(c, L("首次采集会读取 /proc 并采样 1 秒网络与磁盘速率")).FontSize(10).TextColor(t.TextMuted)
				})
				return
			}
			data := st.Data
			fresh := fmt.Sprintf(L("更新于 %s"), st.FetchedAt.Format("15:04:05"))
			if st.Loading {
				fresh += L(" · 刷新中…")
			}
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				statusDot(c, d.status[h.ID], 6)
				ui.Text(c, fresh).FontSize(10).TextColor(t.TextMuted).Grow(1)
				ui.Text(c, L("每 5 秒刷新")).FontSize(10).TextColor(t.TextMuted)
			})

			ui.Column(c).Padding(14).Gap(8).Radius(14).Background(t.Surface).Border(1, t.Border).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Text(c, "CPU").FontSize(12).Bold()
					ui.Row(c).Grow(1)
					ui.Textf(c, "%.1f%%", data.CPUPct).FontSize(18).Bold().TextColor(usageColor(c, data.CPUPct))
				})
				ui.Progress(c, math.Min(1, data.CPUPct/100)).FillWidth().TextColor(usageColor(c, data.CPUPct))
				ui.Textf(c, L("%d 核 · %s"), data.CPUCores, data.CPUModel).FontSize(10).TextColor(t.TextMuted).SingleLine()
				ui.Row(c).Gap(10).Children(func() {
					statMini(c, L("1 分钟负载"), fmt.Sprintf("%.2f", data.Load1))
					statMini(c, L("5 分钟"), fmt.Sprintf("%.2f", data.Load5))
					statMini(c, L("15 分钟"), fmt.Sprintf("%.2f", data.Load15))
				})
			})

			ui.Column(c).Padding(14).Gap(8).Radius(14).Background(t.Surface).Border(1, t.Border).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Text(c, L("内存")).FontSize(12).Bold()
					ui.Row(c).Grow(1)
					ui.Textf(c, "%s / %s", formatKB(data.MemUsedKB), formatKB(data.MemTotalKB)).FontSize(11).Bold()
				})
				ui.Progress(c, math.Min(1, data.MemPct/100)).FillWidth().TextColor(usageColor(c, data.MemPct))
				ui.Textf(c, L("可用 %s · 使用率 %.0f%%"), formatKB(maxUint(data.MemTotalKB-data.MemUsedKB, 0)), data.MemPct).
					FontSize(10).TextColor(t.TextMuted)
				if data.SwapTotal > 0 {
					ui.Textf(c, "Swap %s / %s", formatKB(data.SwapUsed), formatKB(data.SwapTotal)).FontSize(10).TextColor(t.TextMuted)
				} else {
					ui.Text(c, L("Swap 未启用")).FontSize(10).TextColor(t.TextMuted)
				}
			})

			ui.Column(c).Padding(14).Gap(8).Radius(14).Background(t.Surface).Border(1, t.Border).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Text(c, L("磁盘")).FontSize(12).Bold()
					ui.Row(c).Grow(1)
					ui.Textf(c, L("读 %s · 写 %s"), formatRate(data.DiskRead), formatRate(data.DiskWrite)).FontSize(10).TextColor(t.TextMuted)
				})
				if len(data.Disks) == 0 {
					ui.Text(c, L("没有读取到分区信息")).FontSize(10).TextColor(t.TextMuted)
				}
				for i, disk := range data.Disks {
					if i > 0 {
						divider(c)
					}
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, disk.Mount).Font("monospace").FontSize(10).Bold().Grow(1).SingleLine()
						ui.Textf(c, "%s / %s", formatKB(disk.UsedKB), formatKB(disk.TotalKB)).FontSize(10).TextColor(t.TextMuted)
					})
					ui.Progress(c, math.Min(1, disk.UsedPct/100)).FillWidth().TextColor(usageColor(c, disk.UsedPct))
				}
				if data.DiskExtra > 0 {
					ui.Textf(c, L("另有 %d 个分区未显示"), data.DiskExtra).FontSize(10).TextColor(t.TextMuted)
				}
			})

			ui.Column(c).Padding(14).Gap(8).Radius(14).Background(t.Surface).Border(1, t.Border).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Text(c, L("网络")).FontSize(12).Bold()
					ui.Row(c).Grow(1)
					ui.Text(c, data.NetIfaces).Font("monospace").FontSize(10).TextColor(t.TextMuted).SingleLine()
				})
				ui.Row(c).Gap(8).Children(func() {
					statMini(c, L("↓ 下行"), formatRate(data.NetRxRate))
					statMini(c, L("↑ 上行"), formatRate(data.NetTxRate))
				})
				ui.Textf(c, L("累计 ↓ %s · ↑ %s"), formatSize(int64(data.NetRxTotal)), formatSize(int64(data.NetTxTotal))).
					FontSize(10).TextColor(t.TextMuted)
			})

			ui.Column(c).Padding(14).Gap(7).Radius(14).Background(t.Surface).Border(1, t.Border).Children(func() {
				ui.Text(c, L("系统")).FontSize(12).Bold()
				statLine(c, L("主机"), data.Host)
				statLine(c, L("系统"), data.OS)
				statLine(c, L("内核"), data.Kernel+" · "+data.Arch)
				statLine(c, L("运行"), formatUptimeSeconds(data.UptimeSec))
				ui.Row(c).Gap(8).Children(func() {
					statMini(c, L("进程"), strconv.Itoa(data.Processes))
					statMini(c, L("登录用户"), strconv.Itoa(data.Users))
					statMini(c, "TCP", strconv.Itoa(data.TCPConns))
					if data.HasTemp {
						statMini(c, L("温度"), fmt.Sprintf("%.1f°C", data.TempC))
					}
				})
			})
		})
	})
}

func (d *desk) hostConnectionCard(c *ui.Context, h HostSummary) {
	t := c.Theme()
	st := d.status[h.ID]
	info := d.connInfo[h.ID]
	ui.Column(c).Padding(14).Gap(7).Radius(14).Background(t.Surface).Border(1, t.Border).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, L("连接与身份")).FontSize(11).Bold().Grow(1)
			statusDot(c, st, 6)
			ui.Text(c, statusText(st)).FontSize(10).TextColor(statusColor(c, st))
		})
		statLine(c, L("地址"), hostLogin(h))
		statLine(c, L("认证"), valueOr(h.AuthLabel, authShort(h)))
		if h.Group != "" {
			statLine(c, L("分组"), h.Group)
		}
		if info.ServerVersion != "" {
			statLine(c, L("服务器"), info.ServerVersion)
		}
		if info.LatencyMs > 0 {
			statLine(c, L("握手延迟"), fmt.Sprintf("%d ms", info.LatencyMs))
		}
		if h.Fingerprint != "" {
			statLine(c, L("主机密钥"), shortFingerprint(h.Fingerprint))
		}
		if h.ProxyJump != "" {
			statLine(c, L("跳板机"), h.ProxyJump)
		}
		ui.Row(c).Gap(7).Children(func() {
			if ui.Button(c, L("编辑主机")).Clicked() {
				d.editHost(h)
			}
			if h.Fingerprint != "" {
				if ui.Button(c, L("信任新指纹")).Clicked() {
					d.trustHost(h.ID)
				}
			}
		})
	})
}

func statMini(c *ui.Context, label, value string) {
	t := c.Theme()
	ui.Column(c).Gap(2).Grow(1).Children(func() {
		ui.Text(c, label).FontSize(10).TextColor(t.TextMuted).SingleLine()
		ui.Text(c, value).FontSize(11).Bold().SingleLine()
	})
}

func statLine(c *ui.Context, label, value string) {
	t := c.Theme()
	ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
		ui.Text(c, label).FontSize(10).TextColor(t.TextMuted).Width(48)
		ui.Text(c, value).FontSize(11).Grow(1).SingleLine()
	})
}

func usageColor(c *ui.Context, pct float64) ui.Color {
	t := c.Theme()
	if pct >= 90 {
		return t.Danger
	}
	if pct >= 75 {
		return t.Warning
	}
	return t.Success
}

func formatKB(kb uint64) string {
	return formatSize(int64(kb) * 1024)
}

func formatRate(bytes float64) string {
	if bytes < 1 {
		return "0 B/s"
	}
	return formatSize(int64(bytes)) + "/s"
}

func formatUptimeSeconds(sec uint64) string {
	d := time.Duration(sec) * time.Second
	days := int(d.Hours()) / 24
	hours := int(d.Hours()) % 24
	mins := int(d.Minutes()) % 60
	if days > 0 {
		return fmt.Sprintf(L("%d 天 %d 小时"), days, hours)
	}
	if hours > 0 {
		return fmt.Sprintf(L("%d 小时 %d 分钟"), hours, mins)
	}
	return fmt.Sprintf(L("%d 分钟"), mins)
}

func maxUint(a, b uint64) uint64 {
	if a > b {
		return a
	}
	return b
}
