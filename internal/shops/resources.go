package shops

import (
	"app/internal/storagebox"
	"fmt"
	"os"
	"strings"
	"sync"
	"time"

	"golang.org/x/sys/unix"
)

type NodeResources struct {
	// Inertia must keep {} for first setup. Only nil means the node is unmanaged.
	Account      *storagebox.AccountStatus `json:"account,omitzero"`
	WAL          *WALStatus                `json:"wal,omitempty"`
	Box          *BoxStatus                `json:"box,omitempty"`
	CPU          *float64                  `json:"cpu"`
	TotalRAM     uint64                    `json:"totalRAM"`
	AvailableRAM uint64                    `json:"availableRAM"`
	DiskMiB      uint64                    `json:"diskMiB"`
}

type cpuSample struct{ total, idle uint64 }
type cpuMonitor struct {
	mu       sync.Mutex
	previous cpuSample
	at       time.Time
	usage    *float64
}

func parseCPU(raw string) cpuSample {
	var user, nice, system, idle, wait, irq, soft, steal uint64
	line, _, _ := strings.Cut(raw, "\n")
	if _, err := fmt.Sscanf(line, "cpu %d %d %d %d %d %d %d %d", &user, &nice, &system, &idle, &wait, &irq, &soft, &steal); err != nil {
		return cpuSample{}
	}
	// Guest ticks are already included in user and nice.
	return cpuSample{user + nice + system + idle + wait + irq + soft + steal, idle + wait}
}

func (m *cpuMonitor) sample(now time.Time, current cpuSample) *float64 {
	m.mu.Lock()
	defer m.mu.Unlock()
	if current.total == 0 {
		return nil
	}
	if now.Sub(m.at) < time.Second {
		return m.usage
	}
	old := m.previous
	m.previous, m.at, m.usage = current, now, nil
	if old.total == 0 || current.total <= old.total || current.idle < old.idle {
		return nil
	}
	ticks, unused := current.total-old.total, current.idle-old.idle
	if unused > ticks {
		return nil
	}
	usage := 100 * float64(ticks-unused) / float64(ticks)
	m.usage = &usage
	return m.usage
}

func memoryMiB(raw string) (uint64, uint64) {
	var total, available uint64
	var seen bool
	for line := range strings.SplitSeq(raw, "\n") {
		if strings.HasPrefix(line, "MemTotal:") {
			if _, err := fmt.Sscanf(line, "MemTotal: %d kB", &total); err != nil {
				return 0, 0
			}
		}
		if strings.HasPrefix(line, "MemAvailable:") {
			_, err := fmt.Sscanf(line, "MemAvailable: %d kB", &available)
			seen = err == nil
		}
	}
	if !seen || available > total {
		return 0, 0
	}
	return total >> 10, available >> 10
}

func (n *Network) monitorCPU() {
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		if raw, e := os.ReadFile("/proc/stat"); e == nil {
			n.cpu.sample(time.Now(), parseCPU(string(raw)))
		}
		select {
		case <-n.life.Done():
			return
		case <-ticker.C:
		}
	}
}

func (n *Network) resources() (NodeResources, uint64, error) {
	r := NodeResources{Box: n.boxStatus(), WAL: n.wal.Load()}
	if n.account.Node != "" {
		s := n.account.Status()
		r.Account = &s
	}
	if raw, e := os.ReadFile("/proc/stat"); e == nil {
		r.CPU = n.cpu.sample(time.Now(), parseCPU(string(raw)))
	}
	if raw, e := os.ReadFile("/proc/meminfo"); e == nil {
		r.TotalRAM, r.AvailableRAM = memoryMiB(string(raw))
	}
	var disk unix.Statfs_t
	err := unix.Statfs(n.root, &disk)
	if err != nil {
		return r, 0, err
	}
	r.DiskMiB = uint64(disk.Blocks) * uint64(disk.Bsize) >> 20
	return r, uint64(disk.Bavail) * uint64(disk.Bsize) >> 20, nil
}
