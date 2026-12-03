//go:build !windows

package dotnet

import (
	"os"
	"os/exec"
	"strconv"
	"strings"
)

// readStartTime asks `ps` for the start time of pid; the C locale keeps the
// month and day names parseable.
func readStartTime(pid int) (string, error) {
	cmd := exec.Command("ps", "-o", "lstart=", "-p", strconv.Itoa(pid))
	cmd.Env = append(os.Environ(), "LC_ALL=C")
	out, err := cmd.Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}
