package hoststats

import (
	"fmt"
	"math"
	"sort"
	"strconv"
	"strings"

	"github.com/wuhen8/fletra/internal/i18n"
)

type Mount struct {
	Mount   string
	TotalKB uint64
	UsedKB  uint64
	AvailKB uint64
	UsedPct float64
}

type Stats struct {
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
	Disks      []Mount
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

func Parse(text string) (Stats, error) {
	var st Stats
	raw := map[string]string{}
	var disks []Mount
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
			disks = append(disks, Mount{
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
		return st, fmt.Errorf("%s", i18n.L("主机没有返回概况数据"))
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

func cleanMounts(in []Mount) []Mount {
	out := make([]Mount, 0, len(in))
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

func valueOrDefault(v, fallback string) string {
	if strings.TrimSpace(v) == "" {
		return fallback
	}
	return v
}
