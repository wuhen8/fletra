package main

import (
	"context"
	"crypto/ed25519"
	"crypto/tls"
	"crypto/x509"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/ioutil"
	"log"
	"math"
	"net"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	mqtt "github.com/eclipse/paho.mqtt.golang"
	"github.com/shirou/gopsutil/v3/cpu"
	"github.com/shirou/gopsutil/v3/host"
	"github.com/shirou/gopsutil/v3/mem"
)

const AgentVersion = "0.2.0"

// --- 数据结构 ---
type CommandReq struct {
	ID      string `json:"id"`
	Cmd     string `json:"cmd"`
	Timeout int    `json:"timeout"`

	// 安全校验字段
	Ts    int64  `json:"ts"`
	Nonce string `json:"nonce"`
	Sign  string `json:"sign"`

	// PTY 交互终端字段。老版本只处理 Cmd，因此这些字段对一次性命令无影响。
	Kind    string `json:"kind,omitempty"`
	Session string `json:"session,omitempty"`
	Data    string `json:"data,omitempty"`
	Cols    int    `json:"cols,omitempty"`
	Rows    int    `json:"rows,omitempty"`
	Seq     uint64 `json:"seq,omitempty"`
}

type CommandRes struct {
	ID         string `json:"id"`
	Output     string `json:"output"`
	Error      string `json:"error"`
	ExitCode   int    `json:"code"`
	DurationMs int64  `json:"duration_ms"`
	Timestamp  int64  `json:"ts"`
	Kind       string `json:"kind,omitempty"`
	Session    string `json:"session,omitempty"`
}

type PtyOutput struct {
	ID      string `json:"id"`
	Session string `json:"session"`
	Seq     uint64 `json:"seq"`
	Data    string `json:"data,omitempty"`
	Closed  bool   `json:"closed,omitempty"`
	Error   string `json:"error,omitempty"`
	Ts      int64  `json:"ts"`
}

// 状态心跳结构 (独立结构)
type StatusPayload struct {
	ID         string  `json:"id"`          // MAC地址
	Ts         int64   `json:"ts"`          // 当前时间戳
	Uptime     int64   `json:"uptime_s"`    // 运行时间(秒)
	CPUPercent float64 `json:"cpu_percent"` // 系统CPU使用率 (0-100)
	MemPercent float64 `json:"mem_percent"` // 系统内存使用率 (0-100)
	// 网络信息
	LocalIP    string `json:"local_ip"`    // 内网IP (192.168.x.x)
	PublicIPv4 string `json:"public_ipv4"` // [新增] 公网IPv4
	PublicIPv6 string `json:"public_ipv6"` // [新增] 公网IPv6

	// --- 静态信息 (只在启动时发，omitempty 表示为空则不传) ---
	// 注意：为了让 omitempty 生效，string 默认为空字符串""，int 如果为0也会被忽略
	// 所以如果 CPU 核数可能是 0，这里最好用 *int 指针，或者只传字符串
	OS       string `json:"os,omitempty"`        // 操作系统 e.g. "android", "linux"
	Arch     string `json:"arch,omitempty"`      // 架构 e.g. "arm64"
	CPUModel string `json:"cpu_model,omitempty"` // CPU 型号
	CPUCores int    `json:"cpu_cores,omitempty"` // [新增] CPU 核数
	MemTotal string `json:"mem_total,omitempty"` // 内存大小 e.g. "8.0 GB"
	Pty      bool   `json:"pty,omitempty"`       // 是否支持交互终端
	Version  string `json:"agent_version,omitempty"`
}

// 全局变量
var (
	GlobalClientID string
	TopicCmd       string
	TopicRes       string
	TopicStatus    string
	TopicPty       string
	execGuard      = make(chan struct{}, MaxConcurrency)

	BrokerURL      string
	Username       string
	Password       string
	CaCertPath     string // [新增]
	CmdTimeout     time.Duration
	MaxConcurrency int
	// 核心：堡垒机的公钥
	MasterPubKey ed25519.PublicKey
	StartTime    time.Time // 记录启动时间
)

// --- MQTT 回调 ---
var onConnect mqtt.OnConnectHandler = func(client mqtt.Client) {
	log.Println("MQTT 已连接，开始订阅指令...")
	client.Subscribe(TopicCmd, 1, messageHandler)
}

var messageHandler mqtt.MessageHandler = func(client mqtt.Client, msg mqtt.Message) {
	payload := msg.Payload()
	var req CommandReq
	if err := json.Unmarshal(payload, &req); err != nil {
		return
	}

	// === 核心安全检查 ===
	if !verifySignature(req) {
		return // 验签失败，直接丢弃，不给任何回应
	}
	// ==================

	if req.Kind != "" {
		if req.Cmd != ptyRequestToken(req) {
			log.Printf("[安全] 拒绝字段不匹配的终端请求")
			return
		}
		handlePtyRequest(client, req)
		return
	}

	log.Printf("[执行] ID:%s | CMD:%s", req.ID, req.Cmd)

	go func(request CommandReq) {
		execGuard <- struct{}{}
		defer func() { <-execGuard }()

		startTime := time.Now()

		// 自动补全 curl 逻辑
		finalCmd := request.Cmd
		if strings.HasPrefix(finalCmd, "curl ") && !strings.Contains(finalCmd, " -L") {
			finalCmd = strings.Replace(finalCmd, "curl ", "curl -L ", 1)
		}

		output, exitCode, errStr := execShell(finalCmd, request.Timeout)

		duration := time.Since(startTime).Milliseconds()

		resMsg, _ := json.Marshal(CommandRes{
			ID:         request.ID,
			Output:     output,
			Error:      errStr,
			ExitCode:   exitCode,
			DurationMs: duration,
			Timestamp:  time.Now().Unix(),
		})

		client.Publish(TopicRes, 0, false, resMsg)
	}(req)
}

var onConnectionLost mqtt.ConnectionLostHandler = func(client mqtt.Client, err error) {
	log.Printf("连接丢失: %v", err)
	closeAllPty("MQTT 连接已断开")
}

func main() {

	StartTime = time.Now()
	// 1. 初始化安全公钥 (从环境变量读取)
	initConfig()

	// 2. 获取 MAC 作为 ID
	mac, err := getMacAddress()
	if err != nil {
		log.Fatalf("无法获取 MAC: %v", err)
	}
	GlobalClientID = mac

	TopicCmd = fmt.Sprintf("sys/%s/cmd", GlobalClientID)
	TopicRes = fmt.Sprintf("sys/%s/res", GlobalClientID)
	TopicStatus = fmt.Sprintf("sys/%s/status", GlobalClientID)
	TopicPty = fmt.Sprintf("sys/%s/pty", GlobalClientID)

	log.Printf("Agent 启动 | ID: %s", GlobalClientID)
	log.Printf("安全模式: Ed25519 | 公钥指纹: %x...", MasterPubKey[:4])

	customDialer := setupCustomDNS()

	// 3. MQTT 连接
	tlsConfig := NewTLSConfig()
	opts := mqtt.NewClientOptions()
	opts.SetDialer(customDialer)
	opts.AddBroker(BrokerURL)
	opts.SetClientID(GlobalClientID)
	opts.SetUsername(Username)
	opts.SetPassword(Password)
	opts.SetTLSConfig(tlsConfig)
	opts.SetKeepAlive(60 * time.Second)
	opts.SetPingTimeout(10 * time.Second)
	opts.SetAutoReconnect(true)
	opts.SetOnConnectHandler(onConnect)
	opts.SetConnectionLostHandler(onConnectionLost)

	client := mqtt.NewClient(opts)
	if token := client.Connect(); token.Wait() && token.Error() != nil {
		log.Fatalf("连接失败: %v", token.Error())
	}

	go startHeartbeat(client)

	// 阻塞等待
	sig := make(chan os.Signal, 1)
	signal.Notify(sig, os.Interrupt, syscall.SIGTERM)
	<-sig

	closeAllPty("Agent 正在退出")
	client.Disconnect(250)
}

// --- 安全初始化逻辑 ---
func initConfig() {
	// 获取环境变量
	// --- 基础配置 (无默认值，全靠环境变量) ---
	BrokerURL = os.Getenv("MQTT_BROKER_URL")
	if BrokerURL == "" {
		log.Fatal("拒绝启动：错误！环境变量 MQTT_BROKER_URL 为空")
	}
	Username = os.Getenv("MQTT_USERNAME")
	Password = os.Getenv("MQTT_PASSWORD")
	CaCertPath = os.Getenv("MQTT_CA_CERT")

	// 超时时间 (默认 30s)
	if tStr := os.Getenv("MQTT_CMD_TIMEOUT"); tStr != "" {
		if d, err := time.ParseDuration(tStr); err == nil {
			CmdTimeout = d
		} else {
			log.Printf("超时配置格式错误，使用默认值: %v", err)
			CmdTimeout = 30 * time.Second
		}
	} else {
		CmdTimeout = 30 * time.Second
	}

	// 并发数 (默认 5)
	if cStr := os.Getenv("MQTT_MAX_CONCURRENCY"); cStr != "" {
		if c, err := strconv.Atoi(cStr); err == nil {
			MaxConcurrency = c
		} else {
			log.Printf("并发配置格式错误，使用默认值: %v", err)
			MaxConcurrency = 5
		}
	} else {
		MaxConcurrency = 5
	}

	// 初始化信号量
	execGuard = make(chan struct{}, MaxConcurrency)

	pubKeyHex := os.Getenv("AGENT_MASTER_PUBKEY")
	if pubKeyHex == "" {
		log.Fatal("错误: 未配置 AGENT_MASTER_PUBKEY 环境变量，拒绝启动！")
	}

	// 解码 Hex
	pubBytes, err := hex.DecodeString(pubKeyHex)
	if err != nil {
		log.Fatalf("公钥格式错误(非Hex): %v", err)
	}

	// 长度校验 (Ed25519 公钥固定 32 字节)
	if len(pubBytes) != ed25519.PublicKeySize {
		log.Fatalf("公钥长度错误: 期望 %d, 实际 %d", ed25519.PublicKeySize, len(pubBytes))
	}

	MasterPubKey = ed25519.PublicKey(pubBytes)
}

// --- 签名验证逻辑 ---
//
// The timestamp window alone is not replay protection: an attacker who can
// read the MQTT traffic can resend the same frame for five minutes and the
// command would run again. Every accepted nonce is remembered for a little
// longer than the window, so a replayed frame is dropped.
var seenNonces = struct {
	sync.Mutex
	at map[string]int64
}{at: map[string]int64{}}

const (
	nonceWindow     = 300
	nonceRetention  = 600
	nonceMaxEntries = 8192
)

func acceptNonce(nonce string, now int64) bool {
	if nonce == "" {
		return false
	}
	seenNonces.Lock()
	defer seenNonces.Unlock()
	for k, at := range seenNonces.at {
		if now-at > nonceRetention {
			delete(seenNonces.at, k)
		}
	}
	if _, ok := seenNonces.at[nonce]; ok {
		return false
	}
	if len(seenNonces.at) >= nonceMaxEntries {
		// Keep the cache bounded even under a flood: drop the oldest half.
		for k := range seenNonces.at {
			delete(seenNonces.at, k)
			if len(seenNonces.at) < nonceMaxEntries/2 {
				break
			}
		}
	}
	seenNonces.at[nonce] = now
	return true
}

func verifySignature(req CommandReq) bool {
	// 1. 防重放 (300秒有效期)
	now := time.Now().Unix()
	if now-req.Ts > nonceWindow || now-req.Ts < -nonceWindow {
		log.Printf("[安全] 拒绝过期命令 (延迟 %ds)", now-req.Ts)
		return false
	}
	if req.Nonce == "" {
		log.Printf("[安全] 拒绝缺少随机数的命令")
		return false
	}

	// 2. 拼接原始数据 (必须与堡垒机签名时的拼接顺序完全一致)
	// 格式: cmd + ts + nonce
	data := fmt.Sprintf("%s%d%s", req.Cmd, req.Ts, req.Nonce)

	// 3. 解码签名
	sigBytes, err := hex.DecodeString(req.Sign)
	if err != nil {
		log.Printf("[安全] 签名格式错误")
		return false
	}

	// 4. Ed25519 验签 (极快)
	valid := ed25519.Verify(MasterPubKey, []byte(data), sigBytes)
	if !valid {
		log.Printf("[安全] 签名验证失败！可能遭到篡改或未授权访问。")
		return false
	}
	// 5. 验签通过后登记随机数；重复出现即为重放
	if !acceptNonce(req.Nonce, now) {
		log.Printf("[安全] 拒绝重放的命令 (nonce 已使用)")
		return false
	}
	return true
}

// 执行 Shell (返回: 输出, 状态码, 错误信息)
func execShell(command string, customTimeout int) (string, int, string) {
	var ctx context.Context
	var cancel context.CancelFunc

	if customTimeout == -1 {
		// 永不超时模式
		ctx, cancel = context.WithCancel(context.Background())
	} else {
		// 动态超时
		t := CmdTimeout // 默认 30s
		if customTimeout > 0 {
			t = time.Duration(customTimeout) * time.Second
		}
		ctx, cancel = context.WithTimeout(context.Background(), t)
	}
	defer cancel()

	var cmd *exec.Cmd
	if runtime.GOOS == "windows" {
		cmd = exec.CommandContext(ctx, "cmd", "/C", command)
	} else {
		cmd = exec.CommandContext(ctx, "/bin/sh", "-c", command)
	}

	// 捕获 CombinedOutput (标准输出+错误输出)
	outBytes, err := cmd.CombinedOutput()
	output := string(outBytes)
	exitCode := 0
	errStr := ""

	if err != nil {
		errStr = err.Error()
		// 尝试获取具体的退出码
		if exitError, ok := err.(*exec.ExitError); ok {
			exitCode = exitError.ExitCode()
		} else {
			// 如果无法获取(例如超时被杀)，通常设为 -1 或 1
			exitCode = -1
		}

		// 判断超时
		if ctx.Err() == context.DeadlineExceeded {
			errStr = fmt.Sprintf("Timeout (%v)", CmdTimeout)
			exitCode = 124 // Linux 常用超时码
		}
	}

	return output, exitCode, errStr
}

// --- 辅助函数 ---

func getMacAddress() (string, error) {
	interfaces, err := net.Interfaces()
	if err != nil {
		return "", err
	}

	// 备选 MAC (如果找不到带 IPv4 的网卡，就用第一个非空的 MAC 兜底)
	var backupMac string

	for _, iface := range interfaces {
		// 1. 基本过滤：必须是 UP 的，且不能是回环接口
		if iface.Flags&net.FlagUp == 0 || iface.Flags&net.FlagLoopback != 0 {
			continue
		}
		// 必须有 MAC 地址
		if len(iface.HardwareAddr) == 0 {
			continue
		}

		mac := strings.ReplaceAll(iface.HardwareAddr.String(), ":", "")

		// 2. 核心改进：检查该网卡是否有 IPv4 地址
		addrs, err := iface.Addrs()
		if err != nil {
			continue
		}

		for _, addr := range addrs {
			var ip net.IP
			switch v := addr.(type) {
			case *net.IPNet:
				ip = v.IP
			case *net.IPAddr:
				ip = v.IP
			}

			// 如果这是一个有效的 IPv4 地址 (排除 127.0.0.1 和 IPv6)
			// ip.To4() != nil 说明是 IPv4
			if ip != nil && !ip.IsLoopback() && ip.To4() != nil {
				// 找到了！这就是你要的 wlan0 (因为只有它有 IPv4)
				// 直接返回，不再往下找
				return mac, nil
			}
		}

		// 如果虽然没有 IPv4，但是个有效网卡，先存起来做备胎
		// 比如 dummy0 会走到这里被存为备胎
		if backupMac == "" {
			backupMac = mac
		}
	}

	// 如果循环结束都没找到带 IPv4 的网卡，就返回备胎 (兼容极端情况)
	if backupMac != "" {
		return backupMac, nil
	}

	return "", errors.New("无有效MAC")
}

func NewTLSConfig() *tls.Config {
	cfg := &tls.Config{InsecureSkipVerify: true}
	if CaCertPath != "" {
		certPool := x509.NewCertPool()
		ca, err := ioutil.ReadFile(CaCertPath)
		if err == nil && certPool.AppendCertsFromPEM(ca) {
			cfg.RootCAs = certPool
			cfg.InsecureSkipVerify = false
		}
	}
	return cfg
}

// [新增] 配置自定义 DNS
func setupCustomDNS() *net.Dialer {
	// 1. 读取环境变量配置
	var dnsServers []string
	envDNS := os.Getenv("AGENT_DNS")
	if envDNS != "" {
		parts := strings.Split(envDNS, ",")
		for _, p := range parts {
			addr := strings.TrimSpace(p)
			if addr != "" {
				if !strings.Contains(addr, ":") {
					addr += ":53"
				}
				dnsServers = append(dnsServers, addr)
			}
		}
		log.Printf("使用自定义 DNS: %v", dnsServers)
	}

	// 2. 默认兜底
	if len(dnsServers) == 0 {
		dnsServers = []string{"223.5.5.5:53", "8.8.8.8:53"}
		log.Println("使用内置默认 DNS (阿里/谷歌)")
	}

	// 3. 构建解析器
	customResolver := &net.Resolver{
		PreferGo: true,
		Dial: func(ctx context.Context, network, address string) (net.Conn, error) {
			var lastErr error
			d := net.Dialer{Timeout: time.Second * 2} // 2秒快速超时切换
			for _, dns := range dnsServers {
				conn, err := d.DialContext(ctx, "udp", dns)
				if err == nil {
					return conn, nil
				}
				lastErr = err
			}
			return nil, lastErr
		},
	}

	return &net.Dialer{
		Timeout:   30 * time.Second,
		KeepAlive: 30 * time.Second,
		Resolver:  customResolver,
	}
}

func startHeartbeat(client mqtt.Client) {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()

	// ==========================================
	// 1. 启动时的【全量上报】 (包含 OS、CPU型号等)
	// ==========================================
	if client.IsConnected() {
		// 先获取基础动态数据
		fullPayload := getCommonStatus()

		// 再填充静态硬件信息
		fillStaticInfo(&fullPayload)

		log.Println("发送启动全量设备信息...")
		jsonBytes, _ := json.Marshal(fullPayload)
		// 仍然发到 status 主题
		client.Publish(TopicStatus, 0, false, jsonBytes)
	}

	// ==========================================
	// 2. 循环时的【增量上报】 (只包含 CPU%、内存%等)
	// ==========================================
	for range ticker.C {
		if !client.IsConnected() {
			continue
		}

		// 获取基础动态数据 (静态字段没赋值，默认为空，JSON会自动忽略)
		simplePayload := getCommonStatus()

		jsonBytes, _ := json.Marshal(simplePayload)
		client.Publish(TopicStatus, 0, false, jsonBytes)
	}
}

// 辅助函数：获取通用的动态数据 (每次心跳都一样的逻辑)
func getCommonStatus() StatusPayload {
	local, v4, v6 := getNetworkInfo()

	// 采样 CPU (500ms 阻塞)
	cpuPercents, _ := cpu.Percent(500*time.Millisecond, false)
	memInfo, _ := mem.VirtualMemory()

	cpuVal := 0.0
	if len(cpuPercents) > 0 {
		cpuVal = cpuPercents[0]
	}
	memVal := 0.0
	if memInfo != nil {
		memVal = memInfo.UsedPercent
	}

	return StatusPayload{
		ID:         GlobalClientID,
		Ts:         time.Now().Unix(),
		Uptime:     int64(time.Since(StartTime).Seconds()),
		CPUPercent: toFixed(cpuVal, 2),
		MemPercent: toFixed(memVal, 2),
		LocalIP:    local,
		PublicIPv4: v4,
		PublicIPv6: v6,
		Pty:        true,
		Version:    AgentVersion,
	}
}

// 辅助函数：填充静态信息
func fillStaticInfo(p *StatusPayload) {
	// 1. 获取 Host 信息
	hInfo, err := host.Info()
	if err == nil {
		p.OS = fmt.Sprintf("%s %s", hInfo.Platform, hInfo.PlatformVersion)
		p.Arch = hInfo.KernelArch
	}

	// 2. 获取 CPU 信息 (型号 + 核数)
	cInfos, err := cpu.Info()
	if err == nil && len(cInfos) > 0 {
		p.CPUModel = cInfos[0].ModelName
		p.CPUCores = len(cInfos) // [新增] 获取逻辑核数

		// 注：如果你想要"物理核数"(排除超线程)，可以用:
		// physicalCounts, _ := cpu.Counts(false)
		// p.CPUCores = physicalCounts
	}

	// 3. 获取内存总量
	mInfo, err := mem.VirtualMemory()
	if err == nil {
		// 转换为 GB，保留1位小数
		gb := float64(mInfo.Total) / 1024 / 1024 / 1024
		p.MemTotal = fmt.Sprintf("%.1f GB", gb)
	}
}

// 辅助小数保留
func toFixed(num float64, precision int) float64 {
	output := math.Pow(10, float64(precision))
	return float64(int(num*output+0.5)) / output
}

func getNetworkInfo() (local, v4, v6 string) {
	var wg sync.WaitGroup
	wg.Add(3)

	// 1. 获取内网 IP
	go func() {
		defer wg.Done()
		local = getLocalIP()
	}()

	// 2. 获取公网 IPv4
	go func() {
		defer wg.Done()
		v4 = fetchPublicIP("tcp4", "http://4.ipw.cn")
	}()

	// 3. 获取公网 IPv6
	go func() {
		defer wg.Done()
		v6 = fetchPublicIP("tcp6", "http://6.ipw.cn")
	}()

	wg.Wait()
	return
}

// 通用公网 IP 获取函数 (带超时控制)
func fetchPublicIP(networkType, url string) string {
	// 创建一个专门的 HTTP Client
	// 强制使用 tcp4 或 tcp6
	client := &http.Client{
		Timeout: 2 * time.Second, // 2秒超时，防止卡住
		Transport: &http.Transport{
			DialContext: func(ctx context.Context, network, addr string) (net.Conn, error) {
				// 强制网络类型 (tcp4 或 tcp6)
				// 复用我们之前定义的 Custom DNS 逻辑最好，但为了简单，这里直接直连
				// 如果需要走自定义DNS，这里需要把那个 customResolver 拿过来用
				d := net.Dialer{Timeout: 2 * time.Second}
				return d.DialContext(ctx, networkType, addr)
			},
		},
	}

	resp, err := client.Get(url)
	if err != nil {
		return "" // 获取失败返回空
	}
	defer resp.Body.Close()

	body, err := ioutil.ReadAll(resp.Body)
	if err != nil {
		return ""
	}
	// 去除可能的换行符
	return strings.TrimSpace(string(body))
}

// 获取内网 IP (原来的 getOutboundIP)
func getLocalIP() string {
	conn, err := net.Dial("udp", "223.5.5.5:53")
	if err != nil {
		return "unknown"
	}
	defer conn.Close()
	localAddr := conn.LocalAddr().(*net.UDPAddr)
	return localAddr.IP.String()
}
