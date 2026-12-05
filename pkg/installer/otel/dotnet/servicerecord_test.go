package dotnet

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func sampleRecord(name string, pid int) ServiceRecord {
	return ServiceRecord{
		Name: name, Dir: "/src/" + name, Library: "/src/" + name + "/bin/" + name + ".dll",
		PID: pid, Started: time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC),
	}
}

func TestRecords_RoundTrip(t *testing.T) {
	// Arrange
	path := filepath.Join(t.TempDir(), "dtwiz", "dotnet-services.json")
	want := sampleRecord("api", 100)

	// Act
	addErr := AddRecord(path, want)
	got, readErr := ReadRecords(path)

	// Assert
	if addErr != nil || readErr != nil {
		t.Fatalf("add error = %v, read error = %v", addErr, readErr)
	}
	if len(got) != 1 || got[0].Name != want.Name || got[0].PID != 100 || !got[0].Started.Equal(want.Started) {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestAddRecord_ReplacesSameService(t *testing.T) {
	// Arrange
	path := filepath.Join(t.TempDir(), "services.json")
	if err := AddRecord(path, sampleRecord("api", 100)); err != nil {
		t.Fatal(err)
	}
	if err := AddRecord(path, sampleRecord("web", 101)); err != nil {
		t.Fatal(err)
	}

	// Act
	err := AddRecord(path, sampleRecord("api", 200))
	got, _ := ReadRecords(path)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if len(got) != 2 {
		t.Fatalf("expected 2 records, got %+v", got)
	}
	for _, r := range got {
		if r.Name == "api" && r.PID != 200 {
			t.Errorf("api record was not replaced: %+v", r)
		}
	}
}

func TestReadRecords_MissingFile(t *testing.T) {
	// Act
	got, err := ReadRecords(filepath.Join(t.TempDir(), "none.json"))

	// Assert
	if err != nil || got != nil {
		t.Errorf("ReadRecords() = %v, %v; want nil, nil", got, err)
	}
}

func TestReadRecords_UnreadableFile(t *testing.T) {
	// Arrange
	path := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Act
	_, err := ReadRecords(path)

	// Assert
	if err == nil {
		t.Error("expected an error for a corrupt record file")
	}
}

func TestAddRecord_ReplacesCorruptFile(t *testing.T) {
	// Arrange
	path := filepath.Join(t.TempDir(), "bad.json")
	if err := os.WriteFile(path, []byte("{not json"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Act
	err := AddRecord(path, sampleRecord("api", 1))
	got, readErr := ReadRecords(path)

	// Assert
	if err != nil || readErr != nil || len(got) != 1 {
		t.Errorf("add = %v, read = %v, records = %v", err, readErr, got)
	}
}

func TestRemoveRecordFile_RemovesFileAndEmptyDir(t *testing.T) {
	// Arrange
	dir := filepath.Join(t.TempDir(), "dtwiz")
	path := filepath.Join(dir, "dotnet-services.json")
	if err := AddRecord(path, sampleRecord("api", 1)); err != nil {
		t.Fatal(err)
	}

	// Act
	err := RemoveRecordFile(path)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if _, statErr := os.Stat(dir); !os.IsNotExist(statErr) {
		t.Errorf("expected the empty directory to be removed, stat error = %v", statErr)
	}
}

func TestRemoveRecordFile_KeepsDirWithOtherFiles(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	path := filepath.Join(dir, "dotnet-services.json")
	other := filepath.Join(dir, "instrumented-dirs.json")
	if err := AddRecord(path, sampleRecord("api", 1)); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(other, []byte("{}"), 0o644); err != nil {
		t.Fatal(err)
	}

	// Act
	err := RemoveRecordFile(path)

	// Assert
	if err != nil {
		t.Fatal(err)
	}
	if _, statErr := os.Stat(other); statErr != nil {
		t.Errorf("other dtwiz file must stay: %v", statErr)
	}
}

func TestRemoveRecordFile_MissingFile(t *testing.T) {
	// Act
	err := RemoveRecordFile(filepath.Join(t.TempDir(), "none.json"))

	// Assert
	if err != nil {
		t.Errorf("a missing file is not an error: %v", err)
	}
}
