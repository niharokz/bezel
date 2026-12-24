// Package system reads the host's vitals straight from /proc, /sys and
// syscalls — no shell-outs. Inside a container, point the paths in
// config.yml at the host's files (see docker-compose.example.yml).
package system

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"

	"gitlab.com/niharokz/bezel/internal/config"
)

// Line is one identity line shown above the readings (OS, kernel, CPU…).
type Line struct {
	Key   string `json:"key"`
	Value string `json:"value"`
	Short string `json:"short,omitempty"` // a shorter form for small screens
}

// Row is one "label  value" reading.
type Row struct {
	Key   string `json:"key"`
	Label string `json:"label"`
	Value string `json:"value"`
}

// Snapshot is everything the collector knows at one moment.
type Snapshot struct {
	Lines []Line
	Rows  []Row
	Pct   map[string]int // ring keys → 0..100
}

// Collector keeps the previous CPU and network samples so it can report rates.
type Collector struct {
	cfg config.Server

	hostname, os, kernel, cpu string
	cores                     int

	mu      sync.Mutex
	lastCPU cpuSample
	lastNet netSample
}

func New(cfg config.Server) *Collector {
	c := &Collector{cfg: cfg}
	c.hostname = firstLine(read(cfg.Paths.Hostname))
	c.os = osPrettyName(read(cfg.Paths.OSRelease))
	c.kernel = kernelRelease()
	c.cpu = cpuModel(read(filepath.Join(cfg.Paths.Proc, "cpuinfo")))
	c.cores = runtime.NumCPU()
	if n := countCPUs(read(filepath.Join(cfg.Paths.Proc, "cpuinfo"))); n > 0 {
		c.cores = n
	}
	c.lastCPU = c.readCPU()
	c.lastNet = c.readNet()
	return c
}

// Collect reads every reading listed in server.show plus the rings.
// containers is "" when Docker is off; it is filled in by the caller.
func (c *Collector) Collect(containers string) Snapshot {
	c.mu.Lock()
	defer c.mu.Unlock()

	s := Snapshot{Pct: map[string]int{}}
	proc := c.cfg.Paths.Proc

	mem := parseMeminfo(read(filepath.Join(proc, "meminfo")))
	memTotal, memUsed := mem["MemTotal"]*1024, (mem["MemTotal"]-mem["MemAvailable"])*1024
	swapTotal, swapUsed := mem["SwapTotal"]*1024, (mem["SwapTotal"]-mem["SwapFree"])*1024
	if memTotal > 0 {
		s.Pct["memory"] = int(memUsed * 100 / memTotal)
	}
	if swapTotal > 0 {
		s.Pct["swap"] = int(swapUsed * 100 / swapTotal)
	}

	load := strings.Fields(read(filepath.Join(proc, "loadavg")))
	if len(load) >= 3 {
		l1, _ := strconv.ParseFloat(load[0], 64)
		s.Pct["load"] = min(100, int(l1/float64(max(c.cores, 1))*100+0.5))
	}

	cpuNow := c.readCPU()
	cpuPct := -1
	if d := cpuNow.total - c.lastCPU.total; d > 0 {
		cpuPct = int(float64(d-(cpuNow.idle-c.lastCPU.idle)) / float64(d) * 100)
		s.Pct["cpu_usage"] = cpuPct
	}
	c.lastCPU = cpuNow

	type disk struct {
		label      string
		used, size uint64
	}
	var disks []disk
	for i, d := range c.cfg.Disks {
		var st syscall.Statfs_t
		if syscall.Statfs(d.Path, &st) != nil || st.Blocks == 0 {
			disks = append(disks, disk{label: d.Label})
			continue
		}
		size := st.Blocks * uint64(st.Bsize)
		used := size - st.Bfree*uint64(st.Bsize)
		disks = append(disks, disk{d.Label, used, size})
		if i == 0 {
			s.Pct["disk"] = int(used * 100 / size)
		}
	}

	for _, key := range c.cfg.Show {
		switch key {
		case "hostname":
			s.Lines = append(s.Lines, Line{Key: key, Value: c.hostname})
		case "os":
			s.Lines = append(s.Lines, Line{Key: key, Value: c.os, Short: shortOS(c.os)})
		case "kernel":
			s.Lines = append(s.Lines, Line{Key: key, Value: c.kernel})
		case "cpu":
			s.Lines = append(s.Lines, Line{Key: key, Value: fmt.Sprintf("%s × %d", c.cpu, c.cores), Short: fmt.Sprintf("%s × %d", shortCPU(c.cpu), c.cores)})
		case "memory":
			s.Rows = append(s.Rows, Row{key, "memory", pair(memUsed, memTotal, 1)})
		case "swap":
			s.Rows = append(s.Rows, Row{key, "swap", pair(swapUsed, swapTotal, 1)})
		case "disk":
			for _, d := range disks {
				v := "N/A"
				if d.size > 0 {
					v = pair(d.used, d.size, 0)
				}
				s.Rows = append(s.Rows, Row{key, d.label, v})
			}
		case "load":
			v := "N/A"
			if len(load) >= 3 {
				v = load[0] + " " + load[1] + " " + load[2]
			}
			s.Rows = append(s.Rows, Row{key, "load", v})
		case "cpu_usage":
			v := "N/A"
			if cpuPct >= 0 {
				v = fmt.Sprintf("%d%%", cpuPct)
			}
			s.Rows = append(s.Rows, Row{key, "cpu", v})
		case "uptime":
			s.Rows = append(s.Rows, Row{key, "uptime", uptime(read(filepath.Join(proc, "uptime")))})
		case "temp":
			s.Rows = append(s.Rows, Row{key, "temp", c.temperature()})
		case "processes":
			v := "N/A"
			if len(load) >= 4 {
				if _, total, ok := strings.Cut(load[3], "/"); ok {
					v = total
				}
			}
			s.Rows = append(s.Rows, Row{key, "processes", v})
		case "network":
			s.Rows = append(s.Rows, Row{key, "network", c.network()})
		case "containers":
			if containers != "" {
				s.Rows = append(s.Rows, Row{key, "containers", containers})
			}
		}
	}
	return s
}

// ---------------------------------------------------------------------------

type cpuSample struct{ total, idle uint64 }

func (c *Collector) readCPU() cpuSample {
	line, _, _ := strings.Cut(read(filepath.Join(c.cfg.Paths.Proc, "stat")), "\n")
	f := strings.Fields(line)
	if len(f) < 5 || f[0] != "cpu" {
		return cpuSample{}
	}
	var s cpuSample
	for i, v := range f[1:] {
		n, _ := strconv.ParseUint(v, 10, 64)
		s.total += n
		if i == 3 || i == 4 { // idle + iowait
			s.idle += n
		}
	}
	return s
}

type netSample struct {
	at     time.Time
	rx, tx uint64
}

func (c *Collector) readNet() netSample {
	s := netSample{at: time.Now()}
	for _, line := range strings.Split(read(filepath.Join(c.cfg.Paths.Proc, "net/dev")), "\n") {
		name, rest, ok := strings.Cut(line, ":")
		if !ok {
			continue
		}
		name = strings.TrimSpace(name)
		if c.cfg.Network != "" {
			if name != c.cfg.Network {
				continue
			}
		} else if name == "lo" || strings.HasPrefix(name, "veth") || strings.HasPrefix(name, "br-") || strings.HasPrefix(name, "docker") {
			continue
		}
		f := strings.Fields(rest)
		if len(f) >= 9 {
			rx, _ := strconv.ParseUint(f[0], 10, 64)
			tx, _ := strconv.ParseUint(f[8], 10, 64)
			s.rx += rx
			s.tx += tx
		}
	}
	return s
}

func (c *Collector) network() string {
	now := c.readNet()
	prev := c.lastNet
	c.lastNet = now
	secs := now.at.Sub(prev.at).Seconds()
	if secs <= 0 || now.rx < prev.rx || now.tx < prev.tx {
		return "N/A"
	}
	return "↓" + rate(float64(now.rx-prev.rx)/secs) + " ↑" + rate(float64(now.tx-prev.tx)/secs)
}

// temperature prefers the CPU package sensor, then hwmon coretemp, then the first zone.
func (c *Collector) temperature() string {
	sys := c.cfg.Paths.Sys
	zones, _ := filepath.Glob(filepath.Join(sys, "class/thermal/thermal_zone*"))
	sort.Strings(zones)
	pick := ""
	for _, z := range zones {
		if t := strings.TrimSpace(read(z + "/type")); t == "x86_pkg_temp" || t == "cpu-thermal" || t == "cpu_thermal" {
			pick = z + "/temp"
			break
		}
	}
	if pick == "" {
		mons, _ := filepath.Glob(filepath.Join(sys, "class/hwmon/hwmon*"))
		for _, m := range mons {
			if n := strings.TrimSpace(read(m + "/name")); n == "coretemp" || n == "k10temp" || n == "zenpower" {
				pick = m + "/temp1_input"
				break
			}
		}
	}
	if pick == "" && len(zones) > 0 {
		pick = zones[0] + "/temp"
	}
	milli, err := strconv.Atoi(strings.TrimSpace(read(pick)))
	if pick == "" || err != nil {
		return "N/A"
	}
	return fmt.Sprintf("%d°C", milli/1000)
}

// ---------------------------------------------------------------------------

func read(path string) string {
	if path == "" {
		return ""
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return ""
	}
	return string(b)
}

func firstLine(s string) string {
	s, _, _ = strings.Cut(strings.TrimSpace(s), "\n")
	if s == "" {
		return "N/A"
	}
	return s
}

func osPrettyName(data string) string {
	for _, line := range strings.Split(data, "\n") {
		if v, ok := strings.CutPrefix(line, "PRETTY_NAME="); ok {
			return strings.Trim(v, `"`)
		}
	}
	return "N/A"
}

func shortOS(s string) string {
	f := strings.Fields(s)
	if len(f) == 0 {
		return s
	}
	for _, w := range f[1:] {
		if w != "" && w[0] >= '0' && w[0] <= '9' {
			return f[0] + " " + w
		}
	}
	return f[0]
}

func cpuModel(data string) string {
	for _, line := range strings.Split(data, "\n") {
		if strings.HasPrefix(line, "model name") || strings.HasPrefix(line, "Model") {
			if _, v, ok := strings.Cut(line, ":"); ok {
				v = strings.NewReplacer("(R)", "", "(TM)", "", " CPU", "").Replace(v)
				return strings.Join(strings.Fields(v), " ")
			}
		}
	}
	return "N/A"
}

func shortCPU(s string) string {
	s, _, _ = strings.Cut(s, " @")
	for _, p := range []string{"Intel Core ", "Intel ", "AMD Ryzen ", "AMD "} {
		if t, ok := strings.CutPrefix(s, p); ok {
			return t
		}
	}
	return s
}

func countCPUs(data string) int {
	n := 0
	for _, line := range strings.Split(data, "\n") {
		if strings.HasPrefix(line, "processor") {
			n++
		}
	}
	return n
}

func kernelRelease() string {
	var u syscall.Utsname
	if err := syscall.Uname(&u); err != nil {
		return "N/A"
	}
	b := make([]byte, 0, len(u.Release))
	for _, ch := range u.Release {
		if ch == 0 {
			break
		}
		b = append(b, byte(ch))
	}
	return string(b)
}

func parseMeminfo(data string) map[string]uint64 {
	m := map[string]uint64{}
	for _, line := range strings.Split(data, "\n") {
		f := strings.Fields(line)
		if len(f) >= 2 {
			if v, err := strconv.ParseUint(f[1], 10, 64); err == nil {
				m[strings.TrimSuffix(f[0], ":")] = v // kB
			}
		}
	}
	return m
}

func uptime(data string) string {
	f := strings.Fields(data)
	if len(f) == 0 {
		return "N/A"
	}
	secs, err := strconv.ParseFloat(f[0], 64)
	if err != nil {
		return "N/A"
	}
	return Human(time.Duration(secs) * time.Second)
}

// Human writes a duration like 1d 18h 10m.
func Human(d time.Duration) string {
	days := int(d.Hours()) / 24
	hours := int(d.Hours()) % 24
	mins := int(d.Minutes()) % 60
	switch {
	case days > 0:
		return fmt.Sprintf("%dd %dh %dm", days, hours, mins)
	case hours > 0:
		return fmt.Sprintf("%dh %dm", hours, mins)
	default:
		return fmt.Sprintf("%dm", mins)
	}
}

// pair writes "2.6 / 15.4 GB" (or TB for large disks).
func pair(used, total uint64, decimals int) string {
	if total == 0 {
		return "N/A"
	}
	unit, div := "GB", float64(1<<30)
	if total >= 10<<40 {
		unit, div = "TB", float64(1<<40)
		decimals = 1
	}
	f := "%." + strconv.Itoa(decimals) + "f / %." + strconv.Itoa(decimals) + "f %s"
	return fmt.Sprintf(f, float64(used)/div, float64(total)/div, unit)
}

func rate(bps float64) string {
	switch {
	case bps >= 1<<20:
		return fmt.Sprintf("%.1f MB/s", bps/(1<<20))
	case bps >= 1<<10:
		return fmt.Sprintf("%.0f KB/s", bps/(1<<10))
	default:
		return fmt.Sprintf("%.0f B/s", bps)
	}
}
