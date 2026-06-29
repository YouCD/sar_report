# SAR Report

SAR 数据统计报告工具 —— 用于分析 `sysstat` 生成的 `sa` 文件数据，生成内存、CPU、磁盘 I/O 和网络流量的统计报告。

## 功能

- **内存统计** — 内存使用率（最小/最大/平均）、可用内存、Swap 使用率
- **CPU 统计** — 用户态/系统态/IO 等待/空闲/总使用率（最小/最大/平均）
- **磁盘 I/O 统计** — 各设备的读写量、TPS、利用率
- **网络流量统计** — 各接口的收发流量、包数、接口利用率
- **汇总统计** — 统计周期内整体内存/CPU 使用率范围

## 前置依赖

- Go 1.25+
- `sysstat` 工具包（提供 `sadf` 命令）
- SAR 二进制数据文件（`sa` 开头后跟数字，如 `sa13`、`sa21`）

## 安装

```bash
go build -o bin/sar_report .
# 或使用 make
make build
```

## 使用方法

```bash
# 统计指定目录下的所有 SAR 文件
./bin/sar_report stats -d /var/log/sysstat

# 只查看内存统计
./bin/sar_report stats -d /var/log/sysstat -m

# 只查看 CPU 统计
./bin/sar_report stats -d /var/log/sysstat -c

# 只查看磁盘统计
./bin/sar_report stats -d /var/log/sysstat -k

# 只查看网络统计
./bin/sar_report stats -d /var/log/sysstat -n

# 输出到文件
./bin/sar_report stats -d /var/log/sysstat -o report.txt
```

### Make 命令

| 命令 | 说明 |
|------|------|
| `make build` | 构建程序 |
| `make run` | 运行默认目录 |
| `make run-dir DIR=<路径>` | 指定目录运行 |
| `make memory` | 只显示内存统计 |
| `make disk` | 只显示磁盘统计 |
| `make network` | 只显示网络统计 |
| `make install` | 安装到 `/usr/local/bin` |
| `make test` | 运行测试 |
| `make lint` | 代码检查 |
| `make build-all` | 跨平台编译 |

## 工作原理

1. 扫描指定目录下的 `sa` 文件
2. 调用 `sadf -j -- <options> <file>` 将二进制 SAR 数据转为 JSON
3. 解析 JSON 并计算各维度的统计指标
4. 使用 `tablewriter` 输出格式化表格报告
