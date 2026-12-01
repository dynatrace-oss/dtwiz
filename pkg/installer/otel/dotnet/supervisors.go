package dotnet

import (
	"sort"
	"strings"
)

// StopSet returns the processes to stop for the matched PIDs, in two groups:
// the matched processes themselves, and the `dotnet run` or `dotnet watch`
// processes that supervise them (a parent of a matched process, found through
// ParentPID in all). Supervisors that are matched themselves are listed only
// in the first group. Unrelated processes and dtwiz are never returned.
func StopSet(matched []int, all []Process) (services, supervisors []int) {
	byPID := make(map[int]Process, len(all))
	for _, p := range all {
		byPID[p.PID] = p
	}
	isMatched := make(map[int]bool, len(matched))
	for _, pid := range matched {
		isMatched[pid] = true
	}
	services = append(services, matched...)

	seen := make(map[int]bool)
	for _, pid := range matched {
		cur := byPID[pid]
		for depth := 0; depth < 8; depth++ {
			parent, ok := byPID[cur.ParentPID]
			if !ok || cur.ParentPID == 0 || !isSupervisor(parent) {
				break
			}
			if !isMatched[parent.PID] && !seen[parent.PID] {
				seen[parent.PID] = true
				supervisors = append(supervisors, parent.PID)
			}
			cur = parent
		}
	}
	sort.Ints(supervisors)
	return services, supervisors
}

// isSupervisor reports whether p is a `dotnet run` or `dotnet watch` process.
func isSupervisor(p Process) bool {
	fields := SplitCommandLine(p.Command)
	if len(fields) < 2 || executableStem(fields[0]) != "dotnet" {
		return false
	}
	for _, arg := range fields[1:] {
		lower := strings.ToLower(arg)
		if strings.HasPrefix(lower, "-") {
			continue
		}
		return lower == "run" || lower == "watch"
	}
	return false
}
