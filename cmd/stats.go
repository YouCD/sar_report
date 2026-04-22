package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"

	"github.com/olekukonko/tablewriter"
	"github.com/spf13/cobra"
)

// SAR 数据结构定义
type Sysstat struct {
	Hosts []Host `json:"hosts"`
}

type Host struct {
	Nodename     string      `json:"nodename"`
	Sysname      string      `json:"sysname"`
	Release      string      `json:"release"`
	Machine      string      `json:"machine"`
	NumberOfCPUs int         `json:"number-of-cpus"`
	FileDate     string      `json:"file-date"`
	FileUTCTime  string      `json:"file-utc-time"`
	Timezone     string      `json:"timezone"`
	Statistics   []Statistic `json:"statistics"`
}

type Statistic struct {
	Timestamp Timestamp `json:"timestamp"`
	Memory    *Memory   `json:"memory,omitempty"`
	CPULoad   []CPULoad `json:"cpu-load,omitempty"`
	Disk      []Disk    `json:"disk,omitempty"`
	Network   *Network  `json:"network,omitempty"`
	Queue     *Queue    `json:"queue,omitempty"`
}

type CPULoad struct {
	CPU    string  `json:"cpu"`
	User   float64 `json:"usr"`
	Nice   float64 `json:"nice"`
	System float64 `json:"sys"`
	Iowait float64 `json:"iowait"`
	Steal  float64 `json:"steal"`
	Idle   float64 `json:"idle"`
	Used   float64 `json:"-"`
}

type Timestamp struct {
	Date     string `json:"date"`
	Time     string `json:"time"`
	TZ       string `json:"tz"`
	Interval int    `json:"interval"`
}

type Memory struct {
	Memfree         int     `json:"memfree"`
	Avail           int     `json:"avail"`
	Memused         int     `json:"memused"`
	MemusedPercent  float64 `json:"memused-percent"`
	Buffers         int     `json:"buffers"`
	Cached          int     `json:"cached"`
	Commit          int     `json:"commit"`
	CommitPercent   float64 `json:"commit-percent"`
	Active          int     `json:"active"`
	Inactive        int     `json:"inactive"`
	Dirty           int     `json:"dirty"`
	Shared          int     `json:"shared"`
	Swapfree        int     `json:"swapfree,omitempty"`
	Swapused        int     `json:"swapused,omitempty"`
	SwapusedPercent float64 `json:"swapused-percent,omitempty"`
}

type Disk struct {
	DiskDevice  string  `json:"disk-device"`
	TPS         float64 `json:"tps"`
	RdSec       float64 `json:"rd_sec"`
	WrSec       float64 `json:"wr_sec"`
	DcSec       float64 `json:"dc_sec"`
	RkB         float64 `json:"rkB"`
	WkB         float64 `json:"wkB"`
	DkB         float64 `json:"dkB"`
	AvgrqSz     float64 `json:"avgrq-sz"`
	AreqSz      float64 `json:"areq-sz"`
	AvgquSz     float64 `json:"avgqu-sz"`
	AquSz       float64 `json:"aqu-sz"`
	Await       float64 `json:"await"`
	UtilPercent float64 `json:"util-percent"`
}

type Network struct {
	NetDev []NetDev `json:"net-dev"`
}

type NetDev struct {
	Iface         string  `json:"iface"`
	Rxpck         float64 `json:"rxpck"`
	Txpck         float64 `json:"txpck"`
	RxkB          float64 `json:"rxkB"`
	TxkB          float64 `json:"txkB"`
	Rxcmp         float64 `json:"rxcmp"`
	Txcmp         float64 `json:"txcmp"`
	Rxmcst        float64 `json:"rxmcst"`
	IfutilPercent float64 `json:"ifutil-percent"`
}

type Queue struct {
	RunqSz int     `json:"runq-sz"`
	PlodSz int     `json:"plod-sz"`
	Load1  float64 `json:"ldavg-1"`
	Load5  float64 `json:"ldavg-5"`
	Load15 float64 `json:"ldavg-15"`
}

// 统计结果结构
type MemoryStats struct {
	File           string
	Date           string
	MinMemUsedPct  float64
	MaxMemUsedPct  float64
	AvgMemUsedPct  float64
	MinAvail       int
	MaxAvail       int
	AvgAvail       float64
	MinSwapUsedPct float64
	MaxSwapUsedPct float64
	AvgSwapUsedPct float64
	SampleCount    int
}

type DiskStats struct {
	File         string
	Date         string
	Device       string
	TotalReadKB  float64
	TotalWriteKB float64
	AvgTPS       float64
	MaxUtil      float64
	AvgUtil      float64
	SampleCount  int
}

type NetworkStats struct {
	File        string
	Date        string
	Iface       string
	TotalRxKB   float64
	TotalTxKB   float64
	TotalRxPck  float64
	TotalTxPck  float64
	MaxUtil     float64
	SampleCount int
}

type CPUStats struct {
	File        string
	Date        string
	MinUser     float64
	MaxUser     float64
	AvgUser     float64
	MinSystem   float64
	MaxSystem   float64
	AvgSystem   float64
	MinIowait   float64
	MaxIowait   float64
	AvgIowait   float64
	MinIdle     float64
	MaxIdle     float64
	AvgIdle     float64
	MinUsed     float64
	MaxUsed     float64
	AvgUsed     float64
	SampleCount int
}

type SARFileResult struct {
	FileName string
	Date     string
	Host     string
	Memory   *MemoryStats
	CPU      *CPUStats
	Disk     map[string]*DiskStats
	Network  map[string]*NetworkStats
}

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
	Long:  `统计指定目录下的所有 SAR 文件，生成内存、磁盘、网络统计报告。`,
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

		fmt.Printf("找到 %d 个 sa 文件:\n", len(files))
		for _, f := range files {
			fmt.Printf("  - %s\n", f)
		}
		fmt.Println()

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

		// 输出统计报告
		printReport(results)
	},
}

func init() {
	rootCmd.AddCommand(statsCmd)

	// 必需参数
	statsCmd.Flags().StringVarP(&sarDir, "dir", "d", "/home/ycd/Downloads/pve/180", "SAR 文件目录")
	statsCmd.Flags().StringVarP(&outputFile, "output", "o", "", "输出文件路径（可选，默认输出到终端）")

	// 可选参数：统计类型
	statsCmd.Flags().BoolVarP(&showMemory, "memory", "m", false, "只显示内存统计")
	statsCmd.Flags().BoolVarP(&showCPU, "cpu", "c", false, "只显示CPU统计")
	statsCmd.Flags().BoolVarP(&showDisk, "disk", "k", false, "只显示磁盘统计")
	statsCmd.Flags().BoolVarP(&showNetwork, "network", "n", false, "只显示网络统计")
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
	fmt.Printf("处理文件: %s\n", fileName)

	result := &SARFileResult{
		FileName: fileName,
		Disk:     make(map[string]*DiskStats),
		Network:  make(map[string]*NetworkStats),
	}

	// 1. 获取内存统计
	memData := runSadf(filePath, "-r")
	if memData != nil {
		result.Memory = parseMemoryStats(fileName, memData)
		if result.Memory != nil {
			result.Date = result.Memory.Date
		}
	}

	// 2. 获取CPU统计
	cpuData := runSadf(filePath, "-u", "ALL")
	if cpuData != nil {
		result.CPU = parseCPUStats(fileName, cpuData)
		if result.CPU != nil && result.Date == "" {
			result.Date = result.CPU.Date
		}
	}

	// 3. 获取磁盘统计
	diskData := runSadf(filePath, "-d")
	if diskData != nil {
		diskStats := parseDiskStats(fileName, diskData)
		for k, v := range diskStats {
			result.Disk[k] = v
		}
		if result.Date == "" && len(diskStats) > 0 {
			for _, v := range diskStats {
				result.Date = v.Date
				break
			}
		}
	}

	// 4. 获取网络统计
	netData := runSadf(filePath, "-n", "DEV")
	if netData != nil {
		netStats := parseNetworkStats(fileName, netData)
		for k, v := range netStats {
			result.Network[k] = v
		}
		if result.Date == "" && len(netStats) > 0 {
			for _, v := range netStats {
				result.Date = v.Date
				break
			}
		}
	}

	// 获取主机名
	if memData != nil && len(memData.Hosts) > 0 {
		result.Host = memData.Hosts[0].Nodename
	}

	return result
}

func runSadf(filePath string, args ...string) *Sysstat {
	cmdArgs := append([]string{"-j", "--"}, args...)
	cmdArgs = append(cmdArgs, filePath)

	cmd := exec.Command("sadf", cmdArgs...)
	output, err := cmd.Output()
	if err != nil {
		// 某些数据可能不存在，静默处理
		return nil
	}

	var sysstat struct {
		Sysstat Sysstat `json:"sysstat"`
	}
	if err := json.Unmarshal(output, &sysstat); err != nil {
		return nil
	}

	return &sysstat.Sysstat
}

func parseMemoryStats(fileName string, data *Sysstat) *MemoryStats {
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

func parseCPUStats(fileName string, data *Sysstat) *CPUStats {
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

func parseDiskStats(fileName string, data *Sysstat) map[string]*DiskStats {
	result := make(map[string]*DiskStats)

	if len(data.Hosts) == 0 {
		return result
	}

	for _, host := range data.Hosts {
		for _, s := range host.Statistics {
			for _, d := range s.Disk {
				// 跳过 dev 开头的设备
				if strings.HasPrefix(d.DiskDevice, "dev") {
					continue
				}

				stats, exists := result[d.DiskDevice]
				if !exists {
					stats = &DiskStats{
						File:   fileName,
						Date:   s.Timestamp.Date,
						Device: d.DiskDevice,
					}
					result[d.DiskDevice] = stats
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

func parseNetworkStats(fileName string, data *Sysstat) map[string]*NetworkStats {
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

func printReport(results []*SARFileResult) {
	fmt.Println()
	fmt.Println("╔══════════════════════════════════════════════════════════════════════════════════════════════════════╗")
	fmt.Println("║                                        SAR 数据统计报告                                              ║")
	fmt.Println("╚══════════════════════════════════════════════════════════════════════════════════════════════════════╝")

	// 打印内存统计
	if showMemory {
		fmt.Println()
		fmt.Println("【内存使用统计】")
		table := tablewriter.NewWriter(os.Stdout)
		table.SetHeader([]string{"文件", "日期", "最小%", "最大%", "平均%", "最小可用(MB)", "最大可用(MB)", "平均可用(MB)", "采样数"})
		table.SetBorder(true)
		table.SetRowLine(false)
		table.SetHeaderColor(
			tablewriter.Colors{tablewriter.Bold, tablewriter.FgCyanColor},
			tablewriter.Colors{tablewriter.Bold, tablewriter.FgCyanColor},
			tablewriter.Colors{tablewriter.Bold, tablewriter.FgCyanColor},
			tablewriter.Colors{tablewriter.Bold, tablewriter.FgCyanColor},
			tablewriter.Colors{tablewriter.Bold, tablewriter.FgCyanColor},
			tablewriter.Colors{tablewriter.Bold, tablewriter.FgCyanColor},
			tablewriter.Colors{tablewriter.Bold, tablewriter.FgCyanColor},
			tablewriter.Colors{tablewriter.Bold, tablewriter.FgCyanColor},
			tablewriter.Colors{tablewriter.Bold, tablewriter.FgCyanColor},
		)

		for _, r := range results {
			if r.Memory != nil {
				table.Append([]string{
					r.FileName,
					r.Memory.Date,
					fmt.Sprintf("%.2f", r.Memory.MinMemUsedPct),
					fmt.Sprintf("%.2f", r.Memory.MaxMemUsedPct),
					fmt.Sprintf("%.2f", r.Memory.AvgMemUsedPct),
					fmt.Sprintf("%.0f", float64(r.Memory.MinAvail)/1024),
					fmt.Sprintf("%.0f", float64(r.Memory.MaxAvail)/1024),
					fmt.Sprintf("%.0f", r.Memory.AvgAvail/1024),
					fmt.Sprintf("%d", r.Memory.SampleCount),
				})
			}
		}
		table.Render()
	}

	// 打印CPU统计
	if showCPU {
		fmt.Println()
		fmt.Println("【CPU 使用统计】")
		table := tablewriter.NewWriter(os.Stdout)
		table.SetHeader([]string{"文件", "日期", "用户%最小", "用户%最大", "用户%平均", "系统%最小", "系统%最大", "系统%平均", "IO等待%平均", "空闲%平均", "总使用%平均", "采样数"})
		table.SetBorder(true)
		table.SetRowLine(false)
		table.SetHeaderColor(
			tablewriter.Colors{tablewriter.Bold, tablewriter.FgRedColor},
			tablewriter.Colors{tablewriter.Bold, tablewriter.FgRedColor},
			tablewriter.Colors{tablewriter.Bold, tablewriter.FgRedColor},
			tablewriter.Colors{tablewriter.Bold, tablewriter.FgRedColor},
			tablewriter.Colors{tablewriter.Bold, tablewriter.FgRedColor},
			tablewriter.Colors{tablewriter.Bold, tablewriter.FgRedColor},
			tablewriter.Colors{tablewriter.Bold, tablewriter.FgRedColor},
			tablewriter.Colors{tablewriter.Bold, tablewriter.FgRedColor},
			tablewriter.Colors{tablewriter.Bold, tablewriter.FgRedColor},
			tablewriter.Colors{tablewriter.Bold, tablewriter.FgRedColor},
			tablewriter.Colors{tablewriter.Bold, tablewriter.FgRedColor},
			tablewriter.Colors{tablewriter.Bold, tablewriter.FgRedColor},
		)

		for _, r := range results {
			if r.CPU != nil {
				table.Append([]string{
					r.FileName,
					r.CPU.Date,
					fmt.Sprintf("%.2f", r.CPU.MinUser),
					fmt.Sprintf("%.2f", r.CPU.MaxUser),
					fmt.Sprintf("%.2f", r.CPU.AvgUser),
					fmt.Sprintf("%.2f", r.CPU.MinSystem),
					fmt.Sprintf("%.2f", r.CPU.MaxSystem),
					fmt.Sprintf("%.2f", r.CPU.AvgSystem),
					fmt.Sprintf("%.2f", r.CPU.AvgIowait),
					fmt.Sprintf("%.2f", r.CPU.AvgIdle),
					fmt.Sprintf("%.2f", r.CPU.AvgUsed),
					fmt.Sprintf("%d", r.CPU.SampleCount),
				})
			}
		}
		table.Render()
	}

	// 打印磁盘统计
	if showDisk {
		fmt.Println()
		fmt.Println("【磁盘 I/O 统计】")

		// 收集所有磁盘设备
		allDevices := make(map[string]bool)
		for _, r := range results {
			for dev := range r.Disk {
				allDevices[dev] = true
			}
		}

		for dev := range allDevices {
			fmt.Printf("\n设备: %s\n", dev)
			table := tablewriter.NewWriter(os.Stdout)
			table.SetHeader([]string{"文件", "日期", "总读取(MB)", "总写入(MB)", "平均TPS", "最大利用率%", "平均利用率%", "采样数"})
			table.SetBorder(true)
			table.SetRowLine(false)
			table.SetHeaderColor(
				tablewriter.Colors{tablewriter.Bold, tablewriter.FgGreenColor},
				tablewriter.Colors{tablewriter.Bold, tablewriter.FgGreenColor},
				tablewriter.Colors{tablewriter.Bold, tablewriter.FgGreenColor},
				tablewriter.Colors{tablewriter.Bold, tablewriter.FgGreenColor},
				tablewriter.Colors{tablewriter.Bold, tablewriter.FgGreenColor},
				tablewriter.Colors{tablewriter.Bold, tablewriter.FgGreenColor},
				tablewriter.Colors{tablewriter.Bold, tablewriter.FgGreenColor},
				tablewriter.Colors{tablewriter.Bold, tablewriter.FgGreenColor},
			)

			for _, r := range results {
				if stats, ok := r.Disk[dev]; ok {
					table.Append([]string{
						stats.File,
						stats.Date,
						fmt.Sprintf("%.2f", stats.TotalReadKB/1024),
						fmt.Sprintf("%.2f", stats.TotalWriteKB/1024),
						fmt.Sprintf("%.2f", stats.AvgTPS),
						fmt.Sprintf("%.2f", stats.MaxUtil),
						fmt.Sprintf("%.2f", stats.AvgUtil),
						fmt.Sprintf("%d", stats.SampleCount),
					})
				}
			}
			table.Render()
		}
	}

	// 打印网络统计
	if showNetwork {
		fmt.Println()
		fmt.Println("【网络流量统计】")

		// 收集所有网络接口
		allIfaces := make(map[string]bool)
		for _, r := range results {
			for iface := range r.Network {
				allIfaces[iface] = true
			}
		}

		for iface := range allIfaces {
			fmt.Printf("\n接口: %s\n", iface)
			table := tablewriter.NewWriter(os.Stdout)
			table.SetHeader([]string{"文件", "日期", "总接收(MB)", "总发送(MB)", "总接收包", "总发送包", "最大利用率%", "采样数"})
			table.SetBorder(true)
			table.SetRowLine(false)
			table.SetHeaderColor(
				tablewriter.Colors{tablewriter.Bold, tablewriter.FgMagentaColor},
				tablewriter.Colors{tablewriter.Bold, tablewriter.FgMagentaColor},
				tablewriter.Colors{tablewriter.Bold, tablewriter.FgMagentaColor},
				tablewriter.Colors{tablewriter.Bold, tablewriter.FgMagentaColor},
				tablewriter.Colors{tablewriter.Bold, tablewriter.FgMagentaColor},
				tablewriter.Colors{tablewriter.Bold, tablewriter.FgMagentaColor},
				tablewriter.Colors{tablewriter.Bold, tablewriter.FgMagentaColor},
				tablewriter.Colors{tablewriter.Bold, tablewriter.FgMagentaColor},
			)

			for _, r := range results {
				if stats, ok := r.Network[iface]; ok {
					table.Append([]string{
						stats.File,
						stats.Date,
						fmt.Sprintf("%.2f", stats.TotalRxKB/1024),
						fmt.Sprintf("%.2f", stats.TotalTxKB/1024),
						fmt.Sprintf("%.0f", stats.TotalRxPck),
						fmt.Sprintf("%.0f", stats.TotalTxPck),
						fmt.Sprintf("%.2f", stats.MaxUtil),
						fmt.Sprintf("%d", stats.SampleCount),
					})
				}
			}
			table.Render()
		}
	}

	// 打印汇总统计
	fmt.Println()
	fmt.Println("【汇总统计】")
	summaryTable := tablewriter.NewWriter(os.Stdout)
	summaryTable.SetHeader([]string{"项目", "值"})
	summaryTable.SetBorder(true)
	summaryTable.SetRowLine(false)
	summaryTable.SetHeaderColor(
		tablewriter.Colors{tablewriter.Bold, tablewriter.FgYellowColor},
		tablewriter.Colors{tablewriter.Bold, tablewriter.FgYellowColor},
	)

	hostName := "未知"
	if len(results) > 0 {
		hostName = results[0].Host
	}
	summaryTable.Append([]string{"主机名", hostName})
	summaryTable.Append([]string{"统计文件数", fmt.Sprintf("%d", len(results))})

	if len(results) > 0 {
		summaryTable.Append([]string{"统计日期范围", fmt.Sprintf("%s ~ %s", results[0].Date, results[len(results)-1].Date)})
	}

	// 计算总体内存统计
	var totalMinMem, totalMaxMem, totalAvgMem float64
	var memCount int
	for _, r := range results {
		if r.Memory != nil {
			totalMinMem += r.Memory.MinMemUsedPct
			totalMaxMem += r.Memory.MaxMemUsedPct
			totalAvgMem += r.Memory.AvgMemUsedPct
			memCount++
		}
	}
	if memCount > 0 {
		summaryTable.Append([]string{"平均内存使用率范围", fmt.Sprintf("%.2f%% ~ %.2f%% (平均 %.2f%%)",
			totalMinMem/float64(memCount),
			totalMaxMem/float64(memCount),
			totalAvgMem/float64(memCount))})
	}

	// 计算总体CPU统计
	var totalMinCPU, totalMaxCPU, totalAvgCPU float64
	var cpuCount int
	for _, r := range results {
		if r.CPU != nil {
			totalMinCPU += r.CPU.MinUsed
			totalMaxCPU += r.CPU.MaxUsed
			totalAvgCPU += r.CPU.AvgUsed
			cpuCount++
		}
	}
	if cpuCount > 0 {
		summaryTable.Append([]string{"平均CPU使用率范围", fmt.Sprintf("%.2f%% ~ %.2f%% (平均 %.2f%%)",
			totalMinCPU/float64(cpuCount),
			totalMaxCPU/float64(cpuCount),
			totalAvgCPU/float64(cpuCount))})
	}

	summaryTable.Render()
	fmt.Println()
}
