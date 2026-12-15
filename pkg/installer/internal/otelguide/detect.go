package otelguide

import (
	"os"
	"path/filepath"
)

// DetectInDir reports the unsupported language whose marker file is directly
// in dir, and the name of that marker. Subdirectories are not searched, and a
// directory with a marker's name does not count. C++ has no marker, so it is
// never detected.
func DetectInDir(dir string) (lang Language, marker string, ok bool) {
	for _, entry := range catalog {
		for _, markerName := range entry.markers {
			info, err := os.Stat(filepath.Join(dir, markerName))
			if err == nil && info.Mode().IsRegular() {
				return entry, markerName, true
			}
		}
	}
	return Language{}, "", false
}
