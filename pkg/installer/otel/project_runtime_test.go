package otel

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestResolveProjectRuntime(t *testing.T) {
	tests := []struct {
		name        string
		files       map[string]string
		noProject   bool
		runtimeFlag string
		want        RuntimeID
		wantErr     error
		wantErrText string
	}{
		{name: "no runtime flag", files: map[string]string{"pom.xml": ""}, runtimeFlag: "", want: ""},
		{name: "runtime without project", noProject: true, runtimeFlag: "java", wantErr: ErrRuntimeRequiresProject},
		{name: "wrong case", files: map[string]string{"requirements.txt": ""}, runtimeFlag: "Python", wantErrText: `unknown runtime "Python" (` + validRuntimesText + `)`},
		{name: "more than one value", files: map[string]string{"pom.xml": ""}, runtimeFlag: "java,go", wantErr: ErrRuntimeSingleValue},
		{name: "two runtimes resolved to python", files: map[string]string{"package.json": "{}", "requirements.txt": ""}, runtimeFlag: "python", want: RuntimePython},
		{name: "dotnet overrides node precedence", files: map[string]string{"package.json": "{}", "App.csproj": ""}, runtimeFlag: "dotnet", want: RuntimeDotNet},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			project := ""
			if !tt.noProject {
				project = t.TempDir()
				writeTree(t, project, tt.files)
			}

			// Act
			got, err := ResolveProjectRuntime(project, tt.runtimeFlag)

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

func TestResolveProjectRuntime_NoMarkersForRuntime(t *testing.T) {
	// Arrange
	web := filepath.Join(t.TempDir(), "web")
	writeTree(t, web, map[string]string{"package.json": "{}"})

	// Act
	_, err := ResolveProjectRuntime(web, "python")

	// Assert
	assert.EqualError(t, err, "no python project markers in "+web)
}

func TestResolveProjectRuntime_MissingProject(t *testing.T) {
	// Arrange
	missing := filepath.Join(t.TempDir(), "nope")

	// Act
	_, err := ResolveProjectRuntime(missing, "python")

	// Assert
	assert.EqualError(t, err, "project path not found: "+missing)
}
