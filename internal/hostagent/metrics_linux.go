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
	at                  time.Time
	idle, total, rx, tx int64
	history             []proto.Sample
}

func systemText(path string) string {
	b, _ := os.ReadFile(path) //nolint:gosec // Only local, fixed system paths are passed here.
	return string(b)
}

func number(s string) int64 { v, _ := strconv.ParseInt(s, 10, 64); return v }
func (m *sampler) collect() proto.Snapshot {
	now := time.Now()
	s := proto.Snapshot{Arch: runtime.GOARCH, Cores: runtime.NumCPU(), System: "Linux", CPU: -1, Addresses: []string{}, Samples: []proto.Sample{}}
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
	var rx, tx, total, idle int64
	for line := range strings.SplitSeq(systemText("/proc/net/dev"), "\n") {
		name, v, ok := strings.Cut(line, ":")
		if !ok || strings.TrimSpace(name) == "lo" {
			continue
		}
		a := strings.Fields(v)
		if len(a) >= 9 {
			rx += number(a[0])
			tx += number(a[8])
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
	if dt := now.Sub(m.at).Seconds(); !m.at.IsZero() && dt > 0 && total > m.total && s.Memory > 0 {
		s.CPU = min(100, max(0, 100-100*float64(idle-m.idle)/float64(total-m.total)))
		s.Rx = max(0, int64(float64(rx-m.rx)/dt))
		s.Tx = max(0, int64(float64(tx-m.tx)/dt))
		m.history = append(m.history, proto.Sample{At: now.Unix(), CPU: s.CPU, Memory: 100 * (1 - float64(s.Available)/float64(s.Memory)), Rx: s.Rx, Tx: s.Tx})
		if len(m.history) > 60 {
			m.history = m.history[1:]
		}
		s.Samples = m.history
	}
	m.at, m.idle, m.total, m.rx, m.tx = now, idle, total, rx, tx
	return s
}
