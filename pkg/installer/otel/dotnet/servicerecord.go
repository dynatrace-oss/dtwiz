package dotnet

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"time"
)

// ServiceRecord describes one service dtwiz launched. PID and Started together
// identify the process: a reused PID has a different start time.
type ServiceRecord struct {
	Name    string    `json:"name"`
	Dir     string    `json:"dir"`
	Library string    `json:"library"`
	PID     int       `json:"pid"`
	Started time.Time `json:"started"`
}

type recordFile struct {
	Services []ServiceRecord `json:"services"`
}

// DefaultRecordPath is the file that records launched services, beside the
// other dtwiz-owned files in the user's home directory.
func DefaultRecordPath() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("determine home directory: %w", err)
	}
	return filepath.Join(home, ".opentelemetry", "dtwiz", "dotnet-services.json"), nil
}

// ReadRecords returns the recorded services. A missing file is not an error.
func ReadRecords(path string) ([]ServiceRecord, error) {
	data, err := os.ReadFile(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var f recordFile
	if err := json.Unmarshal(data, &f); err != nil {
		return nil, fmt.Errorf("parse %s: %w", path, err)
	}
	return f.Services, nil
}

// AddRecord stores rec, replacing an earlier record of the same service
// (same name and project directory) so a service appears once.
func AddRecord(path string, rec ServiceRecord) error {
	existing, err := ReadRecords(path)
	if err != nil {
		// An unreadable record is replaced rather than blocking the launch.
		existing = nil
	}
	kept := make([]ServiceRecord, 0, len(existing)+1)
	for _, r := range existing {
		if r.Name == rec.Name && r.Dir == rec.Dir {
			continue
		}
		kept = append(kept, r)
	}
	kept = append(kept, rec)

	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(recordFile{Services: kept}, "", "  ")
	if err != nil {
		return err
	}
	tmp := path + ".tmp"
	if err := os.WriteFile(tmp, append(data, '\n'), 0o644); err != nil {
		return err
	}
	return os.Rename(tmp, path)
}

// RemoveRecordFile deletes the record file, and its directory when that is
// empty afterwards. A missing file is not an error.
func RemoveRecordFile(path string) error {
	if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	// Best effort: the directory also holds other dtwiz files.
	_ = os.Remove(filepath.Dir(path))
	return nil
}
