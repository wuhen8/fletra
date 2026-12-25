# 代码结构

根目录只保留 `main.go`，业务代码全部在 `internal/` 下按职责分层。包之间通过 `App`、`Store`、`Hub` 和窄接口组合，不再把 UI、SSH、存储、文件传输堆在同一个包里。

| 路径 | 作用 |
|---|---|
| `main.go` | 唯一入口，调用 `internal/ui.Run` |
| `internal/ui/` | 原生窗口、页面路由、主机/文件/编排/任务/设置界面、终端渲染与交互、应用启动 |
| `internal/service/` | 业务服务层：主机与凭据、批量执行、SFTP/FTP 文件操作、SSH 配置同步 |
| `internal/core/` | 应用核心：`App` 组合、SSH 连接池与 Hub、Agent Hub、执行身份、加密变量、串口/Telnet、终端会话与缓冲 |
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
| `internal/localssh/` | 本地 OpenSSH 命令解析、临时目标与控制连接 |
| `internal/serialport/` | 跨平台串口打开与控制线 |
| `internal/term/` | 终端仿真核心 |
| `internal/theme/` | 主题与外观来源 |
| `internal/i18n/` | 中英文词典与语言匹配 |
| `internal/secretname/` | 加密变量命名规范、规范化与引用语法 |
| `internal/secretmask/` | 终端流式输出中的加密变量掩码 |
| `internal/commandblock/` | 交互式命令块解析、密钥引用展开与编辑器预览 |
| `internal/inputqueue/` | 终端输入有界排队与后台写入串行化 |
| `internal/transferfmt/` | 传输大小、速率与剩余时间格式化 |
| `internal/updatecheck/` | GitHub Releases 最新版本检查、版本比较、安装包匹配与加速地址拼接 |
| `internal/termlink/` | 终端渲染行中的可点击链接识别 |
| `internal/termosc/` | 终端 OSC 序列增量扫描 |
| `internal/termproto/` | 终端键盘/鼠标协议编码与远程 DEC 私有模式跟踪 |
| `internal/termsearch/` | 终端逻辑行文本/正则匹配 |
| `internal/pastetext/` | 粘贴文本规范化、围栏解包与行数统计 |
| `internal/ansitext/` | 终端控制序列清理与纯文本规范化 |
| `internal/hostdisplay/` | 主机地址、登录、协议与认证展示文本 |
| `internal/flowpkg/` | 编排脚本规范化与 `.fletraflow` 包导入导出 |
| `internal/migrate/` | 旧数据目录与旧编排路径迁移 |
| `internal/atomicfile/` | 原子写文件 |
| `internal/textenc/` | 文本编码转换 |

`internal/ui` 内部按 `ui_*.go`、`terminal*.go`、`orchestration*.go`、`task*.go` 等文件名分组，只做界面和交互，不直接持有 SSH/SFTP 客户端。较大的模块已按职责拆分：终端拆为状态、渲染、会话、事件和指针等文件，键盘/鼠标协议编码位于 `internal/termproto`；应用壳拆为状态、桌面操作、生命周期、视图、底栏面板、工具窗口、列表行和主区；文件页拆为浏览、导航、编辑器状态、编辑器渲染和文件操作；主机页拆为终端、弹窗、表单和删除；标签栏与编排也各自按操作、渲染、运行和报告分文件。`internal/service` 通过 `core.App` 访问连接与存储，UI 只调用服务方法。

根目录 `architecture_test.go` 会校验 `internal/` 的分层依赖方向（分层表见测试内的 `packageLayers`，依赖只能指向更低层），要求新增内部包必须登记分层且目录与登记保持一致，禁止 UI 反向依赖独立的 `agent` 进程代码，并限制只有 `internal/ui` 与 `internal/theme` 可以导入 MyGo 界面框架；同时要求每个内部包保留带说明的 `doc.go`。交互式命令块解析已从 `internal/ui` 抽到 `internal/commandblock`，加密变量命名与掩码分别抽到 `internal/secretname`、`internal/secretmask`，终端输入队列抽到 `internal/inputqueue`，传输格式化与终端链接识别抽到 `internal/transferfmt`、`internal/termlink`，OSC 扫描、终端搜索和粘贴文本处理抽到 `internal/termosc`、`internal/termsearch`、`internal/pastetext`，终端键盘（Kitty/传统 xterm/Win32 输入模式）、鼠标上报、括号粘贴与 DEC 私有模式跟踪抽到 `internal/termproto`，本地 SSH 命令解析并入 `internal/localssh`，主机展示文本、终端文本清理和编排包导入导出分别抽到 `internal/hostdisplay`、`internal/ansitext`、`internal/flowpkg`，这些包均不依赖界面对象。

每个内部包在 `doc.go` 中声明职责说明。依赖保持单向：`ui → service/core → store/model`，底层协议与工具包（`term`、`textenc`、`atomicfile`、`i18n` 等）不反向依赖界面或服务层。单元测试优先放在实现所在包内，跨层集成与原生界面测试放在 `internal/ui`；测试不通过生产桥接导出反向侵入其他包。

界面框架是 MyGo `v1.0.0-beta.16`（GTK 4 原生渲染，无 WebView）。视图只在结构变化时构建，输入框和终端直接写 signal；窗口壳常驻，主区标签栏、终端/页面正文、底栏面板与独立工具窗口按区域版本重建；主机/编排/任务底部列表使用原生 `ui.List`，空列表支持右键新建；主窗口弹窗使用常驻原生 `DialogBase` 与稳定打开信号，只刷新内容槽位；主机多选使用原生 `ui.Set[string]`，列表和表格使用原生 `ui.List`/`ui.Table`。桥接边界见 [MYGO-1.0-PORT.md](MYGO-1.0-PORT.md)。
