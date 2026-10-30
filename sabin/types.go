package sabin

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
