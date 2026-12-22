package otel

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

const validRuntimesText = "valid: python, java, nodejs, go, dotnet"

func TestActiveRuntimeIDs(t *testing.T) {
	// Arrange
	want := []RuntimeID{RuntimePython, RuntimeJava, RuntimeNodeJS, RuntimeGo, RuntimeDotNet}

	// Act
	got := ActiveRuntimeIDs()

	// Assert
	assert.Equal(t, want, got)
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
				require.ErrorAs(t, err, &unknown)
				assert.EqualError(t, err, tt.wantErrText)
				return
			}
			require.NoError(t, err)
			assert.Equal(t, tt.want, got)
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
				assert.ErrorIs(t, err, tt.wantErr)
			case tt.wantErrText != "":
				assert.EqualError(t, err, tt.wantErrText)
			default:
				require.NoError(t, err)
				assert.Equal(t, tt.want, got)
			}
		})
	}
}
