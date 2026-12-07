# Fletra Agent

Fletra Agent 是 Fletra 的可选远端组件：它连接 MQTT Broker，上报主机状态，并把 Fletra 的交互式终端会话落到本机 PTY。Fletra 不会安装、启动或管理这个进程，Agent 由用户自行部署。

## 0.2.0 能力

- 自动发现：`sys/<id>/status` 首次上报后 Fletra 自动创建主机，ID 为 Agent 的 MAC 地址。
- 状态指标：OS、架构、CPU 型号/核数、内存总量、内外网 IP、CPU/内存占用、uptime。
- 交互终端：`sys/<id>/cmd` 上的 `open`、`input`、`resize`、`close`；输出走 `sys/<id>/pty`，打开结果走 `sys/<id>/res` 的 `pty_open`。
- Linux/macOS 使用 PTY，Windows 使用 ConPTY；登录 Shell 优先 `$SHELL`，再回退 `zsh`、`bash`、`sh`（Windows 为 `cmd.exe`）。
- 终端输入、窗口大小和会话参数绑定在 `pty|<id>|<kind>|<session>|<seq>|<cols>|<rows>|sha256(data)` token 中，仍使用 `cmd + ts + nonce` 的 Ed25519 签名，时间窗 ±300 秒。
- 没有 SFTP/FTP 文件服务；文件管理仍请使用 SSH/SFTP 主机。

## 配置

至少需要两个环境变量：

```bash
export MQTT_BROKER_URL='ssl://broker.example.com:8883'
export AGENT_MASTER_PUBKEY='<Fletra 设置页里的 Agent 公钥，Hex>'
./fletra-agent-0.2.0-linux-amd64
```

可选：

| 变量 | 说明 |
|---|---|
| `MQTT_USERNAME` / `MQTT_PASSWORD` | Broker 账号 |
| `MQTT_CA_CERT` | 自签 Broker 的 PEM CA 证书路径 |
| `MQTT_CMD_TIMEOUT` | 一次性命令默认超时，如 `30s`；交互终端不受它限制 |
| `MQTT_MAX_CONCURRENCY` | 一次性命令并发数，默认 5 |
| `AGENT_DNS` | 上报公网地址时使用的 DNS 服务器，可选 |

Broker 建议启用 TLS、账号和 ACL。状态主题 `sys/+/status` 的消息没有签名，任何能向它发布消息的设备都可能出现在主机列表；只有下发命令和 PTY 请求由 Fletra 用 Ed25519 签名并由 Agent 验签。

## 构建

```bash
cd agent
go test ./...
CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -trimpath -ldflags '-s -w' -o build/fletra-agent-0.2.0-linux-amd64 .
CGO_ENABLED=0 GOOS=darwin GOARCH=arm64 go build -trimpath -ldflags '-s -w' -o build/fletra-agent-0.2.0-darwin-arm64 .
CGO_ENABLED=0 GOOS=windows GOARCH=amd64 go build -trimpath -ldflags '-s -w' -o build/fletra-agent-0.2.0-windows-amd64.exe .
```

## 作为 systemd 服务运行（Linux 示例）

```ini
[Unit]
Description=Fletra Agent
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
User=root
Environment=MQTT_BROKER_URL=ssl://broker.example.com:8883
Environment=AGENT_MASTER_PUBKEY=你的公钥
Environment=MQTT_CA_CERT=/etc/fletra-agent/ca.pem
ExecStart=/usr/local/bin/fletra-agent-0.2.0-linux-amd64
Restart=always
RestartSec=5

[Install]
WantedBy=multi-user.target
```

Agent 以哪个用户运行，交互终端就以哪个用户启动；需要 root 终端时用 root 运行 Agent。升级时替换二进制并重启服务即可，公钥和 Broker 配置不变。
