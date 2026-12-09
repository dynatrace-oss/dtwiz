package dotnet

import (
	"errors"
	"os"
	"testing"
)

// stubRename makes renameFn return the given errors in order, then nil, and
// returns a pointer to the number of calls.
func stubRename(t *testing.T, errs ...error) *int {
	t.Helper()
	calls := 0
	origRename, origDelay := renameFn, renameDelay
	renameFn = func(_, _ string) error {
		calls++
		if calls <= len(errs) {
			return errs[calls-1]
		}
		return nil
	}
	renameDelay = 0
	t.Cleanup(func() { renameFn, renameDelay = origRename, origDelay })
	return &calls
}

func TestRenameWithRetry_SucceedsAtFirstAttempt(t *testing.T) {
	// Arrange
	calls := stubRename(t)

	// Act
	err := renameWithRetry("from", "to")

	// Assert
	if err != nil {
		t.Fatalf("renameWithRetry: %v", err)
	}
	if *calls != 1 {
		t.Errorf("rename called %d times, want 1", *calls)
	}
}

func TestRenameWithRetry_DoesNotRetryOtherErrors(t *testing.T) {
	// Arrange
	other := &os.LinkError{Op: "rename", Old: "from", New: "to", Err: os.ErrNotExist}
	calls := stubRename(t, other, other)

	// Act
	err := renameWithRetry("from", "to")

	// Assert
	if !errors.Is(err, os.ErrNotExist) {
		t.Errorf("renameWithRetry error = %v, want %v", err, os.ErrNotExist)
	}
	if *calls != 1 {
		t.Errorf("rename called %d times, want 1", *calls)
	}
}
