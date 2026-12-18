package cmd

import (
	"fmt"
	"os"

	"github.com/fatih/color"
	"github.com/olekukonko/tablewriter"
	"github.com/olekukonko/tablewriter/renderer"
	"github.com/olekukonko/tablewriter/tw"
)

// newSectionTable 创建带彩色加粗表头的表格。
// tablewriter v1.x 移除了 v0.0.5 的 SetHeaderColor 等 API，改用 Colorized 渲染器实现同等效果：
// 表头加粗着色、正文无颜色、四周边框、行间无分隔线。
func newSectionTable(headerColor color.Attribute) *tablewriter.Table {
	cfg := renderer.ColorizedConfig{
		// 去除四周边框，保留列分隔线与表头下划线
		Borders:   tw.Border{Left: tw.Off, Right: tw.Off, Top: tw.Off, Bottom: tw.Off},
		Header:    renderer.Tint{FG: renderer.Colors{color.Bold, headerColor}},
		Border:    renderer.Tint{FG: renderer.Colors{color.FgWhite}},
		Separator: renderer.Tint{FG: renderer.Colors{color.FgWhite}},
		// 渲染器默认正文为青色；用空的列颜色配置覆盖默认值，使数据行保持无颜色，与旧版输出一致。
		Column: renderer.Tint{Columns: []renderer.Tint{}},
	}
	return tablewriter.NewTable(os.Stdout, tablewriter.WithRenderer(renderer.NewColorized(cfg)))
}

// 程度着色调色板（fatih/color 现成开源库渲染）：高=红、中=黄、低=绿。
// 当输出不是终端（如管道、-o 写文件）时，fatih/color 会自动禁用颜色，不会输出转义码。
var (
	colGreen  = color.New(color.FgGreen)
	colYellow = color.New(color.FgYellow)
	colRed    = color.New(color.FgRed, color.Bold)
)

// degreeColor 按数值程度返回颜色。
// usage=true：越高越危险（内存/CPU/磁盘/网络利用率）→ 红。
// usage=false：越高越好（如 idle 空闲）→ 反向着色，低值才红。
func degreeColor(v float64, usage bool) *color.Color {
	if usage {
		switch {
		case v >= 80:
			return colRed
		case v >= 50:
			return colYellow
		default:
			return colGreen
		}
	}
	switch {
	case v <= 20:
		return colRed
	case v <= 50:
		return colYellow
	default:
		return colGreen
	}
}

// colorPct 把百分比/利用率数值按程度着色后输出（tablewriter 测量宽度时会剥离 ANSI，对齐不受影响）。
func colorPct(v float64, usage bool) string {
	return degreeColor(v, usage).Sprintf("%.2f", v)
}

// fmtSize 将字节数转换为人类可读的大小字符串（KB/MB/GB/TB）
func fmtSize(bytes float64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%.0f B", bytes)
	}
	div, exp := float64(1), 0
	for n := bytes / unit; n >= unit; n /= unit {
		div *= unit
		exp++
	}
	return fmt.Sprintf("%.2f %cB", bytes/div, "KMGT"[exp])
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
		table := newSectionTable(color.FgCyan)
		table.Header([]string{"文件", "日期", "最小%", "最大%", "平均%", "最小可用(MB)", "最大可用(MB)", "平均可用(MB)", "采样数"})

		for _, r := range results {
			if r.Memory != nil {
				table.Append([]string{
					r.FileName,
					r.Memory.Date,
					colorPct(r.Memory.MinMemUsedPct, true),
					colorPct(r.Memory.MaxMemUsedPct, true),
					colorPct(r.Memory.AvgMemUsedPct, true),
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
		table := newSectionTable(color.FgRed)
		table.Header([]string{"文件", "日期", "用户%最小", "用户%最大", "用户%平均", "系统%最小", "系统%最大", "系统%平均", "IO等待%平均", "空闲%平均", "总使用%平均", "采样数"})

		for _, r := range results {
			if r.CPU != nil {
				table.Append([]string{
					r.FileName,
					r.CPU.Date,
					colorPct(r.CPU.MinUser, true),
					colorPct(r.CPU.MaxUser, true),
					colorPct(r.CPU.AvgUser, true),
					colorPct(r.CPU.MinSystem, true),
					colorPct(r.CPU.MaxSystem, true),
					colorPct(r.CPU.AvgSystem, true),
					colorPct(r.CPU.AvgIowait, true),
					colorPct(r.CPU.AvgIdle, false),
					colorPct(r.CPU.AvgUsed, true),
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
			table := newSectionTable(color.FgGreen)
			table.Header([]string{"文件", "日期", "总读取(MB)", "总写入(MB)", "平均TPS", "最大利用率%", "平均利用率%", "采样数"})

			for _, r := range results {
				if stats, ok := r.Disk[dev]; ok {
					table.Append([]string{
						stats.File,
						stats.Date,
						fmt.Sprintf("%.2f", stats.TotalReadKB/1024),
						fmt.Sprintf("%.2f", stats.TotalWriteKB/1024),
						fmt.Sprintf("%.2f", stats.AvgTPS),
						colorPct(stats.MaxUtil, true),
						colorPct(stats.AvgUtil, true),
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
			table := newSectionTable(color.FgMagenta)
			table.Header([]string{"文件", "日期", "总接收(MB)", "总发送(MB)", "总接收包", "总发送包", "最大利用率%", "采样数"})

			for _, r := range results {
				if stats, ok := r.Network[iface]; ok {
					table.Append([]string{
						stats.File,
						stats.Date,
						fmt.Sprintf("%.2f", stats.TotalRxKB/1024),
						fmt.Sprintf("%.2f", stats.TotalTxKB/1024),
						fmt.Sprintf("%.0f", stats.TotalRxPck),
						fmt.Sprintf("%.0f", stats.TotalTxPck),
						colorPct(stats.MaxUtil, true),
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
	summaryTable := newSectionTable(color.FgYellow)
	summaryTable.Header([]string{"项目", "值"})

	hostName := "未知"
	if len(results) > 0 {
		hostName = results[0].Host
	}
	summaryTable.Append([]string{"主机名", hostName})
	summaryTable.Append([]string{"统计文件数", fmt.Sprintf("%d", len(results))})

	// 统计日期范围（跳过无有效日期的文件，取最小/最大日期）
	firstDate := ""
	lastDate := ""
	for _, r := range results {
		if r.Date == "" {
			continue
		}
		if firstDate == "" || r.Date < firstDate {
			firstDate = r.Date
		}
		if r.Date > lastDate {
			lastDate = r.Date
		}
	}
	if firstDate != "" {
		summaryTable.Append([]string{"统计日期范围", fmt.Sprintf("%s ~ %s", firstDate, lastDate)})
	}

	// 计算总体内存统计（仅在显示内存时）
	if showMemory {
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
			avgMem := totalAvgMem / float64(memCount)
			summaryTable.Append([]string{
				"平均内存使用率范围",
				degreeColor(avgMem, true).Sprintf("%.2f%% ~ %.2f%% (平均 %.2f%%)",
					totalMinMem/float64(memCount),
					totalMaxMem/float64(memCount),
					avgMem),
			})
		}
	}

	// 计算总体CPU统计（仅在显示CPU时）
	if showCPU {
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
			avgCPU := totalAvgCPU / float64(cpuCount)
			summaryTable.Append([]string{
				"平均CPU使用率范围",
				degreeColor(avgCPU, true).Sprintf("%.2f%% ~ %.2f%% (平均 %.2f%%)",
					totalMinCPU/float64(cpuCount),
					totalMaxCPU/float64(cpuCount),
					avgCPU),
			})
		}
	}

	// 计算总体磁盘统计（所有设备、所有文件的总量，仅在显示磁盘时）
	if showDisk {
		var totalDiskRead, totalDiskWrite float64
		var diskSamples int
		var totalDiskTPS, totalDiskUtil float64
		var maxDiskUtil float64
		for _, r := range results {
			for _, stats := range r.Disk {
				totalDiskRead += stats.TotalReadKB
				totalDiskWrite += stats.TotalWriteKB
				totalDiskTPS += stats.AvgTPS * float64(stats.SampleCount)
				totalDiskUtil += stats.AvgUtil * float64(stats.SampleCount)
				if stats.MaxUtil > maxDiskUtil {
					maxDiskUtil = stats.MaxUtil
				}
				diskSamples += stats.SampleCount
			}
		}
		if diskSamples > 0 {
			avgDiskUtil := totalDiskUtil / float64(diskSamples)
			summaryTable.Append([]string{"磁盘总读取量", fmtSize(totalDiskRead * 1024)})
			summaryTable.Append([]string{"磁盘总写入量", fmtSize(totalDiskWrite * 1024)})
			summaryTable.Append([]string{"磁盘平均TPS/平均利用率", fmt.Sprintf("%.2f / %s", totalDiskTPS/float64(diskSamples), colorPct(avgDiskUtil, true)+"%")})
			summaryTable.Append([]string{"磁盘最大利用率", degreeColor(maxDiskUtil, true).Sprintf("%.2f%%", maxDiskUtil)})
		}
	}

	// 计算总体网络统计（所有接口、所有文件的总量，仅在显示网络时）
	if showNetwork {
		var totalNetRx, totalNetTx float64
		var netSamples int
		var maxNetUtil float64
		for _, r := range results {
			for _, stats := range r.Network {
				totalNetRx += stats.TotalRxKB
				totalNetTx += stats.TotalTxKB
				if stats.MaxUtil > maxNetUtil {
					maxNetUtil = stats.MaxUtil
				}
				netSamples += stats.SampleCount
			}
		}
		if netSamples > 0 {
			summaryTable.Append([]string{"网络总接收量", fmtSize(totalNetRx * 1024)})
			summaryTable.Append([]string{"网络总发送量", fmtSize(totalNetTx * 1024)})
			summaryTable.Append([]string{"网络最大利用率", degreeColor(maxNetUtil, true).Sprintf("%.2f%%", maxNetUtil)})
		}
	}

	summaryTable.Render()
	fmt.Println()
}
