//go:build !windows

package dotnet

// isTransientRenameError reports false: open files do not block a rename on
// Unix.
func isTransientRenameError(error) bool {
	return false
}
