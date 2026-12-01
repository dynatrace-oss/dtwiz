package dotnet

import (
	"strconv"
	"strings"
)

// ParseParentPIDs parses lines of "<pid> <ppid>" (Unix `ps`) or
// "<pid>|<ppid>" (Windows) into a map from process ID to parent process ID.
// Lines that are not two integers are skipped.
func ParseParentPIDs(output string) map[int]int {
	parents := make(map[int]int)
	for _, line := range strings.Split(output, "\n") {
		fields := strings.FieldsFunc(line, func(r rune) bool { return r == ' ' || r == '\t' || r == '|' || r == '\r' })
		if len(fields) != 2 {
			continue
		}
		pid, err1 := strconv.Atoi(fields[0])
		ppid, err2 := strconv.Atoi(fields[1])
		if err1 != nil || err2 != nil {
			continue
		}
		parents[pid] = ppid
	}
	return parents
}

// WithParentPIDs returns processes with their ParentPID filled from parents.
func WithParentPIDs(processes []Process, parents map[int]int) []Process {
	out := make([]Process, len(processes))
	for i, p := range processes {
		p.ParentPID = parents[p.PID]
		out[i] = p
	}
	return out
}
