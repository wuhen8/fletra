# 界面截图

窗口默认 1360×880，采用终端优先布局：启动后直接进入本地终端，只有一个标签时不显示标签栏；按 `Cmd/Ctrl+T` 或从底栏打开第二个终端后才出现标签栏，标签栏显示运行中的终端并支持拖拽排序、拖出为独立窗口和右键关闭/重连。主窗口没有左侧导航栏和页面总览：终端画布全出血贴合窗口顶部、左右边缘和底部 24px 高的全局工具栏，没有外边距、圆角外框、白色边框或顶部提示行。工具栏保留 24×24 按钮与 18px 图标，仅压缩外边距；左侧「主机 / 编排 / 任务」在工具栏下方展开紧凑列表（工具栏保持在上，面板向下展开），右侧「SFTP / 主机概况」打开右侧 dock 抽屉，「代码块 / 命令输入」复用同一底部面板高度，「设置」在独立原生窗口打开；主机、编排、任务列表与右侧抽屉互斥，列表超出高度时在面板内滚动。

窗口最小尺寸随右侧抽屉和页面类型联动：终端无抽屉时 360×260，只留终端与底栏，可以像系统终端一样缩到很小；打开右侧 SFTP/概况抽屉后为 580×440；批量等非终端页面为 760×540。窄窗口下任务的主机选择卡和右侧 SFTP 侧栏不会重叠。单标签隐藏标签栏；设置、编排编辑和任务编辑在独立原生窗口打开，主窗口关闭最后一个标签后回到本地终端空状态。主机页没有独立标题栏，标签栏直接显示主机名和绿/红连接点；终端画布从标签栏下方全出血直达底部工具栏，没有外框或提示行。FTP 主机页去掉重复的主机头栏，文件工具栏直接从标签栏下方开始。文件选中后不再出现底部编辑/下载操作栏，文件列表紧接上传工具栏，编辑、下载、重命名和删除都在文件右键菜单里。主机标签右键菜单可「重连」；关闭连接中的标签会立即取消，不等待网络。

窗口默认 1360×880。最小尺寸随右侧抽屉展开联动：左右侧栏都收起时最小 360×300，只留左右两条图标栏和终端，可以像系统终端一样缩到很小；展开左侧栏后最小 608×300；再打开右侧 SFTP/概况侧栏后按侧栏宽度继续抬高（左栏收起时 700×440，两栏都展开时 948×440）。窄窗口下主机表会自动收窄分组、认证、状态和密钥列，避免主机名被挤成省略号；任务的主机选择卡和 SFTP 侧栏在最小宽度下也不会重叠。总览不显示顶栏和标签栏；设置作为标签页打开，关闭后回到相邻标签或总览。主机页没有独立标题栏，标签栏直接显示主机名和绿/红连接点；终端画布从标签栏下方直达底部的深色终端工具栏，命令发送器收起时终端仍占主要高度。FTP 主机页去掉重复的主机头栏，文件工具栏直接从标签栏下方开始。文件选中后不再出现底部编辑/下载操作栏，文件列表紧接上传工具栏，编辑、下载、重命名和删除都在文件右键菜单里。主机标签右键菜单可「重连」；关闭连接中的标签会立即取消，不等待网络。

![最小窗口下的终端](ui-0.1.80/rails-360.png)

| 编排资源包（填写结果路径） | 编排资源包（只执行） | 任务（选择主机并运行） | 任务运行中（日志默认收起） |
|---|---|---|---|
| ![编排资源包](ui-0.1.58/flow-1200.png) | ![只执行编排包](ui-0.1.58/flow-run-only-1200.png) | ![任务](ui-0.1.58/task-1200.png) | ![任务运行中](ui-0.1.58/task-running.png) |

点击主机卡片展开该主机的输出，再点主机标题收回：

![任务输出日志展开](ui-0.1.58/task-log-open.png)

任务失败后可以逐台或一次重试所有失败主机，也可以导出本次运行的 CSV：

![任务失败重试与导出](ui-0.1.58/task-failed.png)

| 命令输入 | 代码块列表（右上角加号新增） | 代码块编辑 | 代码块行右键菜单 |
|---|---|---|---|
| ![命令输入](ui-0.1.58/host-sender.png) | ![代码块列表](ui-0.1.58/host-blocks.png) | ![代码块编辑](ui-0.1.58/command-blocks-modal.png) | ![代码块行右键菜单](ui-0.1.58/block-context-menu.png) |

代码块用动作占位符描述回车、等待提示和加密输入。编辑器不再列代码块或显示执行预览：插入操作收进弹出菜单，加密变量用带搜索的可滚动选择器，格式错误直接在编辑框内标红：

| 插入操作菜单 | 加密变量选择 | 多变量滚动与搜索 |
|---|---|---|
| ![插入操作菜单](ui-0.1.58/command-insert-menu.png) | ![加密变量选择](ui-0.1.58/command-secret-picker.png) | ![多变量滚动](ui-0.1.58/command-secret-picker-many.png) |

| 格式错误标红 | 最小窗口下的编辑器 | English 插入菜单 | English 加密变量选择 |
|---|---|---|---|
| ![格式错误标红](ui-0.1.58/command-block-error.png) | ![最小窗口下的交互式代码块](ui-0.1.58/command-blocks-interactive-760.png) | ![English 插入菜单](ui-0.1.58/command-insert-menu-en.png) | ![English 加密变量选择](ui-0.1.58/command-secret-picker-en.png) |

终端拖选按实际字符单元格定位，选中即高亮，可直接复制；显式复制后高亮会清除，下一次 Ctrl+C 直接发送 SIGINT：

![终端拖选复制](ui-0.1.58/terminal-selection.png)

![双宽字符拖选](ui-0.1.96/terminal-selection.png)

同一台主机可以同时打开多个独立终端标签，标题用 `· 2` 区分；关闭其中一个不会结束其他会话：

![同主机多终端会话](ui-0.1.101/multi-session.png)















![拖回主窗口时的标签落点预览](ui-0.1.137/merge-preview.png)

![去掉自绘顶栏的独立终端窗口](ui-0.1.137/detached-window.png)

![独立终端右键菜单里的合并入口](ui-0.1.137/context-menu.png)


![两个主机标签各自记忆 SFTP 抽屉](ui-0.1.136/per-tab-sftp.png)
























![统一的弹窗样式](ui-0.1.106/modals.png)

文件编辑器改成非模态浮窗，窗口可以拖动，多个文件在同一个窗口里用标签切换，窗口外仍可直接操作终端：

![多标签文件编辑器](ui-0.1.98/editor-tabs.png)

终端外观可配置字体、字号、行高、内边距、配色、光标和回滚缓冲，修改实时预览：

| 终端外观设置 | 浅色配色与竖线光标 |
|---|---|
| ![终端外观设置](ui-0.1.87/appearance.png) | ![浅色终端](ui-0.1.87/light.png) |

终端底部工具栏右侧是代码块和命令输入两个图标，鼠标悬停会显示用途：

![终端工具栏悬停提示](ui-0.1.58/host-dock-tooltip.png)

| Telnet 主机 | 串口主机 | Telnet 主机编辑 | 串口主机编辑 |
|---|---|---|---|
| ![Telnet 终端](ui-0.1.58/host-telnet.png) | ![串口终端](ui-0.1.58/host-serial.png) | ![Telnet 表单](ui-0.1.58/host-telnet-form.png) | ![串口表单](ui-0.1.58/host-serial-form.png) |

| FTP 文件管理 | FTP 主机编辑 |
|---|---|
| ![FTP 文件管理](ui-0.1.58/ftp-host.png) | ![FTP 主机编辑](ui-0.1.58/ftp-form.png) |

| 单击选中 | 主机右键菜单 |
|---|---|
| ![单击选中](ui-0.1.84/hosts.png) | ![主机右键菜单](ui-0.1.84/host-menu.png) |

| 主机与分组多选 | SFTP 侧栏 |
|---|---|
| ![侧栏多选](ui-0.1.84/selection.png) | ![SFTP 侧栏](ui-0.1.58/sftp.png) |

| SFTP 传输队列 | 多行粘贴确认 |
|---|---|
| ![传输队列](ui-0.1.113/transfer-queue.png) | ![粘贴确认](ui-0.1.113/paste-confirm.png) |

| Agent 终端 | 编辑 Agent | MQTT Agent 设置 |
|---|---|---|
| ![Agent 终端](ui-0.1.67/agent-command.png) | ![编辑 Agent](ui-0.1.67/agent-modal.png) | ![MQTT Agent 设置](ui-0.1.67/agent-settings.png) |

![最小窗口下的 Agent 终端](ui-0.1.67/agent-command-900.png)

| English Agent terminal | English MQTT settings |
|---|---|
| ![English Agent terminal](ui-0.1.67/agent-en-command.png) | ![English MQTT settings](ui-0.1.67/agent-settings-en.png) |

| 内置文件编辑器 | 主机概况 |
|---|---|
| ![内置编辑器](ui-0.1.58/editor.png) | ![主机概况](ui-0.1.58/host-stats.png) |

| 本地终端 | 深色本地终端 |
|---|---|
| ![本地终端](ui-0.1.58/local.png) | ![深色本地终端](ui-0.1.58/local-dark.png) |

| 本地终端命令发送器 | 本地终端发送目标 |
|---|---|
| ![本地终端命令发送器](ui-0.1.58/local-sender.png) | ![本地终端发送目标](ui-0.1.58/local-target-menu.png) |

| 本地 SSH 临时目标 | 本地 SSH 打开 SFTP |
|---|---|
| ![本地 SSH 临时目标](ui-0.1.74/local-ssh.png) | ![本地 SSH 打开 SFTP](ui-0.1.74/local-ssh-files.png) |

| English local SSH | 本地 SSH 打开 SFTP |
|---|---|
| ![English local SSH](ui-0.1.74/local-ssh-en.png) | ![本地 SSH 打开 SFTP](ui-0.1.74/local-ssh-files.png) |

| 分组右键菜单 | 关闭 SSH 会话 |
|---|---|
| ![分组右键菜单](ui-0.1.58/group-menu.png) | ![关闭 SSH 会话](ui-0.1.58/tab-close-confirm.png) |

| 标签右键菜单 |
|---|
| ![标签右键菜单](ui-0.1.58/tab-context-menu.png) |

| 设置 | 任务日志设置 | 深色模式 | 空状态 |
|---|---|---|---|
| ![设置](ui-0.1.58/settings.png) | ![任务日志设置](ui-0.1.58/settings-logs.png) | ![深色总览](ui-0.1.58/overview-dark.png) | ![空状态](ui-0.1.58/empty.png) |

| 加密变量 | 查看加密变量 |
|---|---|
| ![加密变量](ui-0.1.58/settings-secrets.png) | ![查看加密变量](ui-0.1.58/secret-reveal.png) |

英文界面：

| English overview | English task | Language settings |
|---|---|---|
| ![English overview](ui-0.1.58/overview-en.png) | ![English task](ui-0.1.58/task-1200-en.png) | ![Language settings](ui-0.1.58/settings-language-en.png) |

![English FTP file workspace](ui-0.1.58/ftp-host-en.png)


| 文件编辑器独立原生窗口 | 终端标签独立原生窗口 |
|---|---|
| ![文件编辑器独立窗口](ui-0.1.135/editor-window.png) | ![终端标签独立窗口](ui-0.1.135/terminal-detached.png) |
