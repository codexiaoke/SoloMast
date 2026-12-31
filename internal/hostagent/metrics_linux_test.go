package hostagent

import (
	"testing"
	"time"
)

func TestBlockRates(t *testing.T) {
	disks := blockCounters("8 0 sda 1 0 20 0 1 0 40 0 0 0 0\n8 1 sda1 1 0 20 0 1 0 40 0 0 0 0\n8 2 sdb 1 0 -1 0 1 0 20 0 0 0 0", func(n string) bool { return n != "sda1" })
	if len(disks) != 1 || disks["sda"] != [2]int64{10240, 20480} {
		t.Fatalf("unexpected counters: %v", disks)
	}
	first := map[string][2]int64{"sda": {5120, 5120}}
	if got := rates(first, disks, 5); got == nil || *got != [2]int64{1024, 3072} {
		t.Fatalf("unexpected throughput: %v", got)
	}
	if rates(disks, first, 5) != nil || rates(nil, disks, 5) != nil || rates(first, disks, 30) != nil || rates(map[string][2]int64{"sdb": {}}, disks, 5) != nil {
		t.Fatal("unmeasured interval reported as traffic")
	}
}

func TestHostMeasurement(t *testing.T) {
	var m sampler
	first := m.collect()
	if first.Load == nil || first.IO != nil || first.CPU != -1 || first.Rx != -1 {
		t.Fatal("invalid first reading")
	}
	time.Sleep(150 * time.Millisecond)
	s := m.collect()
	if s.CPU < 0 || s.CPU > 100 || s.Memory <= 0 || s.Disk <= 0 || s.Load == nil || len(s.Samples) != 1 {
		t.Fatal("missing Linux data")
	}
}
