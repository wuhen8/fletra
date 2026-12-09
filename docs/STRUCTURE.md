# 代码结构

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

界面框架固定在 MyGo `v0.11.1`，这是 0.x 线的最后一个发布。MyGo `v1.0`（beta）是按保留模式重写的另一套 API：视图函数不再接收 `ui.Context`、状态改为 signal、颜色和尺寸移到 `style` 包，没有兼容层。升级意味着重写 `internal/ui` 的全部界面代码，因此没有直接改版本；移植需要单开分支，先拿一个独立窗口试点。
