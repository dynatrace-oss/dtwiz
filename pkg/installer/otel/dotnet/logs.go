package dotnet

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// DefaultLogDir is where the output of launched services goes: a dtwiz-owned
// directory in the user's home, beside the instrumentation directory and not
// inside it, because installing a release replaces that directory as a whole.
func DefaultLogDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("determine home directory: %w", err)
	}
	return logDir(home), nil
}

// logDir is the log directory below the given home directory.
func logDir(home string) string {
	return filepath.Join(home, ".opentelemetry", "dotnet-logs")
}

// InstrumentationLogDir is where the instrumentation itself (its native
// profiler and managed loader) writes its logs, below the service log directory.
// The upstream default, /var/log/opentelemetry on Linux and macOS, is not
// writable for a normal user, and the native profiler aborts the application
// when it cannot create it.
func InstrumentationLogDir(logDir string) string {
	return filepath.Join(logDir, "auto-instrumentation")
}

// logPath is the log file of a service in dir.
func logPath(dir, service string) string {
	return filepath.Join(dir, safeFileName(service)+".log")
}

// safeFileName keeps letters, digits, dots, dashes and underscores.
func safeFileName(name string) string {
	var sb strings.Builder
	for _, r := range name {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '.', r == '-', r == '_':
			sb.WriteRune(r)
		default:
			sb.WriteRune('_')
		}
	}
	if sb.Len() == 0 {
		return "service"
	}
	return sb.String()
}

// OpenLog creates the log file of a service in dir, truncating a previous one.
func OpenLog(dir, service string) (*os.File, string, error) {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return nil, "", fmt.Errorf("create log directory %s: %w", dir, err)
	}
	path := logPath(dir, service)
	f, err := os.Create(path)
	if err != nil {
		return nil, "", fmt.Errorf("create log file %s: %w", path, err)
	}
	return f, path, nil
}
