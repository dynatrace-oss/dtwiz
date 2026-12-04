//go:build windows

package dotnet

import (
	"fmt"
	"os/exec"
	"strconv"
	"strings"
)

// readStartTime asks PowerShell for the start time of pid in UTC, RFC 3339.
func readStartTime(pid int) (string, error) {
	script := fmt.Sprintf("(Get-Process -Id %s -ErrorAction Stop).StartTime.ToUniversalTime().ToString('o')", strconv.Itoa(pid))
	out, err := exec.Command("powershell", "-NoProfile", "-NonInteractive", "-Command", script).Output()
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(string(out)), nil
}
