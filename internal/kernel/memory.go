package kernel

import (
	"bytes"
	"math"
	"os"
	"runtime"
	"strconv"
)

// Mihomo's /connections returns a cached RSS that can stay zero until a
// separate /memory stream is opened. Sample the managed core, not the panel
// or the whole NAS. A missing procfs must not break traffic collection.
func (p *process) memoryBytes(reported int64) int64 {
	if runtime.GOOS == "linux" && p.binary != "" && p.cmd != nil && p.cmd.Process != nil && p.cmd.Process.Pid > 0 {
		path := "/proc/" + strconv.Itoa(p.cmd.Process.Pid) + "/statm"
		if data, err := os.ReadFile(path); err == nil {
			if rss := residentBytes(data, int64(os.Getpagesize())); rss > 0 {
				return rss
			}
		}
	}
	return max(0, reported)
}

// The second statm field is resident pages. ARM systems can use larger pages.
func residentBytes(statm []byte, pageSize int64) int64 {
	fields := bytes.Fields(statm)
	if len(fields) < 2 || pageSize <= 0 {
		return 0
	}
	pages, err := strconv.ParseInt(string(fields[1]), 10, 64)
	if err != nil || pages <= 0 || pages > math.MaxInt64/pageSize {
		return 0
	}
	return pages * pageSize
}
