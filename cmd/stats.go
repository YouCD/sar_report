package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/spf13/cobra"

	"sar_report/sabin"
)

// 命令行参数
var (
	sarDir      string
	outputFile  string
	showMemory  bool
	showCPU     bool
	showDisk    bool
	showNetwork bool
)

var statsCmd = &cobra.Command{
	Use:   "stats",
	Short: "统计 SAR 数据",
	Args:  cobra.ArbitraryArgs, // 位置参数用作磁盘设备/网卡接口名筛选
	Long: `统计指定目录下的所有 SAR 文件，生成内存、CPU、磁盘、网络统计报告。

支持按设备名筛选（与 sar 一致）：
  stats --dir /var/log/sa -d sda sdb      只看 sda、sdb 两块磁盘
  stats --dir /var/log/sa -n ens192       只看 ens192 网卡
  stats --dir /var/log/sa -d nvme0n1      前缀匹配，含 nvme0n1p1/p2 等分区`,
	Run: func(cmd *cobra.Command, args []string) {
		// 如果没有指定任何统计类型，则显示全部
		if !showMemory && !showCPU && !showDisk && !showNetwork {
			showMemory = true
			showCPU = true
			showDisk = true
			showNetwork = true
		}

		// 查找所有 sa* 文件（排除 sar* 文本文件）
		files, err := findSAFiles(sarDir)
		if err != nil {
			fmt.Printf("查找文件失败: %v\n", err)
			os.Exit(1)
		}

		if len(files) == 0 {
			fmt.Printf("目录 %s 中没有找到 sa* 文件\n", sarDir)
			os.Exit(1)
		}

		// 处理每个文件
		results := make([]*SARFileResult, 0, len(files))
		for _, file := range files {
			result := processSAFile(file)
			if result != nil {
				results = append(results, result)
			}
		}

		// 按日期排序
		sort.Slice(results, func(i, j int) bool {
			return results[i].Date < results[j].Date
		})

		// 位置参数作为设备/接口名筛选（与 sar -d <dev> / sar -n DEV <iface> 一致）。
		// 精确或前缀匹配；名字只会命中磁盘或网卡其中一个域，故同组参数可同时用于 -d 和 -n。
		if len(args) > 0 {
			match := func(name string) bool {
				for _, f := range args {
					if name == f || strings.HasPrefix(name, f) {
						return true
					}
				}
				return false
			}
			for _, r := range results {
				for dev := range r.Disk {
					if !match(dev) {
						delete(r.Disk, dev)
					}
				}
				for iface := range r.Network {
					if !match(iface) {
						delete(r.Network, iface)
					}
				}
			}
		}

		// 输出统计报告
		// 如果指定了输出文件，将 stdout 重定向到该文件
		if outputFile != "" {
			f, err := os.Create(outputFile)
			if err != nil {
				fmt.Printf("创建输出文件失败: %v\n", err)
				os.Exit(1)
			}
			oldStdout := os.Stdout
			os.Stdout = f
			defer func() {
				f.Close()
				os.Stdout = oldStdout
			}()
		}

		printReport(results)
	},
}

func init() {
	rootCmd.AddCommand(statsCmd)

	// 必需参数
	statsCmd.Flags().StringVar(&sarDir, "dir", "/home/ycd/Downloads/pve/180", "SAR 文件目录")
	statsCmd.Flags().StringVarP(&outputFile, "output", "o", "", "输出文件路径（可选，默认输出到终端）")

	// 可选参数：统计类型
	statsCmd.Flags().BoolVarP(&showMemory, "memory", "m", false, "只显示内存统计")
	statsCmd.Flags().BoolVarP(&showCPU, "cpu", "c", false, "只显示CPU统计")
	statsCmd.Flags().BoolVarP(&showDisk, "disk", "d", false, "只显示磁盘统计（与 sar -d 一致）；后可接设备名筛选，如 -d sda sdb")
	statsCmd.Flags().BoolVarP(&showNetwork, "network", "n", false, "只显示网络统计；后可接接口名筛选，如 -n ens192")
}

func findSAFiles(dir string) ([]string, error) {
	var files []string
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil, err
	}

	for _, entry := range entries {
		name := entry.Name()
		// 只匹配 sa 开头后面跟数字的文件（如 sa13, sa21），排除 sar 开头的文本文件
		if strings.HasPrefix(name, "sa") && len(name) > 2 {
			// 检查后面是否是数字
			rest := name[2:]
			isSAFile := true
			for _, c := range rest {
				if c < '0' || c > '9' {
					isSAFile = false
					break
				}
			}
			if isSAFile {
				files = append(files, filepath.Join(dir, name))
			}
		}
	}

	sort.Strings(files)
	return files, nil
}

func processSAFile(filePath string) *SARFileResult {
	fileName := filepath.Base(filePath)
	result := &SARFileResult{
		FileName: fileName,
		Disk:     make(map[string]*DiskStats),
		Network:  make(map[string]*NetworkStats),
	}

	// 原生解析 sa 二进制文件，一次读取得到全部统计（无 sadf 依赖）
	memData, err := sabin.ParseFile(filePath)
	if err != nil {
		fmt.Fprintf(os.Stderr, "警告: 解析 %s 失败: %v\n", fileName, err)
		return result
	}
	if len(memData.Hosts) > 0 {
		result.Host = memData.Hosts[0].Nodename
	}

	// 1. 内存统计
	result.Memory = parseMemoryStats(fileName, memData)
	if result.Memory != nil {
		result.Date = result.Memory.Date
	}

	// 2. CPU 统计
	result.CPU = parseCPUStats(fileName, memData)
	if result.CPU != nil && result.Date == "" {
		result.Date = result.CPU.Date
	}

	// 3. 磁盘统计
	diskStats := parseDiskStats(fileName, memData)
	for k, v := range diskStats {
		result.Disk[k] = v
	}
	if result.Date == "" && len(diskStats) > 0 {
		for _, v := range diskStats {
			result.Date = v.Date
			break
		}
	}

	// 4. 网络统计
	netStats := parseNetworkStats(fileName, memData)
	for k, v := range netStats {
		result.Network[k] = v
	}
	if result.Date == "" && len(netStats) > 0 {
		for _, v := range netStats {
			result.Date = v.Date
			break
		}
	}

	return result
}

func parseMemoryStats(fileName string, data *sabin.Sysstat) *MemoryStats {
	if len(data.Hosts) == 0 || len(data.Hosts[0].Statistics) == 0 {
		return nil
	}

	stats := &MemoryStats{
		File: fileName,
	}

	var totalMemPct, totalSwapPct float64
	var totalAvail float64
	count := 0

	for _, host := range data.Hosts {
		for _, s := range host.Statistics {
			if s.Memory == nil {
				continue
			}

			if stats.Date == "" {
				stats.Date = s.Timestamp.Date
			}

			memPct := s.Memory.MemusedPercent
			if stats.MinMemUsedPct == 0 || memPct < stats.MinMemUsedPct {
				stats.MinMemUsedPct = memPct
			}
			if memPct > stats.MaxMemUsedPct {
				stats.MaxMemUsedPct = memPct
			}
			totalMemPct += memPct

			avail := s.Memory.Avail
			if stats.MinAvail == 0 || avail < stats.MinAvail {
				stats.MinAvail = avail
			}
			if avail > stats.MaxAvail {
				stats.MaxAvail = avail
			}
			totalAvail += float64(avail)

			// Swap 统计（如果存在）
			if s.Memory.SwapusedPercent > 0 {
				swapPct := s.Memory.SwapusedPercent
				if stats.MinSwapUsedPct == 0 || swapPct < stats.MinSwapUsedPct {
					stats.MinSwapUsedPct = swapPct
				}
				if swapPct > stats.MaxSwapUsedPct {
					stats.MaxSwapUsedPct = swapPct
				}
				totalSwapPct += swapPct
			}

			count++
		}
	}

	if count == 0 {
		return nil
	}

	stats.SampleCount = count
	stats.AvgMemUsedPct = totalMemPct / float64(count)
	stats.AvgAvail = totalAvail / float64(count)
	if totalSwapPct > 0 {
		stats.AvgSwapUsedPct = totalSwapPct / float64(count)
	}

	return stats
}

func parseCPUStats(fileName string, data *sabin.Sysstat) *CPUStats {
	if len(data.Hosts) == 0 || len(data.Hosts[0].Statistics) == 0 {
		return nil
	}

	stats := &CPUStats{
		File: fileName,
	}

	var totalUser, totalSystem, totalIowait, totalIdle, totalUsed float64
	count := 0

	for _, host := range data.Hosts {
		for _, s := range host.Statistics {
			if s.CPULoad == nil || len(s.CPULoad) == 0 {
				continue
			}

			// 只统计所有CPU的汇总数据（cpu = "all"）
			for _, cpuLoad := range s.CPULoad {
				if cpuLoad.CPU == "all" {
					if stats.Date == "" {
						stats.Date = s.Timestamp.Date
					}

					// 计算总使用率 = 100 - idle
					used := 100.0 - cpuLoad.Idle

					user := cpuLoad.User
					if stats.MinUser == 0 || user < stats.MinUser {
						stats.MinUser = user
					}
					if user > stats.MaxUser {
						stats.MaxUser = user
					}
					totalUser += user

					system := cpuLoad.System
					if stats.MinSystem == 0 || system < stats.MinSystem {
						stats.MinSystem = system
					}
					if system > stats.MaxSystem {
						stats.MaxSystem = system
					}
					totalSystem += system

					iowait := cpuLoad.Iowait
					if stats.MinIowait == 0 || iowait < stats.MinIowait {
						stats.MinIowait = iowait
					}
					if iowait > stats.MaxIowait {
						stats.MaxIowait = iowait
					}
					totalIowait += iowait

					idle := cpuLoad.Idle
					if stats.MinIdle == 0 || idle < stats.MinIdle {
						stats.MinIdle = idle
					}
					if idle > stats.MaxIdle {
						stats.MaxIdle = idle
					}
					totalIdle += idle

					if stats.MinUsed == 0 || used < stats.MinUsed {
						stats.MinUsed = used
					}
					if used > stats.MaxUsed {
						stats.MaxUsed = used
					}
					totalUsed += used

					count++
					break // 每个timestamp只处理一次"all"
				}
			}
		}
	}

	if count == 0 {
		return nil
	}

	stats.SampleCount = count
	stats.AvgUser = totalUser / float64(count)
	stats.AvgSystem = totalSystem / float64(count)
	stats.AvgIowait = totalIowait / float64(count)
	stats.AvgIdle = totalIdle / float64(count)
	stats.AvgUsed = totalUsed / float64(count)

	return stats
}

func parseDiskStats(fileName string, data *sabin.Sysstat) map[string]*DiskStats {
	result := make(map[string]*DiskStats)

	if len(data.Hosts) == 0 {
		return result
	}

	for _, host := range data.Hosts {
		for _, s := range host.Statistics {
			for _, d := range s.Disk {
				// 规范化设备名：部分 sysstat 版本的设备名带 "dev" 前缀（如 devsda、devvda），
				// 旧代码直接跳过，会导致这类机器上所有磁盘都被过滤掉，这里改为去掉前缀
				devName := d.DiskDevice
				if strings.HasPrefix(devName, "dev") && len(devName) > 3 {
					devName = devName[3:]
				}
				if devName == "" {
					continue
				}

				stats, exists := result[devName]
				if !exists {
					stats = &DiskStats{
						File:   fileName,
						Date:   s.Timestamp.Date,
						Device: devName,
					}
					result[devName] = stats
				}

				stats.TotalReadKB += d.RkB
				stats.TotalWriteKB += d.WkB
				stats.AvgTPS += d.TPS
				stats.AvgUtil += d.UtilPercent
				if d.UtilPercent > stats.MaxUtil {
					stats.MaxUtil = d.UtilPercent
				}
				stats.SampleCount++
			}
		}
	}

	// 计算平均值
	for _, stats := range result {
		if stats.SampleCount > 0 {
			stats.AvgTPS /= float64(stats.SampleCount)
			stats.AvgUtil /= float64(stats.SampleCount)
		}
	}

	return result
}

func parseNetworkStats(fileName string, data *sabin.Sysstat) map[string]*NetworkStats {
	result := make(map[string]*NetworkStats)

	if len(data.Hosts) == 0 {
		return result
	}

	for _, host := range data.Hosts {
		for _, s := range host.Statistics {
			if s.Network == nil {
				continue
			}
			for _, n := range s.Network.NetDev {
				// 跳过回环接口和 fwbr/fwpr/fwln 等防火墙接口
				if n.Iface == "lo" || strings.HasPrefix(n.Iface, "fw") {
					continue
				}

				stats, exists := result[n.Iface]
				if !exists {
					stats = &NetworkStats{
						File:  fileName,
						Date:  s.Timestamp.Date,
						Iface: n.Iface,
					}
					result[n.Iface] = stats
				}

				stats.TotalRxKB += n.RxkB
				stats.TotalTxKB += n.TxkB
				stats.TotalRxPck += n.Rxpck
				stats.TotalTxPck += n.Txpck
				if n.IfutilPercent > stats.MaxUtil {
					stats.MaxUtil = n.IfutilPercent
				}
				stats.SampleCount++
			}
		}
	}

	return result
}
