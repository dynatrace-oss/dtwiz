package dotnet

import (
	"reflect"
	"testing"
)

func TestStopSet(t *testing.T) {
	tests := []struct {
		name         string
		matched      []int
		all          []Process
		wantServices []int
		wantSupers   []int
	}{
		{
			name:    "dotnet watch parent of a matched service",
			matched: []int{20},
			all: []Process{
				{PID: 10, ParentPID: 1, Command: "dotnet watch run"},
				{PID: 20, ParentPID: 10, Command: "/p/bin/Debug/net8.0/App"},
			},
			wantServices: []int{20},
			wantSupers:   []int{10},
		},
		{
			name:    "dotnet run parent on Windows, child only matched",
			matched: []int{20},
			all: []Process{
				{PID: 10, ParentPID: 5, Command: `"C:\Program Files\dotnet\dotnet.exe" run`},
				{PID: 20, ParentPID: 10, Command: `"C:\p\bin\Debug\net8.0\App.exe"`},
			},
			wantServices: []int{20},
			wantSupers:   []int{10},
		},
		{
			name:    "supervisor that is matched itself is not listed twice",
			matched: []int{10, 20},
			all: []Process{
				{PID: 10, ParentPID: 1, Command: "dotnet run"},
				{PID: 20, ParentPID: 10, Command: "/p/bin/Debug/net8.0/App"},
			},
			wantServices: []int{10, 20},
			wantSupers:   nil,
		},
		{
			name:    "parent that is not run or watch is kept",
			matched: []int{20},
			all: []Process{
				{PID: 10, ParentPID: 1, Command: "dotnet build-server"},
				{PID: 20, ParentPID: 10, Command: "/p/bin/Debug/net8.0/App"},
			},
			wantServices: []int{20},
			wantSupers:   nil,
		},
		{
			name:    "shell parent is kept",
			matched: []int{20},
			all: []Process{
				{PID: 10, ParentPID: 1, Command: "-zsh"},
				{PID: 20, ParentPID: 10, Command: "/p/bin/Debug/net8.0/App"},
			},
			wantServices: []int{20},
			wantSupers:   nil,
		},
		{
			name:    "dotnet dll parent is not a supervisor",
			matched: []int{20},
			all: []Process{
				{PID: 10, ParentPID: 1, Command: "dotnet /other/Tool.dll"},
				{PID: 20, ParentPID: 10, Command: "/p/bin/Debug/net8.0/App"},
			},
			wantServices: []int{20},
			wantSupers:   nil,
		},
		{
			name:         "unknown parent",
			matched:      []int{20},
			all:          []Process{{PID: 20, ParentPID: 0, Command: "/p/App"}},
			wantServices: []int{20},
			wantSupers:   nil,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			services, supers := StopSet(tt.matched, tt.all)

			// Assert
			if !reflect.DeepEqual(services, tt.wantServices) {
				t.Errorf("services = %v, want %v", services, tt.wantServices)
			}
			if !reflect.DeepEqual(supers, tt.wantSupers) {
				t.Errorf("supervisors = %v, want %v", supers, tt.wantSupers)
			}
		})
	}
}
