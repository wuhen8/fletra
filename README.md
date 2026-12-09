# Fletra

Fletra 是编排优先的 SSH 工作台：把一组主机上的重复操作写成编排包，绑定主机和并发后反复运行。终端、SFTP/FTP 和本地 Shell 是执行与检查结果的基础设施，而不是产品的中心。

使用 [MyGo](https://github.com/egoist/mygo) 的 Native UI 编写，支持 Linux、macOS 与 Windows；界面、逻辑和网络栈全部在 Go 里，单进程、单二进制，不使用 WebView。SSH/Telnet/串口/FTP 连接不依赖后台 agent；可选接入 MQTT Agent 自动发现主机。

## 下载

发布包在 [GitHub Releases](https://github.com/wuhen8/fletra/releases) 下载：

- macOS：`fletra-<version>-macos-arm64.zip`
- Linux：`fletra-<version>-linux-amd64.tar.gz`
- Windows：`fletra-setup-<version>-amd64.exe` 或便携版 `Fletra.exe`

![总览](docs/ui-0.1.58/overview.png)

> 历史截图来自 0.1.x，界面中的 MySSH 是旧品牌名；0.2.0 起统一为 Fletra。

## 功能概览

- **编排与任务**：编排包只保存脚本、执行身份、输入文件和结果路径；任务把编排包、主机和并发绑定，可反复运行、逐台停止/重试，并导出 CSV。
- **多协议终端**：SSH、Telnet、串口、本地 Shell 和 MQTT Agent 共用终端；支持多会话标签、独立终端窗口、平铺、搜索、回滚、图片协议和可配置外观。
- **文件工作台**：SFTP/FTP 浏览、上传下载、传输队列、断点续传、目录打包，以及独立多标签文本编辑器。
- **主机与凭据**：分组、CSV/TSV 导入、`~/.ssh/config` 同步、凭据库、ProxyJump、主机密钥校验和 root `su` 提权。
- **Agent 与自动化**：MQTT Agent 自动发现；加密变量、代码块动作和登录后自动执行。
- **原生与跨平台**：Go + MyGo Native UI，单二进制，无 WebView；macOS、Linux、Windows 使用同一套终端与文件栈。

完整功能、行为边界和配置说明见 [docs/FEATURES.md](docs/FEATURES.md)，界面截图见 [docs/UI.md](docs/UI.md)。

## 无侵入边界

- 不安装服务、不启动后台 daemon、不注入 WebView。
- 不连接 `ssh-agent`，不读取 `~/.ssh/id_*`；SSH 凭据必须明确配置。
- 启动时只读解析 `~/.ssh/config`，不写回原文件；不写系统 `known_hosts`。
- SSH/SFTP/FTP 只使用标准协议，不在目标机安装软件或修改服务端配置。
- MQTT Agent 是可选能力，由用户自行部署，Fletra 不安装、不启动也不管理 Agent 进程。

## 构建与运行

需要 Go 1.27.3+。Linux 还需要 GTK 3；Windows 需要 Windows 10 1809+ 的 ConPTY；原生 UI 不依赖 WebKitGTK，也不需要 Node/Bun。

```bash
# 开发（热重载）
go tool mygo dev

# 直接编译
go build -o build/fletra .

# 打发布包
go tool mygo build

# macOS Apple Silicon
go tool mygo build -platform darwin/arm64

# Windows x64
go tool mygo build -platform windows/amd64
```

`mygo build` 的产物在 `build/`。Linux 构建目录带 `install.sh`；macOS 生成 `.app` 和 `.dmg`；Windows 生成 `Fletra.exe` 和 NSIS 安装器。正式签名、公证和 DMG 制作需要 macOS 上的 Developer ID。

## 开发检查

```bash
make test      # 全量测试
make race      # 竞争检测，耗时约 4-5 分钟
make vet       # go vet
make ci        # test + vet
```

`.github/workflows/ci.yml` 会在 push 和 pull request 时运行 `test`、`vet`、`race`，并交叉构建 macOS arm64、Linux amd64、Windows amd64 三个包。

## 数据与安全

- 配置、vault、known_hosts、任务结果和导入的编排输入都在应用自己的数据目录，不散落到系统 SSH 目录。
- `vault.bin` 使用 AES-256-GCM 加密；`vault.key` 是随机 32 字节密钥，Unix 权限 `0600`，Windows 由用户目录 ACL 保护。
- 加密变量只保存在本机保险库；终端发送时直接替换，输出和复制文本会按已知值掩码。
- 配置文件采用临时文件 + `fsync` + rename 原子替换，异常断电不会把配置留成空文件。

完整说明见 [docs/SECURITY.md](docs/SECURITY.md)。

## 代码结构

根目录只保留 `main.go`，业务代码全部在 `internal/` 下按职责分层。包之间通过 `App`、`Store`、`Hub` 和窄接口组合，不再把 UI、SSH、存储、文件传输堆在同一个包里。

| 路径 | 作用 |
|---|---|
| `main.go` | 唯一入口，调用 `internal/ui.Run` |
| `internal/ui/` | 原生窗口、页面路由、主机/文件/编排/任务/设置界面、终端渲染与交互、应用启动 |
| `internal/service/` | 业务服务层：主机与凭据、会话、批量执行、SFTP/FTP 文件操作、SSH 配置同步 |
| `internal/core/` | 应用核心：`App` 组合、SSH 连接池与 Hub、Agent Hub、执行身份、加密变量、串口/Telnet、终端会话与缓冲、存储与模型兼容层 |
| `internal/agent/` | MQTT Agent 的发现、PTY 会话、命令 Shell 与主密钥 |
| `internal/agentproto/` | Agent 协议消息与常量 |
| `internal/model/` | 配置、主机、凭据、编排包、任务等共享数据结构 |
| `internal/store/` | 本地配置、Vault、主机/凭据/编排包/任务持久化 |
| `internal/sshconfig/` | `~/.ssh/config` 解析与同步 |
| `internal/sshexec/` | SSH 命令执行与输出分块 |
| `internal/auth/` | 认证方式解析、凭据选择与主机摘要 |
| `internal/hostproto/` | 协议归一化、默认端口与展示标签 |
| `internal/hostimport/` | CSV/TSV 主机导入解析 |
| `internal/hoststats/` | 主机状态探测与解析 |
| `internal/localshell/` | 跨平台本地 Shell 发现与 PTY 后端 |
| `internal/localssh/` | 本地 OpenSSH 临时目标与控制连接 |
| `internal/serialport/` | 跨平台串口打开与控制线 |
| `internal/term/` | 终端仿真核心 |
| `internal/theme/` | 主题与外观来源 |
| `internal/i18n/` | 中英文词典与语言匹配 |
| `internal/migrate/` | 旧数据目录与旧编排路径迁移 |
| `internal/atomicfile/` | 原子写文件 |
| `internal/textenc/` | 文本编码转换 |

`internal/ui` 内部按 `ui_*.go`、`terminal*.go`、`orchestration.go`、`task*.go` 等文件名分组，只做界面和交互，不直接持有 SSH/SFTP 客户端。`internal/service` 通过 `core.App` 访问连接与存储，UI 只调用服务方法。

## 已知限制

- FTP 支持明文 FTP 和显式 FTPS（AUTH TLS），固定被动模式；不支持隐式 FTPS、主动模式、代理或 SOCKS。
- FTP 主机只提供文件管理，不参与主机概况、批量执行或编排任务。
- 交互式代码块只支持当前激活终端；批量执行和编排任务没有 PTY。
- 内置编辑器最大支持 32 MB，只处理 UTF-8、UTF-16 和 GB18030 文本。
- `ProxyCommand` 暂不支持；`ProxyJump` 支持多级串联，但跳板机必须已有可用凭据。
- 主机概况按 Linux `/proc` 和常用系统命令采集；BSD/macOS 主机可能只显示连接信息。

完整列表见 [docs/LIMITS.md](docs/LIMITS.md)。

## 文档

- [功能详解](docs/FEATURES.md)
- [界面截图](docs/UI.md)
- [更新记录](CHANGELOG.md)
- [性能实测](docs/PERFORMANCE.md)
- [测试说明](docs/TESTING.md)
- [数据与安全](docs/SECURITY.md)
- [已知限制](docs/LIMITS.md)

## 测试

```bash
go test ./...
```

测试会在进程内启动真实 SSH/SFTP/FTP 服务器和本地 PTY Shell，覆盖认证、凭据回退、主机密钥、任务执行、文件传输、终端协议、多语言、原生 UI 和崩溃恢复。完整的测试范围和性能压测说明见 [docs/TESTING.md](docs/TESTING.md) 与 [docs/PERFORMANCE.md](docs/PERFORMANCE.md)。
