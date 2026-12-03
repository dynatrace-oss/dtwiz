package dotnet_test

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/dynatrace-oss/dtwiz/pkg/installer/otel/dotnet"
)

func TestLogDir_OutsideInstallationRoot(t *testing.T) {
	// Arrange
	home := t.TempDir()
	root := filepath.Join(home, ".opentelemetry", "dotnet")

	// Act
	dir := dotnet.LogDir(home)

	// Assert
	if dir == root || strings.HasPrefix(dir, root+string(filepath.Separator)) {
		t.Errorf("log dir %q is inside the installation root %q", dir, root)
	}
	if !strings.HasPrefix(dir, home) {
		t.Errorf("log dir %q is not below home %q", dir, home)
	}
}

func TestOpenLog_TruncatesPreviousLog(t *testing.T) {
	// Arrange
	dir := filepath.Join(t.TempDir(), "logs")
	f, path, err := dotnet.OpenLog(dir, "Order")
	if err != nil {
		t.Fatal(err)
	}
	_, _ = f.WriteString("old output")
	_ = f.Close()

	// Act
	f2, path2, err := dotnet.OpenLog(dir, "Order")

	// Assert
	if err != nil {
		t.Fatalf("OpenLog() error = %v", err)
	}
	_ = f2.Close()
	data, _ := os.ReadFile(path2)
	if path != path2 || len(data) != 0 {
		t.Errorf("log %q = %q, want the same path and an empty file", path2, data)
	}
}

func TestLogPath_UnsafeServiceNameStaysInDirectory(t *testing.T) {
	// Arrange
	dir := t.TempDir()

	// Act
	got := dotnet.LogPath(dir, "../evil/App name")

	// Assert
	if filepath.Dir(got) != dir || !strings.HasSuffix(got, ".log") {
		t.Errorf("LogPath = %q, want a .log file directly in %q", got, dir)
	}
}

func TestInstrumentationLogDir_BelowServiceLogsAndOutsideInstallRoot(t *testing.T) {
	// Arrange
	home := t.TempDir()
	root := filepath.Join(home, ".opentelemetry", "dotnet")

	// Act
	got := dotnet.InstrumentationLogDir(dotnet.LogDir(home))

	// Assert
	if !strings.HasPrefix(got, dotnet.LogDir(home)+string(filepath.Separator)) || strings.HasPrefix(got, root+string(filepath.Separator)) {
		t.Errorf("InstrumentationLogDir = %q, want below %q and outside %q", got, dotnet.LogDir(home), root)
	}
}
