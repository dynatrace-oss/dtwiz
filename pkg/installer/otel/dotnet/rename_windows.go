//go:build windows

package dotnet

import (
	"errors"

	"golang.org/x/sys/windows"
)

// isTransientRenameError reports whether another process holds a file below
// the renamed path open, which ends when that process closes it.
func isTransientRenameError(err error) bool {
	return errors.Is(err, windows.ERROR_ACCESS_DENIED) || errors.Is(err, windows.ERROR_SHARING_VIOLATION)
}
