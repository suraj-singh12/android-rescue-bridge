// Package procstat reads Linux process memory counters for evidence.
package procstat

import (
	"bufio"
	"fmt"
	"os"
	"strconv"
	"strings"
)

// KB returns a /proc/<pid>/status field (e.g. "VmHWM", "VmRSS") in KiB.
func KB(pid int, field string) int64 {
	p := "/proc/self/status"
	if pid > 0 {
		p = fmt.Sprintf("/proc/%d/status", pid)
	}
	f, err := os.Open(p)
	if err != nil {
		return -1
	}
	defer f.Close()
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if strings.HasPrefix(line, field+":") {
			fs := strings.Fields(line)
			if len(fs) >= 2 {
				v, _ := strconv.ParseInt(fs[1], 10, 64)
				return v
			}
		}
	}
	return -1
}

// SelfPeakMiB is this process's peak resident set size in MiB.
func SelfPeakMiB() float64 { return float64(KB(0, "VmHWM")) / 1024 }
