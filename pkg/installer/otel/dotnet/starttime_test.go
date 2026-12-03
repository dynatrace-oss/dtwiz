package dotnet

import (
	"errors"
	"testing"
	"time"
)

func TestParseStartTime(t *testing.T) {
	tests := []struct {
		name    string
		raw     string
		want    time.Time
		wantErr bool
	}{
		{"ps format with padded day", "Thu Dec  3 10:11:12 2026", time.Date(2026, 12, 3, 10, 11, 12, 0, time.Local), false},
		{"ps format with two-digit day", "Fri Dec 11 08:00:01 2026", time.Date(2026, 12, 11, 8, 0, 1, 0, time.Local), false},
		{"RFC 3339", "2026-12-03T10:11:12.5Z", time.Date(2026, 12, 3, 10, 11, 12, 500000000, time.UTC), false},
		{"empty", "  ", time.Time{}, true},
		{"garbage", "not a time", time.Time{}, true},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got, err := parseStartTime(tt.raw)

			// Assert
			if (err != nil) != tt.wantErr {
				t.Fatalf("parseStartTime(%q) error = %v, wantErr %v", tt.raw, err, tt.wantErr)
			}
			if !tt.wantErr && !got.Equal(tt.want) {
				t.Errorf("parseStartTime(%q) = %v, want %v", tt.raw, got, tt.want)
			}
		})
	}
}

func TestSameStart(t *testing.T) {
	base := time.Date(2026, 12, 3, 10, 0, 0, 0, time.UTC)
	tests := []struct {
		name string
		a, b time.Time
		want bool
	}{
		{"identical", base, base, true},
		{"one second apart", base, base.Add(time.Second), true},
		{"a minute apart", base, base.Add(time.Minute), false},
		{"zero never matches", time.Time{}, time.Time{}, false},
		{"one zero", base, time.Time{}, false},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got := SameStart(tt.a, tt.b)

			// Assert
			if got != tt.want {
				t.Errorf("SameStart() = %v, want %v", got, tt.want)
			}
		})
	}
}

func TestProcessStartTime_ReadsThroughReader(t *testing.T) {
	// Arrange
	old := startTimeReader
	t.Cleanup(func() { startTimeReader = old })
	startTimeReader = func(pid int) (string, error) { return "2026-12-03T10:11:12Z", nil }

	// Act
	got, err := ProcessStartTime(42)

	// Assert
	if err != nil || !got.Equal(time.Date(2026, 12, 3, 10, 11, 12, 0, time.UTC)) {
		t.Errorf("ProcessStartTime() = %v, %v", got, err)
	}
}

func TestProcessStartTime_ReaderFails(t *testing.T) {
	// Arrange
	old := startTimeReader
	t.Cleanup(func() { startTimeReader = old })
	startTimeReader = func(pid int) (string, error) { return "", errors.New("no such process") }

	// Act
	_, err := ProcessStartTime(42)

	// Assert
	if err == nil {
		t.Error("expected an error when the start time cannot be read")
	}
}
