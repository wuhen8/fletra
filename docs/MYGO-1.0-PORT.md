# 迁移到 MyGo 1.0

## 为什么迁

MyGo 0.11.1 在 Linux 上有一个首帧时序 bug：视图画在 GTK 分配出表面尺寸之前，之后没有任何东西再请求下一帧。中文 locale 下字体加载把首帧推后，**必现**——窗口只有框，内容透出桌面壁纸，点和拖动都不会重绘。0.x 线停在 0.11.1，没有补丁。

1.0 线（当前 `v1.0.0-beta.9`）换成 GTK4 + GPU 优先的架构，用同一个重负载测试程序（400 行中文文本、同 StateKey、同窗口尺寸）对照：0.11.1 三次全部空白，beta.9 三次全部正常。

0.2.5 里的 1 像素微调只是绕开它，且被怀疑与 dev 上“窗口能开但点不动”有关，已在本分支删除。

## 实测工作量

用 `mygo migrate-ui` 在 46 个文件上做了机械改写，剩下：

- **735 处 `TODO(mygo 1.0)`**，集中在 `ui_tasks.go`(68)、`ui_settings_pages.go`(66)、`ui_host.go`(66)、`ui_app.go`(64)、`ui_files.go`(60)
- **首轮编译 367 个错误**，五类：
  1. `ui.ListState`、`ui.Handle`、`ui.Selection` 等旧类型没有了（约 20 处）
  2. 控件绑定从 `*string` / `*bool` 改成 `*ui.Signal[T]`（约 60 处）
  3. `.Changed(fn)` 改成 `.OnChange(fn)`（约 30 处）
  4. 链式样式（`.Background()`、`.Hovered()`、`.TextColor()`…）改成 `style` 包的属性（数量最多，机械但量大）
  5. 视图里的 `if` / `switch` 只跑一次，要改成 `ui.Show` / `ui.For` / `ui.Dynamic`
- **108 处 `ui.NewTester`**，测试要按 1.0 的 Tester 重写

## 关键架构差异

0.11 的模型是“改完状态整棵视图重跑”：`win.Update(fn)` 执行 `fn` 后重建 Content。Fletra 的 `desk.update()` 就是靠这个。

1.0 的视图**只跑一次**，变化靠 signals 驱动。

移植策略：根视图包一层 `ui.Dynamic`，读一个版本信号；`desk.update(fn)` 改为“执行 fn + 版本号 +1”，保持现有“状态改完重建”的写法不变。等移植稳定后，再把热点区域逐块换成细粒度信号。这样 735 处 TODO 里的“结构 if”可以先用重建兜住，不必一次改成响应式。

## 阶段

1. **语法层**：`migrate-ui` + 手工消掉 367 个编译错误，`go build ./...` 通过
2. **启动层**：主窗口、主题、左侧导航、主机列表能渲染
3. **终端**：1.0 有 `Canvas` 和 `Painter`，但绘制接口与 0.11 不同，按行画布和文本网格要重接
4. **其余界面**：编辑器、分离终端、设置页、编排、文件管理
5. **测试**：Tester 迁移，恢复 `go test ./...`
6. **打包**：Linux 改为 GTK4 运行时依赖（libgtk-4），三平台构建与 Release

## 风险

- 1.0 还是 beta，API 可能继续变，移植期间要锁版本
- 终端渲染是最大不确定项：每行一个 Canvas 的做法在 1.0 里是否还划算，要实测
- Linux 发行包从 GTK3 换成 GTK4，老系统（Debian 12 以下）可能要多装依赖

## 分支

`mygo-v1`。`main` 保留 0.2.5 的兜底，直到移植能跑起来再合并；合并时一并删除 `internal/ui/first_frame_*.go`（本分支已删）。
