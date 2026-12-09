package otel

import (
	"errors"
	"reflect"
	"testing"
)

const validRuntimesText = "valid: python, java, nodejs, go, dotnet"

func TestActiveRuntimeIDs(t *testing.T) {
	// Arrange
	want := []RuntimeID{RuntimePython, RuntimeJava, RuntimeNodeJS, RuntimeGo, RuntimeDotNet}

	// Act
	got := ActiveRuntimeIDs()

	// Assert
	if !reflect.DeepEqual(got, want) {
		t.Errorf("ActiveRuntimeIDs() = %v, want %v", got, want)
	}
}

func TestParseRuntimeFilter(t *testing.T) {
	tests := []struct {
		name        string
		value       string
		want        []RuntimeID
		wantErrText string
	}{
		{name: "empty means no filter", value: "", want: nil},
		{name: "two runtimes", value: "java,go", want: []RuntimeID{RuntimeJava, RuntimeGo}},
		{name: "duplicates collapsed", value: "java,java", want: []RuntimeID{RuntimeJava}},
		{name: "dotnet accepted", value: "dotnet", want: []RuntimeID{RuntimeDotNet}},
		{name: "wrong case rejected", value: "JAVA", wantErrText: `unknown runtime "JAVA" (` + validRuntimesText + `)`},
		{name: "alias rejected", value: "golang", wantErrText: `unknown runtime "golang" (` + validRuntimesText + `)`},
		{name: "empty element rejected", value: "java,", wantErrText: `unknown runtime "" (` + validRuntimesText + `)`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got, err := ParseRuntimeFilter(tt.value)

			// Assert
			if tt.wantErrText != "" {
				var unknown *UnknownRuntimeError
				if !errors.As(err, &unknown) || err.Error() != tt.wantErrText {
					t.Errorf("ParseRuntimeFilter(%q) error = %v, want %q", tt.value, err, tt.wantErrText)
				}
				return
			}
			if err != nil {
				t.Fatalf("ParseRuntimeFilter(%q) unexpected error: %v", tt.value, err)
			}
			if !reflect.DeepEqual(got, tt.want) {
				t.Errorf("ParseRuntimeFilter(%q) = %v, want %v", tt.value, got, tt.want)
			}
		})
	}
}

func TestParseRuntime(t *testing.T) {
	tests := []struct {
		name        string
		value       string
		want        RuntimeID
		wantErr     error
		wantErrText string
	}{
		{name: "single value", value: "python", want: RuntimePython},
		{name: "dotnet accepted", value: "dotnet", want: RuntimeDotNet},
		{name: "list rejected", value: "java,go", wantErr: ErrRuntimeSingleValue},
		{name: "wrong case rejected", value: "Python", wantErrText: `unknown runtime "Python" (` + validRuntimesText + `)`},
		{name: "empty rejected", value: "", wantErrText: `unknown runtime "" (` + validRuntimesText + `)`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Act
			got, err := ParseRuntime(tt.value)

			// Assert
			switch {
			case tt.wantErr != nil:
				if !errors.Is(err, tt.wantErr) {
					t.Errorf("ParseRuntime(%q) error = %v, want %v", tt.value, err, tt.wantErr)
				}
			case tt.wantErrText != "":
				if err == nil || err.Error() != tt.wantErrText {
					t.Errorf("ParseRuntime(%q) error = %v, want %q", tt.value, err, tt.wantErrText)
				}
			default:
				if err != nil || got != tt.want {
					t.Errorf("ParseRuntime(%q) = %q, %v; want %q, nil", tt.value, got, err, tt.want)
				}
			}
		})
	}
}
