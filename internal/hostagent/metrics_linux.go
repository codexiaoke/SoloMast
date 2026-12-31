package hostagent

import (
	"fmt"
	"net"
	"os"
	"runtime"
	"strconv"
	"strings"
	"time"

	"golang.org/x/sys/unix"

	proto "solomast/internal/platform/deviceproto"
)

type sampler struct {
	at             time.Time
	idle, total    int64
	network, disks map[string][2]int64
	history        []proto.Sample
}

func systemText(path string) string {
	b, _ := os.ReadFile(path) //nolint:gosec // Only local, fixed system paths are passed here.
	return string(b)
}

func number(s string) int64 { v, _ := strconv.ParseInt(s, 10, 64); return v }
func (m *sampler) collect() proto.Snapshot {
	now := time.Now()
	_, relayErr := os.Stat("/opt/solomast/solomast-mesh-relay.service")
	s := proto.Snapshot{RelayInstall: relayErr == nil, Arch: runtime.GOARCH, Cores: runtime.NumCPU(), System: "Linux", CPU: -1, Rx: -1, Tx: -1, Addresses: []string{}, Samples: []proto.Sample{}}
	s.Host, _ = os.Hostname()
	for line := range strings.SplitSeq(systemText("/etc/os-release"), "\n") {
		if name, ok := strings.CutPrefix(line, "PRETTY_NAME="); ok {
			s.System = strings.Trim(name, "\"")
		}
	}
	for line := range strings.SplitSeq(systemText("/proc/meminfo"), "\n") {
		a := strings.Fields(line)
		if len(a) < 2 {
			continue
		}
		switch a[0] {
		case "SwapTotal:":
			s.Swap = number(a[1]) * 1024
		case "SwapFree:":
			s.SwapFree = number(a[1]) * 1024
		case "MemTotal:":
			s.Memory = number(a[1]) * 1024
		case "MemAvailable:":
			s.Available = number(a[1]) * 1024
		}
	}
	var fs unix.Statfs_t
	if unix.Statfs("/", &fs) == nil && fs.Blocks <= 1<<62 && fs.Bavail <= 1<<62 {
		s.Disk = int64(fs.Blocks) * int64(fs.Bsize)
		s.Free = int64(fs.Bavail) * int64(fs.Bsize)
	}
	var up float64
	_, _ = fmt.Sscan(systemText("/proc/uptime"), &up)
	s.Uptime = int(up)
	addresses, _ := net.InterfaceAddrs()
	for _, addr := range addresses {
		if ip, _, err := net.ParseCIDR(addr.String()); err == nil && ip.IsGlobalUnicast() && len(s.Addresses) < 64 {
			s.Addresses = append(s.Addresses, ip.String())
		}
	}
	var load [3]float64
	if n, err := fmt.Sscan(systemText("/proc/loadavg"), &load[0], &load[1], &load[2]); err == nil && n == 3 {
		s.Load = &load
	}
	disks := blockCounters(systemText("/proc/diskstats"), func(name string) bool {
		// Only whole hardware-backed devices have this entry. Partitions and stacked volumes count the same I/O twice.
		_, err := os.Stat("/sys/block/" + name + "/device")
		return err == nil
	})
	network := make(map[string][2]int64)
	var total, idle int64
	for line := range strings.SplitSeq(systemText("/proc/net/dev"), "\n") {
		name, v, ok := strings.Cut(line, ":")
		if !ok || strings.TrimSpace(name) == "lo" {
			continue
		}
		a := strings.Fields(v)
		if len(a) >= 9 {
			network[strings.TrimSpace(name)] = [2]int64{number(a[0]), number(a[8])}
		}
	}
	cpu, _, _ := strings.Cut(systemText("/proc/stat"), "\n")
	a := strings.Fields(cpu)
	if len(a) >= 9 {
		for _, v := range a[1:9] {
			total += number(v)
		}
		idle = number(a[4]) + number(a[5])
	}
	dt := now.Sub(m.at).Seconds()
	s.IO = rates(m.disks, disks, dt)
	if net := rates(m.network, network, dt); net != nil {
		s.Rx, s.Tx = net[0], net[1]
	}
	if dt > 0 && dt <= 15 && m.total > 0 && total > m.total && idle >= m.idle && s.Memory > 0 {
		s.CPU = min(100, max(0, 100-100*float64(idle-m.idle)/float64(total-m.total)))
		m.history = append(m.history, proto.Sample{At: now.Unix(), CPU: s.CPU, Memory: 100 * (1 - float64(s.Available)/float64(s.Memory)), Rx: s.Rx, Tx: s.Tx})
		if len(m.history) > 60 {
			m.history = m.history[1:]
		}
		s.Samples = m.history
	}
	m.at, m.idle, m.total, m.network, m.disks = now, idle, total, network, disks
	return s
}

// Kernel diskstats sectors are always 512 bytes, independently of the device's logical sector size.
func blockCounters(text string, whole func(string) bool) map[string][2]int64 {
	out := make(map[string][2]int64)
	for line := range strings.SplitSeq(text, "\n") {
		a := strings.Fields(line)
		if len(a) < 14 || !whole(a[2]) {
			continue
		}
		r, errR := strconv.ParseUint(a[5], 10, 54)
		w, errW := strconv.ParseUint(a[9], 10, 54)
		if errR == nil && errW == nil {
			out[a[2]] = [2]int64{int64(r) * 512, int64(w) * 512}
		}
	}
	return out
}

// A new disk, a counter reset or a long suspension cannot describe this interval.
func rates(prev, cur map[string][2]int64, seconds float64) *[2]int64 {
	if seconds <= 0 || seconds > 15 || len(cur) == 0 || len(prev) != len(cur) {
		return nil
	}
	var sum [2]float64
	for name, v := range cur {
		last, ok := prev[name]
		if !ok || v[0] < last[0] || v[1] < last[1] {
			return nil
		}
		for i := range v {
			sum[i] += float64(v[i]-last[i]) / seconds
		}
	}
	return &[2]int64{int64(sum[0]), int64(sum[1])}
}
