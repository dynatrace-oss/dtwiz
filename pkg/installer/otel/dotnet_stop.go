package otel

import (
	"fmt"

	"github.com/dynatrace-oss/dtwiz/pkg/installer/otel/dotnet"
	"github.com/dynatrace-oss/dtwiz/pkg/logger"
)

// Seams replaced in tests.
var (
	dotnetStopProcessesFn = stopProcesses
	dotnetParentPIDsFn    = listParentPIDs
)

// stopDotNetProcesses stops the processes matched to the project, then the
// `dotnet run` or `dotnet watch` supervisors of them that are still running
// (a `dotnet run` parent normally exits with its child, a `dotnet watch`
// parent does not). Processes that cannot be stopped are reported by the
// stop function and do not end the run.
func stopDotNetProcesses(pids []int) {
	if len(pids) == 0 {
		return
	}
	fmt.Println("  Stopping running processes...")

	all := listDotNetProcessesWithParents()
	services, supervisors := dotnet.StopSet(pids, all)
	logger.Debug("dotnet processes to stop", "services", services, "supervisors", supervisors)
	dotnetStopProcessesFn(services)

	if len(supervisors) == 0 {
		return
	}
	running := make(map[int]bool)
	for _, p := range listProcessesFn() {
		running[p.PID] = true
	}
	var remaining []int
	for _, pid := range supervisors {
		if running[pid] {
			remaining = append(remaining, pid)
		}
	}
	if len(remaining) > 0 {
		dotnetStopProcessesFn(remaining)
	}
}

// listDotNetProcessesWithParents lists all processes with their parent IDs.
func listDotNetProcessesWithParents() []dotnet.Process {
	all := listProcessesFn()
	in := make([]dotnet.Process, 0, len(all))
	for _, p := range all {
		in = append(in, dotnet.Process{PID: p.PID, Command: p.Command, WorkingDirectory: p.WorkingDirectory})
	}
	return dotnet.WithParentPIDs(in, dotnetParentPIDsFn())
}
