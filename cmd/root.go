package cmd

import (
	"os"

	"github.com/spf13/cobra"
)

var rootCmd = &cobra.Command{
	Use:   "sar_report",
	Short: "SAR 数据统计报告工具",
	Long: `SAR 数据统计报告工具 - 用于分析 sysstat 生成的 sar 文件数据。

支持统计：
  - CPU 使用情况
  - 内存使用情况
  - 磁盘 I/O 统计
  - 网络流量统计`,
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		os.Exit(1)
	}
}

func init() {
	rootCmd.Flags().BoolP("help", "h", false, "帮助信息")
}
