//go:build windows

package otel

import (
	"strings"

	"github.com/dynatrace-oss/dtwiz/pkg/installer/otel/dotnet"
	"github.com/dynatrace-oss/dtwiz/pkg/logger"
)

// listParentPIDs returns the parent process ID of every process.
func listParentPIDs() map[int]int {
	lines, err := winProcessQuery("$true", "\"$($_.ProcessId)|$($_.ParentProcessId)\"")
	if err != nil {
		logger.Debug("parent process listing failed", "err", err)
		return nil
	}
	return dotnet.ParseParentPIDs(strings.Join(lines, "\n"))
}
