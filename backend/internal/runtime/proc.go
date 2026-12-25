package runtime

import (
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

type groupSample struct {
	Usage
	cpuTicks uint64
}

// sampleGroup sums RSS and CPU ticks for every process in the group led by
// pgid, reading /proc. On hosts without /proc it returns zeros.
func sampleGroup(pgid int) groupSample {
	var out groupSample
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return out
	}
	for _, entry := range entries {
		pid, err := strconv.Atoi(entry.Name())
		if err != nil {
			continue
		}
		stat, err := os.ReadFile(filepath.Join("/proc", entry.Name(), "stat"))
		if err != nil {
			continue
		}
		// comm may contain spaces/parens; fields after the last ')' start
		// at field 3 (state). pgrp is field 5, utime 14, stime 15.
		s := string(stat)
		idx := strings.LastIndex(s, ")")
		if idx < 0 {
			continue
		}
		fields := strings.Fields(s[idx+1:])
		if len(fields) < 13 {
			continue
		}
		pgrp, _ := strconv.Atoi(fields[2])
		if pgrp != pgid && pid != pgid {
			continue
		}
		utime, _ := strconv.ParseUint(fields[11], 10, 64)
		stime, _ := strconv.ParseUint(fields[12], 10, 64)
		out.cpuTicks += utime + stime
		out.MemoryMB += rssMB(pid)
	}
	return out
}

func rssMB(pid int) float64 {
	raw, err := os.ReadFile(filepath.Join("/proc", strconv.Itoa(pid), "status"))
	if err != nil {
		return 0
	}
	for _, line := range strings.Split(string(raw), "\n") {
		if strings.HasPrefix(line, "VmRSS:") {
			parts := strings.Fields(line)
			if len(parts) >= 2 {
				kb, _ := strconv.ParseFloat(parts[1], 64)
				return kb / 1024.0
			}
		}
	}
	return 0
}
