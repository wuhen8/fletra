package ui

import (
	"context"
	"fmt"
	"math"
	"strconv"
	"strings"
	"sync"
	"time"

	s "github.com/egoist/mygo/style"
	"github.com/egoist/mygo/ui"

	"github.com/wuhen8/fletra/internal/hoststats"
)

const hostStatsRefresh = 5 * time.Second

type hostMount = hoststats.Mount
type hostStats = hoststats.Stats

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
			_, err = target.Run(ctx, hostStatsCommand, func(kind string, data []byte) {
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

func parseHostStats(text string) (hostStats, error) { return hoststats.Parse(text) }

func (d *desk) statsPanel(h HostSummary) {
	st := d.hostStatsFor(h.ID)
	if st.FetchedAt.IsZero() || time.Since(st.FetchedAt) >= hostStatsRefresh {
		d.loadHostStats(h, false)
	}
	d.scrollPane("host_stats.go:1").Style(s.Grow(1), s.Width(s.Fill)).Children(func() {
		ui.Column().Style(s.Gap(9)).Children(func() {
			d.hostConnectionCard(h)
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if st.Err != "" {
				// TODO(mygo 1.0): .Background(s.Palette.Danger.Alpha(0.08)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.Background(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				// TODO(mygo 1.0): .Border(s.Palette.Danger.Alpha(0.25)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.BorderWidth(func() … {…}), s.BorderColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.Row().Style(s.Padding(9, 10), s.Gap(7), s.Align(s.Center), s.Radius(8), s.Background(s.Palette.
					Danger.Alpha(0.08)), s.BorderWidth(1), s.BorderColor(s.Palette.
					Danger.Alpha(0.25))).Children(func() {
					ui.Icon(iconAlert).Style(s.Width(14), s.Height(14), s.TextColor(s.Palette.Danger))
					ui.Text(st.Err).Style(s.FontSize(10), s.TextColor(s.Palette.Danger), s.Grow(1))
					ui.Button(L("重试")).OnClick(func() {
						d.loadHostStats(h, true)
					})
				})
			}
			// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
			if st.FetchedAt.IsZero() {
				ui.Column().Style(s.Padding(30), s.Gap(8), s.Align(s.Center), s.Justify(s.Center)).Children(func() {
					ui.Spinner()
					ui.Text(L("正在读取主机概况…")).Style(s.FontSize(12), s.FontWeight(s.Bold))
					ui.Text(L("首次采集会读取 /proc 并采样 1 秒网络与磁盘速率")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
				})
				return
			}
			data := st.Data
			fresh := fmt.Sprintf(L("更新于 %s"), st.FetchedAt.Format("15:04:05"))
			if st.Loading {
				fresh += L(" · 刷新中…")
			}
			ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
				statusDot(d.status[h.ID], 6)
				ui.Text(fresh).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.Grow(1))
				ui.Text(L("每 5 秒刷新")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
			})

			ui.Column().Style(s.Padding(14), s.Gap(8), s.Radius(14), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.Text("CPU").Style(s.FontSize(12), s.FontWeight(s.Bold))
					ui.Row().Style(s.Grow(1))
					// TODO(mygo 1.0): .TextColor(usageColor(data.CPUPct)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.Textf("%.1f%%", data.CPUPct).Style(s.FontSize(18), s.FontWeight(s.Bold), s.TextColor(usageColor(data.CPUPct)))
				})
				// TODO(mygo 1.0): .TextColor(usageColor(data.CPUPct)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.ProgressBar(math.Min(1, data.CPUPct/100)).Style(s.Width(s.Fill), s.TextColor(usageColor(data.CPUPct)))
				ui.Textf(L("%d 核 · %s"), data.CPUCores, data.CPUModel).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
				ui.Row().Style(s.Gap(10)).Children(func() {
					statMini(L("1 分钟负载"), fmt.Sprintf("%.2f", data.Load1))
					statMini(L("5 分钟"), fmt.Sprintf("%.2f", data.Load5))
					statMini(L("15 分钟"), fmt.Sprintf("%.2f", data.Load15))
				})
			})

			ui.Column().Style(s.Padding(14), s.Gap(8), s.Radius(14), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.Text(L("内存")).Style(s.FontSize(12), s.FontWeight(s.Bold))
					ui.Row().Style(s.Grow(1))
					ui.Textf("%s / %s", formatKB(data.MemUsedKB), formatKB(data.MemTotalKB)).Style(s.FontSize(11), s.FontWeight(s.Bold))
				})
				// TODO(mygo 1.0): .TextColor(usageColor(data.MemPct)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
				ui.ProgressBar(math.Min(1, data.MemPct/100)).Style(s.Width(s.Fill), s.TextColor(usageColor(data.MemPct)))
				ui.Textf(L("可用 %s · 使用率 %.0f%%"), formatKB(maxUint(data.MemTotalKB-data.MemUsedKB, 0)), data.MemPct).
					Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if data.SwapTotal > 0 {
					ui.Textf("Swap %s / %s", formatKB(data.SwapUsed), formatKB(data.SwapTotal)).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
				} else {
					ui.Text(L("Swap 未启用")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
				}
			})

			ui.Column().Style(s.Padding(14), s.Gap(8), s.Radius(14), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.Text(L("磁盘")).Style(s.FontSize(12), s.FontWeight(s.Bold))
					ui.Row().Style(s.Grow(1))
					ui.Textf(L("读 %s · 写 %s"), formatRate(data.DiskRead), formatRate(data.DiskWrite)).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
				})
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if len(data.Disks) == 0 {
					ui.Text(L("没有读取到分区信息")).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
				}
				// TODO(mygo 1.0): this loop runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				for i, disk := range data.Disks {
					if i > 0 {
						divider()
					}
					ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
						ui.Text(disk.Mount).Style(s.Font("monospace"), s.FontSize(10), s.FontWeight(s.Bold), s.Grow(1), s.SingleLine(true))
						ui.Textf("%s / %s", formatKB(disk.UsedKB), formatKB(disk.TotalKB)).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
					})
					// TODO(mygo 1.0): .TextColor(usageColor(disk.UsedPct)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
					ui.ProgressBar(math.Min(1, disk.UsedPct/100)).Style(s.Width(s.Fill), s.TextColor(usageColor(disk.UsedPct)))
				}
				// TODO(mygo 1.0): this if runs once, as the view is made: if it depends on state, use ui.Show, ui.For or ui.Dynamic
				if data.DiskExtra > 0 {
					ui.Textf(L("另有 %d 个分区未显示"), data.DiskExtra).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
				}
			})

			ui.Column().Style(s.Padding(14), s.Gap(8), s.Radius(14), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
				ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
					ui.Text(L("网络")).Style(s.FontSize(12), s.FontWeight(s.Bold))
					ui.Row().Style(s.Grow(1))
					ui.Text(data.NetIfaces).Style(s.Font("monospace"), s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
				})
				ui.Row().Style(s.Gap(8)).Children(func() {
					statMini(L("↓ 下行"), formatRate(data.NetRxRate))
					statMini(L("↑ 上行"), formatRate(data.NetTxRate))
				})
				ui.Textf(L("累计 ↓ %s · ↑ %s"), formatSize(int64(data.NetRxTotal)), formatSize(int64(data.NetTxTotal))).
					Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted))
			})

			ui.Column().Style(s.Padding(14), s.Gap(7), s.Radius(14), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
				ui.Text(L("系统")).Style(s.FontSize(12), s.FontWeight(s.Bold))
				statLine(L("主机"), data.Host)
				statLine(L("系统"), data.OS)
				statLine(L("内核"), data.Kernel+" · "+data.Arch)
				statLine(L("运行"), formatUptimeSeconds(data.UptimeSec))
				ui.Row().Style(s.Gap(8)).Children(func() {
					statMini(L("进程"), strconv.Itoa(data.Processes))
					statMini(L("登录用户"), strconv.Itoa(data.Users))
					statMini("TCP", strconv.Itoa(data.TCPConns))
					if data.HasTemp {
						statMini(L("温度"), fmt.Sprintf("%.1f°C", data.TempC))
					}
				})
			})
		})
	})
}

func (d *desk) hostConnectionCard(h HostSummary) {
	st := d.status[h.ID]
	info := d.connInfo[h.ID]
	ui.Column().Style(s.Padding(14), s.Gap(7), s.Radius(14), s.Background(s.Palette.Surface), s.BorderWidth(1), s.BorderColor(s.Palette.Border)).Children(func() {
		ui.Row().Style(s.Gap(6), s.Align(s.Center)).Children(func() {
			ui.Text(L("连接与身份")).Style(s.FontSize(11), s.FontWeight(s.Bold), s.Grow(1))
			statusDot(st, 6)
			// TODO(mygo 1.0): .TextColor(statusColor(st)) became an attribute of a style made once, as the view runs once: if it changes, give the attribute a signal or a function reading signals, s.TextColor(func() … {…}), or the style s.Dynamic(func() s.Attr {…})
			ui.Text(statusText(st)).Style(s.FontSize(10), s.TextColor(statusColor(st)))
		})
		statLine(L("地址"), hostLogin(h))
		statLine(L("认证"), valueOr(h.AuthLabel, authShort(h)))
		if h.Group != "" {
			statLine(L("分组"), h.Group)
		}
		if info.ServerVersion != "" {
			statLine(L("服务器"), info.ServerVersion)
		}
		if info.LatencyMs > 0 {
			statLine(L("握手延迟"), fmt.Sprintf("%d ms", info.LatencyMs))
		}
		if h.Fingerprint != "" {
			statLine(L("主机密钥"), shortFingerprint(h.Fingerprint))
		}
		if h.ProxyJump != "" {
			statLine(L("跳板机"), h.ProxyJump)
		}
		ui.Row().Style(s.Gap(7)).Children(func() {
			ui.Button(L("编辑主机")).OnClick(func() {
				d.editHost(h)
			})
			if h.Fingerprint != "" {
				ui.Button(L("信任新指纹")).OnClick(func() {
					d.trustHost(h.ID)
				})
			}
		})
	})
}

func statMini(label, value string) {
	ui.Column().Style(s.Gap(2), s.Grow(1)).Children(func() {
		ui.Text(label).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.SingleLine(true))
		ui.Text(value).Style(s.FontSize(11), s.FontWeight(s.Bold), s.SingleLine(true))
	})
}

func statLine(label, value string) {
	ui.Row().Style(s.Gap(8), s.Align(s.Center)).Children(func() {
		ui.Text(label).Style(s.FontSize(10), s.TextColor(s.Palette.TextMuted), s.Width(48))
		ui.Text(value).Style(s.FontSize(11), s.Grow(1), s.SingleLine(true))
	})
}

func usageColor(pct float64) s.Color {
	if pct >= 90 {
		return s.Palette.Danger
	}
	if pct >= 75 {
		return s.Palette.Warning
	}
	return s.Palette.Success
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
