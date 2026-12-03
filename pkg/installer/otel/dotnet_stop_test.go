package otel

import (
	"reflect"
	"testing"
)

func stubDotNetStop(t *testing.T, listed []DetectedProcess, parents map[int]int) *[][]int {
	t.Helper()
	oldStop, oldList, oldParents := dotnetStopProcessesFn, listProcessesFn, dotnetParentPIDsFn
	t.Cleanup(func() { dotnetStopProcessesFn, listProcessesFn, dotnetParentPIDsFn = oldStop, oldList, oldParents })
	var calls [][]int
	dotnetStopProcessesFn = func(pids []int) { calls = append(calls, append([]int(nil), pids...)) }
	listProcessesFn = func() []DetectedProcess { return listed }
	dotnetParentPIDsFn = func() map[int]int { return parents }
	return &calls
}

func TestStopDotNetProcesses_StopsServiceThenRunningWatchSupervisor(t *testing.T) {
	// Arrange
	calls := stubDotNetStop(t, []DetectedProcess{
		{PID: 10, Command: "dotnet watch run"},
		{PID: 20, Command: "/p/bin/Debug/net10.0/App"},
	}, map[int]int{20: 10})

	// Act
	stopDotNetProcesses([]int{20})

	// Assert
	want := [][]int{{20}, {10}}
	if !reflect.DeepEqual(*calls, want) {
		t.Errorf("stop calls = %v, want %v", *calls, want)
	}
}

func TestStopDotNetProcesses_SkipsSupervisorThatExited(t *testing.T) {
	// Arrange: after the first stop only the dotnet run parent is gone from the listing,
	// so the second listing no longer contains it.
	calls := stubDotNetStop(t, nil, nil)
	lists := [][]DetectedProcess{
		{{PID: 10, Command: "dotnet run"}, {PID: 20, Command: "/p/bin/Debug/net10.0/App"}},
		{},
	}
	listProcessesFn = func() []DetectedProcess {
		l := lists[0]
		if len(lists) > 1 {
			lists = lists[1:]
		}
		return l
	}
	dotnetParentPIDsFn = func() map[int]int { return map[int]int{20: 10} }

	// Act
	stopDotNetProcesses([]int{20})

	// Assert
	want := [][]int{{20}}
	if !reflect.DeepEqual(*calls, want) {
		t.Errorf("stop calls = %v, want %v", *calls, want)
	}
}

func TestStopDotNetProcesses_NothingRunningDoesNothing(t *testing.T) {
	// Arrange
	calls := stubDotNetStop(t, nil, nil)

	// Act
	stopDotNetProcesses(nil)

	// Assert
	if len(*calls) != 0 {
		t.Errorf("stop calls = %v, want none", *calls)
	}
}

func TestStopDotNetProcesses_UnrelatedProcessNotStopped(t *testing.T) {
	// Arrange
	calls := stubDotNetStop(t, []DetectedProcess{
		{PID: 20, Command: "/p/bin/Debug/net10.0/App"},
		{PID: 30, Command: "/other/bin/Debug/net10.0/Other"},
	}, map[int]int{20: 1, 30: 1})

	// Act
	stopDotNetProcesses([]int{20})

	// Assert
	want := [][]int{{20}}
	if !reflect.DeepEqual(*calls, want) {
		t.Errorf("stop calls = %v, want %v", *calls, want)
	}
}
