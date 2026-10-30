package cmd

// 聚合统计结果结构（cmd 层，由 sabin 包的原始统计汇总而来）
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
