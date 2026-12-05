package dotnet

import (
	"reflect"
	"testing"
)

func TestParseParentPIDs_UnixAndWindowsLines(t *testing.T) {
	// Arrange
	out := "  10   1\n20 10\r\n30|20\nbad line\n40 x\n"

	// Act
	got := ParseParentPIDs(out)

	// Assert
	want := map[int]int{10: 1, 20: 10, 30: 20}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ParseParentPIDs = %v, want %v", got, want)
	}
}

func TestWithParentPIDs_FillsKnownParents(t *testing.T) {
	// Arrange
	in := []Process{{PID: 20, Command: "a"}, {PID: 99, Command: "b"}}

	// Act
	got := WithParentPIDs(in, map[int]int{20: 10})

	// Assert
	if got[0].ParentPID != 10 || got[1].ParentPID != 0 {
		t.Errorf("WithParentPIDs = %#v, want parent 10 and 0", got)
	}
	if in[0].ParentPID != 0 {
		t.Error("input slice was modified")
	}
}
