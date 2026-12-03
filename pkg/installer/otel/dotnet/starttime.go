package dotnet

import (
	"fmt"
	"strings"
	"time"
)

// startTimeTolerance is how far two readings of a process's start time may
// differ and still be the same process: `ps` reports whole seconds, and a
// reading may be rounded differently from the one taken earlier.
const startTimeTolerance = 2 * time.Second

// startTimeReader returns the start time of a process as text: the `ps`
// "lstart" format on Unix, RFC 3339 on Windows. A variable so tests need no
// real process.
var startTimeReader = readStartTime

// ProcessStartTime returns when the process pid started. It fails when the
// process does not exist or its start time cannot be read.
func ProcessStartTime(pid int) (time.Time, error) {
	raw, err := startTimeReader(pid)
	if err != nil {
		return time.Time{}, fmt.Errorf("read start time of process %d: %w", pid, err)
	}
	return parseStartTime(raw)
}

// parseStartTime accepts the `ps -o lstart=` format ("Thu Dec  3 10:11:12
// 2026", local time) and RFC 3339.
func parseStartTime(raw string) (time.Time, error) {
	raw = strings.Join(strings.Fields(raw), " ")
	if raw == "" {
		return time.Time{}, fmt.Errorf("empty start time")
	}
	if t, err := time.Parse(time.RFC3339Nano, raw); err == nil {
		return t, nil
	}
	if t, err := time.ParseInLocation("Mon Jan 2 15:04:05 2006", raw, time.Local); err == nil {
		return t, nil
	}
	return time.Time{}, fmt.Errorf("unrecognized start time %q", raw)
}

// SameStart reports whether two start times belong to the same process. A zero
// time never matches: a process whose start time is unknown is not ours.
func SameStart(a, b time.Time) bool {
	if a.IsZero() || b.IsZero() {
		return false
	}
	d := a.Sub(b)
	if d < 0 {
		d = -d
	}
	return d <= startTimeTolerance
}
