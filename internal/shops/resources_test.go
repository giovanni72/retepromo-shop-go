package shops

import (
	"encoding/json/jsontext"
	"encoding/json/v2"
	"runtime"
	"testing"
	"time"

	"app/internal/storagebox"
)

func TestStorageAccountInNodeProps(t *testing.T) {
	for _, tt := range []struct {
		name    string
		account *storagebox.AccountStatus
		want    string
	}{
		{"unmanaged", nil, ""},
		{"first setup", &storagebox.AccountStatus{}, "{}"},
		{"missing mount", &storagebox.AccountStatus{Error: "scratch"}, `{"error":"scratch"}`},
	} {
		t.Run(tt.name, func(t *testing.T) {
			data, err := json.Marshal(NodeResources{Account: tt.account})
			if err != nil {
				t.Fatal(err)
			}
			var props map[string]jsontext.Value
			if err := json.Unmarshal(data, &props); err != nil {
				t.Fatal(err)
			}
			if got := string(props["account"]); got != tt.want {
				t.Fatalf("resources.account = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestResourceSamples(t *testing.T) {
	var m cpuMonitor
	now := time.Now()
	if m.sample(now, parseCPU("cpu  10 0 0 90 0 0 0 0 9 0")) != nil {
		t.Fatal("primo campione")
	}
	p := m.sample(now.Add(time.Second), parseCPU("cpu  20 0 10 160 5 0 0 5 12 0\ncpu0 123"))
	if p == nil || *p != 25 {
		t.Fatal("uso CPU", p)
	}
	if m.sample(now.Add(2*time.Second), cpuSample{1, 1}) != nil || parseCPU("cpu 1 2").total != 0 {
		t.Fatal("reset o campione incompleto")
	}
	total, avail := memoryMiB("MemTotal:  4096 kB\nMemFree: 1 kB\nMemAvailable:  2048 kB\n")
	if total != 4 || avail != 2 {
		t.Fatal("memoria", total, avail)
	}
	for _, bad := range []string{"MemTotal: 2048 kB", "MemTotal: 2048 kB\nMemAvailable: 4096 kB"} {
		if v, _ := memoryMiB(bad); v != 0 {
			t.Fatal("dato incompleto", bad)
		}
	}
}

func TestLinuxResourceReadings(t *testing.T) {
	if runtime.GOOS != "linux" {
		t.Skip("Linux procfs")
	}
	n := Network{root: t.TempDir()}
	_, _, err := n.resources()
	if err != nil {
		t.Fatal(err)
	}
	time.Sleep(1100 * time.Millisecond)
	r, free, err := n.resources()
	if err != nil || r.CPU == nil || *r.CPU < 0 || *r.CPU > 100 || r.TotalRAM == 0 || r.AvailableRAM > r.TotalRAM || r.DiskMiB == 0 || free > r.DiskMiB {
		t.Fatal(r, free, err)
	}
	t.Logf("CPU %.1f%% RAM %d/%d MiB disponibili, disco %d/%d MiB liberi", *r.CPU, r.AvailableRAM, r.TotalRAM, free, r.DiskMiB)
}
