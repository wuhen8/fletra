# 编排 1000 台性能实测

测试日期：2026-11-21。测试对象是 Fletra 的「编排」：每条编排对 N 台主机各建一条一次性 SSH 连接，SFTP 上传脚本，执行 Shell/Python，收集 stdout/stderr，最后打包结果 ZIP。

## 测试环境

- 2 vCPU、4GB 内存的 Linux 虚拟机，`ulimit -n = 2048`
- SSH/SFTP fixture 跑在同一进程内，回环地址，正常 RTT 接近 0
- 1000 条独立主机记录全部指向同一个 fixture；主机记录预先创建，创建耗时不计入执行耗时
- 每条编排只执行 `echo perf-ok`，无输入文件、无结果路径；但仍然完整走建连、SFTP 握手、mkdir、上传脚本、exec、读取输出、关闭连接、写本地日志、ZIP 打包
- 执行日志默认关闭；单独测了一组开启执行日志的结果

两种 fixture 模式：

- `client-fast`：exec 请求直接返回固定输出，不启动远端 shell。它测的是客户端调度、SSH/SFTP、结果收集和打包，不受本机 2 vCPU 跑 1000 个 shell 进程的限制。
- `real-shell`：exec 请求真的启动 `/bin/sh` 执行上传的脚本。它把本机当作 1000 台远端主机，因此本机 CPU 也会被 1000 个 shell 进程消耗，适合看端到端闭环，不代表真实远端主机 CPU 不在客户端。

## 本机回环（RTT≈0）

| 并发 | 总耗时 | 主机阶段 | ZIP 打包 | 每台 P50 | P95 | 峰值 FD | 运行后 HeapAlloc |
|---:|---:|---:|---:|---:|---:|---:|---:|
| 8 | 1.006s | 0.962s | 43ms | 6ms | 12ms | 29 | 4.9MB |
| 16 | 0.997s | 0.956s | 42ms | 13ms | 21ms | 47 | 11.5MB |
| 32 | 1.213s | 1.151s | 62ms | 32ms | 45ms | 86 | 11.4MB |
| 64 | 0.940s | 0.887s | 53ms | 50ms | 64ms | 159 | 9.8MB |
| 128 | 0.937s | 0.884s | 53ms | 101ms | 129ms | 321 | 5.9MB |

- 1000 台全部成功，失败 0，结果 ZIP 0.30MB
- 8 到 128 并发都在 0.94–1.21s 完成，客户端路径已经接近本机测试环境的固定开销
- 128 并发峰值 FD 321，远低于 `ulimit -n = 2048`；一次性连接用完即关，不在连接池里保留 1000 条连接

真实执行 shell（本机 2 vCPU 同时跑 1000 个 `sh` 进程）：

| 并发 | 总耗时 | 主机阶段 | ZIP 打包 | 每台 P50 | P95 | 峰值 FD |
|---:|---:|---:|---:|---:|---:|---:|
| 16 | 3.624s | 3.571s | 53ms | 41ms | 107ms | 75 |
| 32 | 4.468s | 4.407s | 61ms | 105ms | 252ms | 107 |
| 64 | 4.715s | 4.663s | 52ms | 273ms | 403ms | 184 |

这段 4s 基本是 2 vCPU 跑 1000 个本地 shell 进程的 CPU 上限，约 250 台/秒；继续加并发不会更快。真实环境中 shell 跑在 1000 台远端主机上，客户端不承担这部分 CPU，因此更接近上面的 `client-fast` 表。

## 模拟网络 RTT

用测试进程内的延迟代理给每个 TCP 流加固定单向延迟，近似一条 RTT 为 20ms / 50ms 的链路。代理和被测客户端在同一个测试进程内，峰值 FD 包含代理两端的 socket，所以高于真实客户端。

20ms RTT：

| 并发 | 总耗时 | 主机阶段 | ZIP 打包 | 每台 P50 | 峰值 FD |
|---:|---:|---:|---:|---:|---:|
| 16 | 25.337s | 25.243s | 94ms | 369ms | 94 |
| 32 | 12.924s | 12.829s | 95ms | 368ms | 203 |
| 64 | 6.919s | 6.815s | 105ms | 381ms | 332 |
| 128 | 4.223s | 4.127s | 97ms | 418ms | 649 |

50ms RTT：

| 并发 | 总耗时 | 主机阶段 | ZIP 打包 | 每台 P50 | 峰值 FD |
|---:|---:|---:|---:|---:|---:|
| 64 | 15.782s | 15.633s | 149ms | 882ms | 358 |
| 128 | 8.363s | 8.225s | 138ms | 908ms | 692 |

- 高 RTT 下，总耗时近似 `1000 / 并发 × 每台 P50`；提高并发能直接减少批数
- 1000 台、20ms RTT：32 并发 12.9s，64 并发 6.9s，128 并发 4.2s
- 1000 台、50ms RTT：64 并发 15.8s，128 并发 8.4s
- 50ms RTT、128 并发峰值 FD 692（含代理），仍在 2048 以内；真实客户端只有一份 SSH socket，FD 更低

## 从探测式认证改为显式凭据

旧实现是 `AuthAuto`，会在每台主机的每次建连前重新探测：

- 6 个常见 SSH Agent socket 路径 `stat`
- 4 个 `~/.ssh/id_*` 默认私钥路径 `stat`

在正常桌面文件系统上这是微秒级；但在这台虚拟机上单次 `stat` 约 1.5ms，1000 台就是约 1 万次探测。旧结果是创建 1000 条主机记录约 30s，1000 台执行 9–11s，而且每台耗时随并发线性增长。

现在的边界是“对目标主机无侵入、必须显式配置”：

- 删除 SSH Agent 支持，不再连接 `SSH_AUTH_SOCK`、1Password、Secretive、gpg-agent 等外部 agent
- 删除 `~/.ssh/id_*` 默认身份探测，私钥必须由主机、凭据或默认凭据明确给出
- `自动` 模式只在“已配置的私钥”和“已配置的密码”之间选择，不会读本机任何默认身份
- 建连 socket 设置 `TCP_NODELAY`，避免 SSH/SFTP 小包等待 Nagle/延迟 ACK
- 编排远端临时目录在结果下载后清理，不在目标机留下长期文件

结果：

- 创建 1000 条主机记录约 0.9s
- 1000 台客户端路径 0.94–1.21s
- 1000 台真实 shell 3.6–4.7s（受本机 2 vCPU 跑 1000 个 shell 进程限制）

开启执行日志（每台追加一行 JSONL）会增加约 0.3–0.6s，主要来自每条日志的 `fsync`；默认关闭。

## 复现

```bash
# 默认：1000 台，8/16/32/64/128 并发，client-fast
FLETRA_PERF=1 go test -run TestFlowPerf1000 -v -timeout 10m

# 只测一个并发值
FLETRA_PERF=1 FLETRA_PERF_HOSTS=1000 FLETRA_PERF_CONCURRENCY=64 \
  go test -run TestFlowPerf1000 -v -timeout 10m

# 模拟 20ms RTT
FLETRA_PERF=1 FLETRA_PERF_RTT_MS=20 FLETRA_PERF_CONCURRENCY=64 \
  go test -run TestFlowPerf1000 -v -timeout 10m

# 真实执行上传的 shell 脚本
FLETRA_PERF=1 FLETRA_PERF_REAL_EXEC=1 FLETRA_PERF_CONCURRENCY=32 \
  go test -run TestFlowPerf1000 -v -timeout 10m

# 开启执行日志
FLETRA_PERF=1 FLETRA_PERF_LOG=1 FLETRA_PERF_CONCURRENCY=32 \
  go test -run TestFlowPerf1000 -v -timeout 10m
```

环境变量：

- `FLETRA_PERF_HOSTS`：主机数，默认 1000
- `FLETRA_PERF_CONCURRENCY`：只跑一个并发值；不设置时跑 8/16/32/64/128
- `FLETRA_PERF_RTT_MS`：给回环链路加固定 RTT，单位毫秒
- `FLETRA_PERF_REAL_EXEC`：设置后 fixture 真正启动 shell；默认只返回固定输出
- `FLETRA_PERF_LOG`：设置后开启执行日志

## 限制

- 回环 RTT 接近 0，真实公网还要叠加握手、SFTP 往返和带宽；本报告的 20/50ms 是粗略延迟模型，不是线上 SLA
- 延迟代理按 TCP 流 chunk 加固定延迟，和真实网络的拥塞、丢包、TLS/SSH 重传不同
- 远端主机的 CPU、磁盘、脚本本身耗时没有建模；1000 台同时跑重脚本时，远端才是主要变量
- ZIP 打包是单线程，但 1000 台空结果只有 0.30MB，实测 50–137ms；输入文件或结果文件很大时，传输和压缩会成为新瓶颈
