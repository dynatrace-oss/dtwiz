//go:build windows

package dotnet

import (
	"errors"
	"os"
	"testing"

	"golang.org/x/sys/windows"
)

func TestRenameWithRetry_RetriesWhileFileIsInUse(t *testing.T) {
	tests := []struct {
		name  string
		errno windows.Errno
	}{
		{name: "access denied", errno: windows.ERROR_ACCESS_DENIED},
		{name: "sharing violation", errno: windows.ERROR_SHARING_VIOLATION},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			inUse := &os.LinkError{Op: "rename", Old: "from", New: "to", Err: tt.errno}
			calls := stubRename(t, inUse, inUse)

			// Act
			err := renameWithRetry("from", "to")

			// Assert
			if err != nil {
				t.Fatalf("renameWithRetry: %v", err)
			}
			if *calls != 3 {
				t.Errorf("rename called %d times, want 3", *calls)
			}
		})
	}
}

func TestRenameWithRetry_GivesUpAfterLastAttempt(t *testing.T) {
	// Arrange
	inUse := &os.LinkError{Op: "rename", Old: "from", New: "to", Err: windows.ERROR_ACCESS_DENIED}
	errs := make([]error, renameAttempts+1)
	for i := range errs {
		errs[i] = inUse
	}
	calls := stubRename(t, errs...)

	// Act
	err := renameWithRetry("from", "to")

	// Assert
	if !errors.Is(err, windows.ERROR_ACCESS_DENIED) {
		t.Errorf("renameWithRetry error = %v, want ERROR_ACCESS_DENIED", err)
	}
	if *calls != renameAttempts {
		t.Errorf("rename called %d times, want %d", *calls, renameAttempts)
	}
}
