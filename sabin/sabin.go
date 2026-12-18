package sabin

import (
	"encoding/binary"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"
)

// 原生解析 sysstat sa 二进制数据文件，替代对 sadf 外部命令的依赖。
// 格式细节见 docs/sa-binary-format.md，所有换算公式均取自 sysstat 源码
// （json_stats.c / rd_stats.c / sa_common.c / sadf.c），与 sadf -j 输出逐值一致。

const (
	sysstatMagic     = 0xd596
	sysstatMagicSwap = 0x96d5
	formatMagic      = 0x2175
	aCPU             = 1
	aMemory          = 7
	aDisk            = 11
	aNetDev          = 12
	rStats           = 1
	rRestart         = 2
	rLastStat        = 3
	rComment         = 4
	maxCommentLen    = 64
)

// saReader 小端优先的字节读取器；跨字节序文件（magic 翻转）自动交换。
type saReader struct {
	data []byte
	off  int
	swap bool
}

func (r *saReader) u16() uint16 {
	v := binary.LittleEndian.Uint16(r.data[r.off:])
	r.off += 2
	if r.swap {
		return binary.LittleEndian.Uint16([]byte{byte(v >> 8), byte(v)})
	}
	return v
}

func (r *saReader) u32() uint32 {
	v := binary.LittleEndian.Uint32(r.data[r.off:])
	r.off += 4
	if r.swap {
		return binary.LittleEndian.Uint32([]byte{
			byte(v >> 24), byte(v >> 16), byte(v >> 8), byte(v),
		})
	}
	return v
}

func (r *saReader) u64() uint64 {
	v := binary.LittleEndian.Uint64(r.data[r.off:])
	r.off += 8
	if r.swap {
		return binary.LittleEndian.Uint64([]byte{
			byte(v >> 56), byte(v >> 48), byte(v >> 40), byte(v >> 32),
			byte(v >> 24), byte(v >> 16), byte(v >> 8), byte(v),
		})
	}
	return v
}

func (r *saReader) skip(n int) error {
	if n < 0 || r.off+n > len(r.data) {
		return fmt.Errorf("意外的文件结尾（需要 %d 字节，剩余 %d）", n, len(r.data)-r.off)
	}
	r.off += n
	return nil
}

// cstr 读取固定区域内的 NUL 结尾字符串（不移动 off）。
func (r *saReader) cstr(off, max int) string {
	end := off + max
	if end > len(r.data) {
		end = len(r.data)
	}
	b := r.data[off:end]
	for i, x := range b {
		if x == 0 {
			return string(b[:i])
		}
	}
	return string(b)
}

// fileActivity 文件头里的活动列表条目。
type fileActivity struct {
	id    int
	nr    int // 建文件时的项目数
	nr2   int // 子项数（A_IRQ 为 83）
	hasNr int // 1 = 每记录统计前有 u32 计数
	size  int // 单个统计结构体字节数
}

// rawMemory 17 个 u64（12.7.x 布局，无 shmemkb）。
type rawMemory struct {
	frmkb, bufkb, camkb, tlmkb, frskb, tlskb, caskb, comkb,
	activekb, inactkb, dirtykb, anonpgkb, slabkb, kstackkb,
	pgtblkb, vmusedkb, availablekb, shmemkb uint64
}

// rawCPU 10 个 u64（jiffies 累计值）。
type rawCPU struct {
	user, nice, sys, idle, iowait, steal, hardirq, softirq, guest, guestNice uint64
}

// rawDisk 6 个 u64 + 8 个 u32。
type rawDisk struct {
	nrIos, rdSect, wrSect, dcSect                              uint64
	rdTicks, wrTicks, totTicks, rqTicks, major, minor, dcTicks uint32
}

// rawNetDev 7 个 u64 + u32 speed + 16 字节接口名 + duplex。
type rawNetDev struct {
	rxPck, txPck, rxB, txB, rxCmp, txCmp, mcst uint64
	speed                                      uint32
	iface                                      string
	duplex                                     uint8
}

// saSample 一条 R_STATS 记录的原始累计计数器。
type saSample struct {
	ust, uptimeCs uint64
	cpus          []rawCPU
	memory        *rawMemory
	disks         []rawDisk
	nets          []rawNetDev
}

// parseSAFile 解析整个 sa 文件，返回与 sadf -j 相同结构的统计序列。
func ParseFile(path string) (*Sysstat, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	if len(data) < 76 {
		return nil, fmt.Errorf("%s: 文件过小，不是 sa 数据文件", filepath.Base(path))
	}

	r := &saReader{data: data}
	// file_magic（76 字节）
	switch r.u16() {
	case sysstatMagic:
	case sysstatMagicSwap:
		r.swap = true
	default:
		return nil, fmt.Errorf("%s: 不是 sysstat sa 文件", filepath.Base(path))
	}
	if fm := r.u16(); fm != formatMagic {
		return nil, fmt.Errorf("%s: 不支持的文件格式 0x%04x", filepath.Base(path), fm)
	}
	r.off = 8 // 跳过 version/upgraded/hdr_types_nr[3]
	headerSize := int(r.u32())
	if headerSize < 67 || headerSize > 4096 {
		return nil, fmt.Errorf("%s: 非法的 header_size=%d", filepath.Base(path), headerSize)
	}
	if err := r.skip(76 - r.off); err != nil {
		return nil, err
	}

	// file_header（64 位布局，偏移自 header 起点 76）
	r.u64() // sa_ust_time
	r.u64() // sa_hz（aligned 8）
	cpuNr := int(r.u32())
	actNr := int(r.u32())
	r.u32() // sa_year（= 年份-1900）
	r.u32()
	r.u32()
	r.u32() // act_types_nr[3]
	r.u32()
	r.u32()
	r.u32() // rec_types_nr[3]
	r.u32() // act_size
	r.u32() // rec_size
	hdrExtraNext := r.u32()
	r.off += 2 // sa_day / sa_month
	if r.data[r.off] != 8 {
		return nil, fmt.Errorf("%s: 仅支持 64 位 sa 文件（sa_sizeof_long=%d）",
			filepath.Base(path), r.data[r.off])
	}
	r.off++     // sa_sizeof_long → 现在位于 sa_sysname
	r.off += 65 // 跳过 sysname，现在位于 sa_nodename
	nodename := r.cstr(r.off, 65)
	// 直接跳到活动列表，避免逐字节推算 UTSNAME/TZNAME 尾部 padding
	r.off = 76 + headerSize
	_ = cpuNr

	// file_activity 列表
	acts := make([]fileActivity, 0, actNr)
	for i := 0; i < actNr; i++ {
		id := int(r.u32())
		r.u32() // magic（格式代际）
		nr := int(r.u32())
		nr2 := int(r.u32())
		hasNr := int(r.u32())
		size := int(r.u32())
		r.u32()
		r.u32()
		r.u32() // types_nr[3]
		acts = append(acts, fileActivity{id: id, nr: nr, nr2: nr2, hasNr: hasNr, size: size})
	}

	// 文件级 extra 链（活动列表之后，仅当 header.extra_next != 0）
	if hdrExtraNext != 0 {
		if _, err := r.readExtra(); err != nil {
			return nil, err
		}
	}

	partMap, _ := readProcPartitions()

	// 记录循环
	var stats []Statistic
	var prev *saSample
	for r.off < len(r.data) {
		upTime := r.u64()
		ust := r.u64()
		extraNext := r.u32()
		recType := r.data[r.off]
		r.off += 4 // record_type + hour + minute + second

		var extraNames [][]string
		if extraNext != 0 {
			var err error
			extraNames, err = r.readExtra()
			if err != nil {
				return nil, err
			}
		}

		switch recType {
		case rRestart:
			r.u32() // 重启后的 CPU 数
			// sadf 的 db/json 输出循环遇到 R_RESTART 即停止
			return &Sysstat{Hosts: []Host{{Nodename: nodename, Statistics: stats}}}, nil
		case rComment:
			if err := r.skip(maxCommentLen); err != nil {
				return nil, err
			}
			continue
		case rStats, rLastStat:
		default:
			continue
		}

		s := &saSample{ust: ust, uptimeCs: upTime}
		for _, a := range acts {
			count := a.nr
			if a.hasNr != 0 {
				count = int(r.u32())
			}
			total := count * a.nr2 * a.size
			if total < 0 || r.off+total > len(r.data) {
				return nil, fmt.Errorf("%s: 活动 %d 数据越界（count=%d size=%d）",
					filepath.Base(path), a.id, count, a.size)
			}
			switch a.id {
			case aCPU:
				for i := 0; i < count; i++ {
					s.cpus = append(s.cpus, rawCPU{
						user: r.u64(), nice: r.u64(), sys: r.u64(), idle: r.u64(),
						iowait: r.u64(), steal: r.u64(), hardirq: r.u64(), softirq: r.u64(),
						guest: r.u64(), guestNice: r.u64(),
					})
				}
			case aMemory:
				// 兼容 17 字段（136B，无 shmemkb）与 18 字段（144B，含 shmemkb）
				nf := a.size / 8
				if nf > 18 {
					nf = 18
				}
				if nf >= 17 {
					v := make([]uint64, nf)
					for i := range v {
						v[i] = r.u64()
					}
					m := &rawMemory{}
					m.frmkb, m.bufkb, m.camkb, m.tlmkb = v[0], v[1], v[2], v[3]
					m.frskb, m.tlskb, m.caskb, m.comkb = v[4], v[5], v[6], v[7]
					m.activekb, m.inactkb, m.dirtykb, m.anonpgkb = v[8], v[9], v[10], v[11]
					m.slabkb, m.kstackkb, m.pgtblkb, m.vmusedkb = v[12], v[13], v[14], v[15]
					m.availablekb = v[16]
					if nf >= 18 {
						m.shmemkb = v[17]
					}
					// 更新格式多出的尾部字段整体跳过
					if err := r.skip(a.size - nf*8); err != nil {
						return nil, err
					}
					s.memory = m
				} else {
					// 更旧布局：无 availablekb，内存统计不可用
					if err := r.skip(total); err != nil {
						return nil, err
					}
				}
			case aDisk:
				for i := 0; i < count; i++ {
					d := rawDisk{nrIos: r.u64()}
					r.u64() // wwn[0]
					r.u64() // wwn[1]
					d.rdSect = r.u64()
					d.wrSect = r.u64()
					d.dcSect = r.u64()
					d.rdTicks = r.u32()
					d.wrTicks = r.u32()
					d.totTicks = r.u32()
					d.rqTicks = r.u32()
					d.major = r.u32()
					d.minor = r.u32()
					d.dcTicks = r.u32()
					r.u32() // part_nr
					s.disks = append(s.disks, d)
				}
			case aNetDev:
				for i := 0; i < count; i++ {
					n := rawNetDev{
						rxPck: r.u64(), txPck: r.u64(), rxB: r.u64(), txB: r.u64(),
						rxCmp: r.u64(), txCmp: r.u64(), mcst: r.u64(),
						speed: r.u32(),
					}
					n.iface = r.cstr(r.off, 16)
					r.off += 16
					n.duplex = r.data[r.off]
					r.off += 4 // duplex(1) + pad(3)
					s.nets = append(s.nets, n)
				}
			default:
				// 未知/不关心的活动：整体跳过
				if err := r.skip(total); err != nil {
					return nil, err
				}
			}
		}

		if prev != nil {
			stats = append(stats, buildStatistic(prev, s, partMap, extraNames))
		}
		prev = s
	}

	return &Sysstat{Hosts: []Host{{Nodename: nodename, Statistics: stats}}}, nil
}

// readExtra 读取一条 extra_desc 链，返回每个 extra 结构内的字符串内容。
func (r *saReader) readExtra() ([][]string, error) {
	var chains [][]string
	for {
		nr := int(r.u32())
		size := int(r.u32())
		next := r.u32()
		r.u32()
		r.u32()
		r.u32() // types_nr[3]
		if nr > 8192 || size > 1024 {
			return nil, fmt.Errorf("非法的 extra_desc（nr=%d size=%d）", nr, size)
		}
		var names []string
		for i := 0; i < nr; i++ {
			if r.off+size > len(r.data) {
				return nil, fmt.Errorf("extra 结构越界")
			}
			names = append(names, r.cstr(r.off, size))
			r.off += size
		}
		chains = append(chains, names)
		if next == 0 {
			return chains, nil
		}
	}
}

// buildStatistic 用相邻两条采样的累计计数器差值计算速率统计。
// itv = uptime_cs 差分（1/100 秒）；S_VALUE(p,c) = (c-p)*100/itv = 每秒值。
func buildStatistic(prev, cur *saSample, partMap map[string]string, extraNames [][]string) Statistic {
	itv := cur.uptimeCs - prev.uptimeCs
	if itv == 0 {
		itv = 1
	}
	svalue := func(p, c uint64) float64 {
		return float64(c-p) * 100 / float64(itv)
	}
	utc := time.Unix(int64(cur.ust), 0).UTC()

	st := Statistic{
		Timestamp: Timestamp{
			Date:     utc.Format("2006-01-02"),
			Time:     utc.Format("15:04:05"),
			TZ:       "UTC",
			Interval: int((itv + 50) / 100),
		},
	}

	// ---- 内存（即时值，无差分项）----
	if cur.memory != nil {
		m := cur.memory
		mem := &Memory{
			Memfree:  int(m.frmkb),
			Avail:    int(m.availablekb),
			Memused:  int(m.tlmkb - m.availablekb),
			Buffers:  int(m.bufkb),
			Cached:   int(m.camkb),
			Commit:   int(m.comkb),
			Active:   int(m.activekb),
			Inactive: int(m.inactkb),
			Dirty:    int(m.dirtykb),
			Shared:   int(m.shmemkb),
			Swapfree: int(m.frskb),
			Swapused: int(m.tlskb - m.frskb),
		}
		if m.tlmkb > 0 {
			mem.MemusedPercent = float64(m.tlmkb-m.availablekb) / float64(m.tlmkb) * 100
		}
		if m.tlmkb+m.tlskb > 0 {
			mem.CommitPercent = float64(m.comkb) / float64(m.tlmkb+m.tlskb) * 100
		}
		if m.tlskb > 0 {
			mem.SwapusedPercent = float64(m.tlskb-m.frskb) / float64(m.tlskb) * 100
		}
		st.Memory = mem
	}

	// ---- CPU：条目 0 是 all 占位，SMP 机上用 1..n-1 求和覆盖 ----
	if len(cur.cpus) > 0 && len(prev.cpus) > 0 {
		allC, allP := sumCPU(cur.cpus), sumCPU(prev.cpus)
		totC := allC.user + allC.nice + allC.sys + allC.idle + allC.iowait +
			allC.hardirq + allC.softirq + allC.steal
		totP := allP.user + allP.nice + allP.sys + allP.idle + allP.iowait +
			allP.hardirq + allP.softirq + allP.steal
		if totC > totP {
			dtot := float64(totC - totP)
			cpu := CPULoad{CPU: "all"}
			// 严格对齐 json_stats.c 的 DISPLAY_CPU_DEF：user/nice 不减 guest，
			// %system = Δ(sys+hardirq+softirq)/interval（json_stats.c:281）
			cpu.User = float64(allC.user-allP.user) / dtot * 100
			cpu.Nice = float64(allC.nice-allP.nice) / dtot * 100
			cpu.System = float64(allC.sys+allC.hardirq+allC.softirq-
				allP.sys-allP.hardirq-allP.softirq) / dtot * 100
			cpu.Iowait = float64(allC.iowait-allP.iowait) / dtot * 100
			cpu.Steal = float64(allC.steal-allP.steal) / dtot * 100
			if allC.idle >= allP.idle {
				cpu.Idle = float64(allC.idle-allP.idle) / dtot * 100
			}
			st.CPULoad = []CPULoad{cpu}
		}
	}

	// ---- 磁盘 ----
	if len(cur.disks) > 0 {
		disks := make([]Disk, 0, len(cur.disks))
		for i, d := range cur.disks {
			var p *rawDisk
			for j := range prev.disks {
				if prev.disks[j].major == d.major && prev.disks[j].minor == d.minor {
					p = &prev.disks[j]
					break
				}
			}
			if p == nil {
				p = &rawDisk{} // 新注册设备：基线为零
			}
			disk := Disk{
				DiskDevice: diskName(d, partMap, extraNames, i),
				TPS:        svalue(p.nrIos, d.nrIos),
				RdSec:      svalue(p.rdSect, d.rdSect),
				WrSec:      svalue(p.wrSect, d.wrSect),
				DcSec:      svalue(p.dcSect, d.dcSect),
				RkB:        svalue(p.rdSect, d.rdSect) / 2,
				WkB:        svalue(p.wrSect, d.wrSect) / 2,
				DkB:        svalue(p.dcSect, d.dcSect) / 2,
				AvgquSz:    svalue(uint64(p.rqTicks), uint64(d.rqTicks)) / 1000,
				AquSz:      svalue(uint64(p.rqTicks), uint64(d.rqTicks)) / 1000,
			}
			if d.totTicks >= p.totTicks {
				disk.UtilPercent = svalue(uint64(p.totTicks), uint64(d.totTicks)) / 10
			}
			if d.nrIos > p.nrIos {
				dn := float64(d.nrIos - p.nrIos)
				disk.Await = (float64(d.rdTicks-p.rdTicks) + float64(d.wrTicks-p.wrTicks) +
					float64(d.dcTicks-p.dcTicks)) / dn
				disk.AvgrqSz = (float64(d.rdSect-p.rdSect) + float64(d.wrSect-p.wrSect) +
					float64(d.dcSect-p.dcSect)) / dn
				disk.AreqSz = disk.AvgrqSz / 2
			}
			disks = append(disks, disk)
		}
		st.Disk = disks
	}

	// ---- 网络 ----
	if len(cur.nets) > 0 {
		net := &Network{}
		for _, n := range cur.nets {
			var p *rawNetDev
			for j := range prev.nets {
				if prev.nets[j].iface == n.iface {
					p = &prev.nets[j]
					break
				}
			}
			if p == nil {
				p = &rawNetDev{} // 新注册接口：基线为零
			}
			rx := svalue(p.rxB, n.rxB)
			tx := svalue(p.txB, n.txB)
			nd := NetDev{
				Iface:  n.iface,
				Rxpck:  svalue(p.rxPck, n.rxPck),
				Txpck:  svalue(p.txPck, n.txPck),
				RxkB:   rx / 1024,
				TxkB:   tx / 1024,
				Rxcmp:  svalue(p.rxCmp, n.rxCmp),
				Txcmp:  svalue(p.txCmp, n.txCmp),
				Rxmcst: svalue(p.mcst, n.mcst),
			}
			if n.speed > 0 {
				sp := float64(n.speed) * 1e6
				if n.duplex == 2 { // C_DUPLEX_FULL
					if rx > tx {
						nd.IfutilPercent = rx * 800 / sp
					} else {
						nd.IfutilPercent = tx * 800 / sp
					}
				} else {
					nd.IfutilPercent = (rx + tx) * 800 / sp
				}
			}
			net.NetDev = append(net.NetDev, nd)
		}
		st.Network = net
	}

	return st
}

func sumCPU(cpus []rawCPU) rawCPU {
	var s rawCPU
	start := 0
	if len(cpus) > 1 {
		start = 1 // 条目 0 是 all 占位，丢弃
	}
	for _, c := range cpus[start:] {
		s.user += c.user
		s.nice += c.nice
		s.sys += c.sys
		s.idle += c.idle
		s.iowait += c.iowait
		s.steal += c.steal
		s.hardirq += c.hardirq
		s.softirq += c.softirq
		s.guest += c.guest
		s.guestNice += c.guestNice
	}
	return s
}

// diskName 优先按 major:minor 查 /proc/partitions，失败时回退 extra 链里的名字。
func diskName(d rawDisk, partMap map[string]string, extraNames [][]string, idx int) string {
	if name, ok := partMap[fmt.Sprintf("%d:%d", d.major, d.minor)]; ok {
		return name
	}
	for _, chain := range extraNames {
		if idx < len(chain) && chain[idx] != "" {
			return chain[idx]
		}
	}
	return fmt.Sprintf("blk%d:%d", d.major, d.minor)
}

var (
	partitionCache       map[string]string
	partitionCacheLoaded bool
)

// readProcPartitions 解析 /proc/partitions 建立 major:minor -> 设备名映射。
func readProcPartitions() (map[string]string, error) {
	if partitionCacheLoaded {
		return partitionCache, nil
	}
	partitionCache = make(map[string]string)
	data, err := os.ReadFile("/proc/partitions")
	if err != nil {
		partitionCacheLoaded = true
		return partitionCache, err
	}
	lines := strings.Split(string(data), "\n")
	for _, line := range lines[1:] {
		fields := strings.Fields(line)
		if len(fields) < 4 {
			continue
		}
		major, err1 := strconv.Atoi(fields[0])
		minor, err2 := strconv.Atoi(fields[1])
		if err1 != nil || err2 != nil {
			continue
		}
		key := fmt.Sprintf("%d:%d", major, minor)
		if _, exists := partitionCache[key]; !exists {
			partitionCache[key] = fields[3]
		}
	}
	partitionCacheLoaded = true
	return partitionCache, nil
}
