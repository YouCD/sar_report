# sysstat `sa` 二进制文件格式分析

> 本文档记录对 sysstat `sa` 二进制数据文件的格式分析过程与结论，
> 用于在 Go 中直接解析 `sa` 文件、摆脱对 `sadf` 外部命令的依赖。
>
> 分析依据：
> - sysstat 12.7.5 源码（`sa.h`、`rd_stats.h`、`activity.c`、`sa_common.c`）
> - 实测文件：本机 `/var/log/sa/sa12`（sysstat 12.7.5.0 生成，52105 字节）
>
> 结论均已用真实文件字节验证。

## 1. 总体布局

```
| file_magic   (固定 76 字节)
| file_header  (大小 = file_magic.header_size，实测 336 字节)
| file_activity × sa_act_nr  (每个 36 字节)
| [extra_desc 链]            (仅当 file_header.extra_next != 0 时存在)
| record × N                 (每条记录见第 4 节)
```

注意：**file_magic 是 76 字节，不是 68**。常见资料误传为 68，按 68 读取会把
file_header 整体错位 8 字节。正确大小 = 2+2+4+4+4+12+48(pad) = 76。

## 2. file_magic（76 字节，偏移 0）

| 偏移 | 字段 | 类型 | 说明 / 实测值 |
|---|---|---|---|
| 0 | sysstat_magic | u16 | `0xd596`（字节序不同时为交换值 `0x96d5`） |
| 2 | format_magic | u16 | `0x2175`（12.x 当前格式） |
| 4 | sysstat_version | u8 | 12 |
| 5 | sysstat_patchlevel | u8 | 7 |
| 6 | sysstat_sublevel | u8 | 5 |
| 7 | sysstat_extraversion | u8 | 0 |
| 8 | header_size | u32 | file_header 字节数，实测 **336** |
| 12 | upgraded | u32 | 0（非 `sadf -c` 转换文件） |
| 16 | hdr_types_nr[3] | u32×3 | file_header 的 (u64数, u32/ul数, u32数) = {1,1,12} |
| 28 | pad[48] | u8×48 | 全零 |

魔数校验：`sysstat_magic==0xd596` 且 `format_magic==0x2175` 才解析，
否则报"不支持的文件版本"。两个魔数都可能字节序颠倒，需同时检测。

## 3. file_header（偏移 76，长度 = header_size）

64 位机（`sa_sizeof_long == 8`）下的实测偏移：

| 偏移 | 字段 | 类型 | 实测值 (sa12) |
|---|---|---|---|
| 0 | sa_ust_time | u64 | 1718174395（2024-06-12 06:39:55 UTC） |
| 8 | sa_hz | u64 (aligned 8) | 100 |
| 16 | sa_cpu_nr | u32 (aligned 8) | 9 |
| 20 | sa_act_nr | u32 | 39（活动数，决定活动列表长度） |
| 24 | sa_year | i32 | **124 = 年份-1900**（2024），不是 2024 |
| 28 | act_types_nr[3] | u32×3 | {0,0,9} → file_activity 是 9 个 u32 = 36 字节 |
| 40 | rec_types_nr[3] | u32×3 | {2,0,1} → record_header = 2×u64+1×u32+4×u8 = 24 字节 |
| 52 | act_size | u32 | 36（与上互证） |
| 56 | rec_size | u32 | 24（与上互证） |
| 60 | extra_next | u32 | 0（活动列表后无 extra 结构） |
| 64 | sa_day | u8 | 12 |
| 65 | sa_month | u8 | 5（0 起，即 6 月） |
| 66 | sa_sizeof_long | u8 | 8（64 位；4 表示 32 位文件） |
| 67 | sa_sysname[UTSNAME_LEN] | str | "Linux" |
| … | sa_nodename / sa_release / sa_machine | str | "YCD-Arch-Linux" / "6.9.2-arch1-1" / "x86_64" |
| … | sa_tzname[TZNAME_LEN] | str | "CST" |

尾部 5 个字符串的总长度 = `header_size - 67`。解析时**不要**假设每个字符串
固定 65 字节（不同发行版 UTSNAME_LEN 不同），按 header_size 整体跳过即可。

## 4. file_activity 列表（偏移 76+header_size）

连续 `sa_act_nr` 个 36 字节结构：

| 偏移 | 字段 | 类型 | 说明 |
|---|---|---|---|
| 0 | id | u32 | 活动 ID（见下表） |
| 4 | magic | u32 | 格式代际，`0x8a + 代际`（0x8a/0x8b/0x8c/0x8d） |
| 8 | nr | u32 | 建文件时的项目数（CPU 数/设备数等） |
| 12 | nr2 | u32 | 子项数（如 A_IRQ 是每 CPU 一份 → nr2=83） |
| 16 | has_nr | u32 | 1 = 每条记录统计前有 u32 计数；0 = 固定 nr |
| 20 | size | u32 | 单个统计结构体的字节数（**以文件为准**） |
| 24 | types_nr[3] | u32×3 | 该结构体 (u64数, ul数, u32数) |

### 活动 ID 表（sa.h）

```
1=A_CPU   2=A_PCSW   3=A_IRQ    4=A_SWAP   5=A_PAGE   6=A_IO
7=A_MEMORY 8=A_KTABLES 9=A_QUEUE 10=A_SERIAL 11=A_DISK 12=A_NET_DEV
13=A_NET_EDEV 14=A_NET_NFS 15=A_NET_NFSD 16=A_NET_SOCK 17=A_NET_IP
18=A_NET_EIP 19=A_NET_ICMP 20=A_NET_EICMP 21=A_NET_TCP 22=A_NET_ETCP
23=A_NET_UDP 24=A_NET_SOCK6 25=A_NET_IP6 26=A_NET_EIP6 27=A_NET_ICMP6
28=A_NET_EICMP6 29=A_NET_UDP6 30=A_PWR_CPU 31=A_PWR_FAN 32=A_PWR_TEMP
33=A_PWR_IN 34=A_HUGE 35=A_PWR_FREQ 36=A_PWR_USB 37=A_FS 38=A_NET_FC
39=A_NET_SOFT 40=A_PSI_CPU ...
```

### sa12 实测关键活动

```
A_CPU      magic=0x8b nr=9  nr2=1 has_nr=1 size=80  types=(10,0,0)
A_MEMORY   magic=0x8b nr=1  nr2=1 has_nr=0 size=136 types=(17,0,0)
A_DISK     magic=0x8c nr=4  nr2=1 has_nr=1 size=80  types=(3,3,8)
A_NET_DEV  magic=0x8d nr=16 nr2=1 has_nr=1 size=80  types=(7,0,1)
A_IRQ      magic=0x8c nr=9  nr2=83 has_nr=1 size=12  ← 注意 nr2=83！
```

## 5. 记录（record）结构

每条记录：

```
| record_header (24 字节)
| [extra_desc 链]     (仅当 record_header.extra_next != 0)
| 统计数据             (R_STATS/R_LAST_STATS)
```

记录类型行为（sadf.c 主输出循环证实）：
- R_STATS(1)/R_LAST_STATS(3)：后跟 extra 链（若有）+ 全部活动统计。
- R_COMMENT(4)：后跟 64 字节注释（MAX_COMMENT_LEN）+ 可选 extra，不产出统计。
- R_RESTART(2)：后跟 4 字节 CPU 数 + 可选 extra；db/json 输出循环**遇到即停止**。
- R_EXTRA*(5..15)：无统计数据。

### record_header（24 字节）

| 偏移 | 字段 | 类型 |
|---|---|---|
| 0 | uptime_cs | u64（开机时间，1/100 秒） |
| 8 | ust_time | u64（epoch 秒） |
| 16 | extra_next | u32（1 = 本记录带 extra 结构） |
| 20 | record_type | u8（1=R_STATS 2=R_RESTART 3=R_LAST_STATS 4=R_COMMENT 5..15=R_EXTRA*） |
| 21 | hour | u8（本机时区，仅 -t 模式使用） |
| 22 | minute | u8 |
| 23 | second | u8 |

**日期/时间推导**（`sa_get_record_timestamp_struct()` 源码证实）：
默认输出（无 -T/-t）直接用 **gmtime(ust_time)** 分解出 date 和 time（tz=UTC），
存盘的 h/m/s **不参与**（只有 -t 模式才用存盘的本机时间覆盖 tm_hour/min/sec）。
Go 解析器：`date = time.Unix(ust,0).UTC().Format("2006-01-02")`，
`timeStr = ...UTC().Format("15:04:05")`，无需目标机器的 TZ 数据库。

### extra_desc 链（24 字节/个 + 数据，6×u32）

```
extra_nr      u32   结构个数
extra_size    u32   单个结构字节数
extra_next    u32   1 = 后面还有下一个 extra_desc
extra_types_nr u32[3]
```

链式读取：读 desc → 跳过 `extra_nr × extra_size` 字节 → 若 extra_next 继续。
sadf 源码中 `skip_extra_struct()` 对记录内 extra 结构一律**跳过不解释**。
实测 sa12 的 3 条记录 extra_next 均为 0（无 extra 链）。

**设备名不在文件里**（12.7.x）：
- 磁盘名：stats_disk 只存 major/minor/wwn/part_nr，sadf 显示时调用
  `get_device_name()` → `get_devname(major, minor)` 在**运行机上**读
  /proc/partitions 解析。换机器解析同一文件会解析不出名字。
- 网络名：内嵌在 stats_net_dev 结构体偏移 60 处（见下），可移植。

Go 解析器对磁盘名采用与 sadf 相同的策略：优先读 /proc/partitions 按
major:minor 匹配；匹配失败回退 extra 链（若存在）里的字符串；再失败用
`blk<major>:<minor>` 占位。

### R_STATS 统计数据的读取顺序（源码 `read_file_stat_bunch()` 证实）

**严格按 file_activity 列表顺序**，对第 i 个活动：

```
count = has_nr ? 从文件读 u32 : 活动列表中的 nr
读取 count × nr2 × size 字节
```

sa12 实测验证：每记录 = 24(rec_hdr) + 12×4(__nr_t) + 16691(统计) = 16763 字节，
3 条记录 × 16763 = 50289 字节，与文件大小精确吻合（52105−76−336−1404）。

两个大坑（sa12 实测）：
1. **A_IRQ 的 nr2=83**：单条 IRQ 记录 = nr × 12 × 83 字节，跳过时必须乘 nr2。
2. **has_nr 的活动每记录都有 u32 前导计数**，设备/接口数可能随时间变化
   （热插拔），不能沿用 header 里的 nr。未知活动按 `size × count × nr2` 跳过。

## 6. 统计结构体布局（64 位，字段顺序即偏移顺序）与换算公式

换算公式全部来自 sysstat 源码（json_stats.c / rd_stats.c / sa_common.c），
已与 sadf 输出逐值核对一致。

**时间间隔 `itv`（单位：1/100 秒）**：
`itv = record[i].uptime_cs − record[i−1].uptime_cs`（**开机时间差分**，不是 wall clock！），
最小取 1。`S_VALUE(prev,curr,itv) = (curr−prev)×100/itv` = 每秒速率。
**首条记录只作基线，不产出统计**（sadf 首条输出即第 2 个采样）。

### stats_cpu（80 字节 = 10 × u64，jiffies 累计值）

| 偏移 | 字段 | 偏移 | 字段 |
|---|---|---|---|
| 0 | cpu_user | 40 | cpu_steal |
| 8 | cpu_nice | 48 | cpu_hardirq |
| 16 | cpu_sys | 56 | cpu_softirq |
| 24 | cpu_idle | 64 | cpu_guest |
| 32 | cpu_iowait | 72 | cpu_guest_nice |

**条目 0 是 "all"**，但 SMP 机上 sadf 会丢弃它、用条目 1..n−1 求和覆盖
（`get_global_cpu_statistics()`）；guest/guest_nice 不计入总和（已含于 user/nice）。

百分比 = Δ字段 / Δtotal × 100，其中
`total = user+nice+sys+idle+iowait+hardirq+steal+softirq`。

**默认 cpu-load 模式**（`json_print_cpu_stats` 的 DISPLAY_CPU_DEF，json_stats.c:277-282，本解析器采用）：
- usr = Δuser/Δtotal（**不减** guest）
- nice = Δnice/Δtotal（**不减** guest）
- **system = Δ(sys+hardirq+softirq)/Δtotal**（irq/soft 合并进 system，json_stats.c:281）
- iowait / steal = Δ字段/Δtotal
- idle = Δidle/Δtotal（cur.idle < prev.idle 则取 0）
- **used = 100 − idle**（本工具用法）

**`-P ALL` 模式**（DISPLAY_CPU_ALL）：user/nice 会减 guest，且 sys/irq/soft/guest 各单列。

### stats_memory（136 字节 = 17 × u64，单位 kB）

17 项完整顺序（偏移 = 序号×8）：

```
0 frmkb       8 bufkb      16 camkb      24 tlmkb      32 frskb
40 tlskb      48 caskb     56 comkb      64 activekb   72 inactkb
80 dirtykb    88 anonpgkb  96 slabkb    104 kstackkb  112 pgtblkb
120 vmusedkb  128 availablekb
```

12.7.5 实测 17×u64=136B，**以 availablekb 结尾**；master 源码第 18 项
shmemkb 不存在于此版本文件，JSON "shared" 字段对旧文件输出 0。
顺序已用 sadf 输出逐值验证（见文档头校验基准）。

推导值（json_print_ram/swap_memory_stats，已逐值验证）：
- `memfree` = frmkb，`avail` = availablekb
- **`memused` = tlmkb − availablekb**（不是 tlm−free−buf−cache！）
- `memused-percent` = (tlmkb−availablekb)/tlmkb × 100
- `buffers` = bufkb，`cached` = camkb，`commit` = comkb
- `commit-percent` = comkb/(tlmkb+tlskb) × 100
- `swpfree` = frskb，**`swpused` = tlskb − frskb**
- `swpused-percent` = (tlskb−frskb)/tlskb × 100
- `swpcad` = caskb，`swpcad-percent` = caskb/(tlskb−frskb) × 100

### stats_disk（80 字节 = 3×u64 + 3×u64(ul,64位) + 8×u32）

| 偏移 | 字段 | 类型 |
|---|---|---|
| 0 | nr_ios | u64 |
| 8 | wwn[0] | u64 |
| 16 | wwn[1] | u64 |
| 24 | rd_sect | ul (64位=8B) |
| 32 | wr_sect | ul |
| 40 | dc_sect | ul |
| 48 | rd_ticks | u32 |
| 52 | wr_ticks | u32 |
| 56 | tot_ticks | u32 |
| 60 | rq_ticks | u32 |
| 64 | major | u32 |
| 68 | minor | u32 |
| 72 | dc_ticks | u32 |
| 76 | part_nr | u32 |

速率计算（itv = uptime_cs 差分，1/100 秒；S_VALUE = Δ×100/itv）：
- `tps` = S_VALUE(nr_ios)
- `rd_sec` = S_VALUE(rd_sect)（扇区/秒）；`rkB` = S_VALUE(rd_sect)/2（512B→kB）
- `wr_sec`/`wkB`、`dc_sec`/`dkB` 同理
- **`util-percent` = S_VALUE(tot_ticks) / 10**（源码注释：内核给的 ticks
  已是毫秒，无需 HZ 换算；实测 80ms/2s → 40 → /10 = 4.0% 与 sadf 一致）
- `await` = (Δrd_ticks + Δwr_ticks + Δdc_ticks) / Δnr_ios（毫秒）
- `avgrq-sz` = (Δrd+wr+dc_sect)/Δnr_ios（扇区）；`areq-sz` = avgrq-sz/2
- `avgqu-sz` = `aqu-sz` = S_VALUE(rq_ticks)/1000
- 设备名**不在结构体里**，sadf 按 major/minor 在运行机上解析（见 5 节）

### stats_net_dev（80 字节 = 7×u64 + 1×u32 + 16B 名称 + 1B duplex + 3B pad）

| 偏移 | 字段 | 类型 |
|---|---|---|
| 0 | rx_packets | u64 |
| 8 | tx_packets | u64 |
| 16 | rx_bytes | u64 |
| 24 | tx_bytes | u64 |
| 32 | rx_compressed | u64 |
| 40 | tx_compressed | u64 |
| 48 | multicast | u64 |
| 56 | speed | u32 |
| 60 | interface[16] | char（NUL 结尾，**接口名内嵌于此**） |
| 76 | duplex | char |

速率（itv 同上）：rxpck/txpck = S_VALUE(rx/tx_packets)；
rxkB = S_VALUE(rx_bytes)/1024；txkB 同理；rxcmp/txcmp/rxmcst = S_VALUE(...)。
`ifutil-percent`（compute_ifutil）：speed=0 → 0；否则 speed_bps = speed×10⁶，
全双工(duplex==2) → max(rx,tx)×800/speed_bps，半双工 → (rx+tx)×800/speed_bps。
rx/tx 为字节/秒。无 speed 信息的接口输出 0。

## 7. 32 位文件

`sa_sizeof_long == 4` 时 ul 类字段为 4 字节，结构体大小不同
（如 stats_disk = 8×3 + 4×3 + 4×8 = 60 字节）。解析器应以
`file_activity.size` 为准读取数据，仅当需要解释字段时按 sizeof_long 选布局。
当前只支持 64 位文件（两台目标机均为 x86_64），32 位文件直接报错。

## 8. 解析算法（Go 实现伪代码）

```
readMagic:  76B → 校验魔数/格式/版本，取 header_size
readHeader: header_size 字节 → sa_cpu_nr, sa_act_nr, sa_hz, sa_sizeof_long
readActs:   sa_act_nr × 36B → 活动列表 (id, has_nr, nr, nr2, size)
records:    循环直到 EOF
  readRecHdr: 24B → type, ust_time, h/m/s, extra_next
  if type != R_STATS: 若是 R_COMMENT 读 64B 注释；R_RESTART 更新 cpu_nr；跳过
  if extra_next: 链式读 extra_desc，捕获 A_DISK 的设备名数组
  for each act in 活动列表:
      n = has_nr ? readU32() : act.nr
      read n × nr2 × size 字节 → 分发到 memory/cpu/disk/netdev 解码器
```

校验基准：对同一文件分别用 `sadf -j -- -r/-u/-d/-n DEV` 与自研解析器
输出对照，四项统计必须一致。已验证：memory 全部字段、CPU all 行、
disk 的 tps/rkB/wkB/util/await/arqsz/aqu、netdev 速率，逐值相等。

## 9. 已知陷阱清单

1. file_magic 是 **76** 字节（非 68）
2. `sa_year` = 年份 − 1900
3. record_header 的 h/m/s 是**本机时区**值，date 需跨天修正
4. A_IRQ 的 nr2=83，跳过记录时漏乘 nr2 会整体错位
5. has_nr 活动每记录有 u32 前导计数，设备数可热插拔变化
6. 网络接口名内嵌在 stats_net_dev 内（偏移 60）；磁盘名在 extra 链
7. CPU 无 "all" 条目，需自行对 CPU 求和
8. 32 位 / 64 位布局不同（sa_sizeof_long 判别）
9. 两个魔数都可能字节序颠倒（跨架构读取时）
10. extra 链可选（extra_next=0 则无），出现时顺序跟随活动列表
11. 文件里没有磁盘设备名，sadf 靠运行机的 /proc/partitions 解析 major/minor
12. itv 用 uptime_cs 差分（开机时间），不是 ust_time 差分
13. memused = tlmkb − availablekb，不是 tlm−free−buf−cache
14. disk util 的 ticks 单位是毫秒（/10 得百分比），不是 jiffies
15. CPU 条目 0 是 "all" 占位，SMP 机上被 1..n−1 求和覆盖
16. 首条记录只作基线，从第 2 条开始才有可输出的速率统计
