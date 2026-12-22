package cmd

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/dynatrace-oss/dtwiz/pkg/installer/otel"
	"github.com/dynatrace-oss/dtwiz/pkg/selfmonitoring"
)

// setAnalyzeProjectsForTest stubs detection, sets the flag variables and
// captures command output; everything is restored on cleanup.
func setAnalyzeProjectsForTest(t *testing.T, runtime string, jsonOut bool, inv otel.ProjectInventory) (*bytes.Buffer, *otel.ProjectQuery) {
	t.Helper()
	origDetect, origRuntime, origDir, origJSON := detectProjectsFn, analyzeProjectsRuntime, analyzeProjectsDir, analyzeJSON
	origSilence := rootCmd.SilenceUsage
	t.Cleanup(func() {
		detectProjectsFn, analyzeProjectsRuntime, analyzeProjectsDir, analyzeJSON = origDetect, origRuntime, origDir, origJSON
		rootCmd.SilenceUsage = origSilence
		analyzeProjectsCmd.SetOut(nil)
	})
	var got otel.ProjectQuery
	detectProjectsFn = func(q otel.ProjectQuery) (otel.ProjectInventory, error) {
		got = q
		return inv, nil
	}
	analyzeProjectsRuntime, analyzeProjectsDir, analyzeJSON = runtime, "", jsonOut
	var out bytes.Buffer
	analyzeProjectsCmd.SetOut(&out)
	return &out, &got
}

func TestAnalyzeCmd_BareAndSubcommandResolveSeparately(t *testing.T) {
	// Act
	bare, _, bareErr := rootCmd.Find([]string{"analyze"})
	sub, _, subErr := rootCmd.Find([]string{"analyze", "projects"})

	// Assert
	assert.NoError(t, bareErr)
	assert.Same(t, analyzeCmd, bare, "bare analyze must resolve to analyzeCmd")
	assert.NotNil(t, analyzeCmd.RunE, "analyzeCmd must have its own handler")
	assert.NoError(t, subErr)
	assert.Same(t, analyzeProjectsCmd, sub, "analyze projects must resolve to analyzeProjectsCmd")
}

func TestAnalyzeProjectsCmd_JSONOutput(t *testing.T) {
	// Arrange
	captureEvents(t)
	inv := otel.ProjectInventory{
		Roots:    []string{"/work"},
		Runtimes: []otel.RuntimeStatus{{ID: otel.RuntimeGo, Available: true}},
		Projects: []otel.InventoryProject{{Runtime: otel.RuntimeGo, Path: "/work/gw", Markers: []string{"go.mod"}}},
	}
	out, query := setAnalyzeProjectsForTest(t, "go", true, inv)

	// Act
	err := analyzeProjectsCmd.RunE(analyzeProjectsCmd, nil)

	// Assert
	require.NoError(t, err)
	var doc map[string]any
	require.NoError(t, json.Unmarshal(out.Bytes(), &doc), "stdout is not a JSON document:\n%s", out.String())
	assert.Equal(t, []otel.RuntimeID{otel.RuntimeGo}, query.Runtimes, "query runtimes")
}

func TestAnalyzeProjectsCmd_TextOutput(t *testing.T) {
	// Arrange
	captureEvents(t)
	out, _ := setAnalyzeProjectsForTest(t, "", false, otel.ProjectInventory{Roots: []string{"/work"}})

	// Act
	err := analyzeProjectsCmd.RunE(analyzeProjectsCmd, nil)

	// Assert
	require.NoError(t, err)
	assert.Contains(t, out.String(), "No projects found.")
}

func TestAnalyzeProjectsCmd_UnknownRuntime(t *testing.T) {
	// Arrange
	captureEvents(t)
	setAnalyzeProjectsForTest(t, "ruby", false, otel.ProjectInventory{})

	// Act
	err := analyzeProjectsCmd.RunE(analyzeProjectsCmd, nil)

	// Assert
	var unknown *otel.UnknownRuntimeError
	require.ErrorAs(t, err, &unknown)
	assert.EqualError(t, err, `unknown runtime "ruby" (valid: python, java, nodejs, go, dotnet)`)
}

func TestAnalyzeProjectsCmd_FiresCompletedEvent(t *testing.T) {
	// Arrange
	captured := captureEvents(t)
	setAnalyzeProjectsForTest(t, "", true, otel.ProjectInventory{})

	// Act
	err := analyzeProjectsCmd.RunE(analyzeProjectsCmd, nil)

	// Assert
	require.NoError(t, err)
	require.Len(t, *captured, 1)
	event := (*captured)[0]
	assert.Equal(t, "analyze", event.Cmd)
	assert.Equal(t, "projects", event.Sub)
	assert.Equal(t, selfmonitoring.StepCompleted, event.StepID)
}

func TestAnalyzeProjectsCmd_HelpListsAllRuntimes(t *testing.T) {
	// Arrange
	captureEvents(t)
	var buf bytes.Buffer
	analyzeProjectsCmd.SetOut(&buf)
	t.Cleanup(func() { analyzeProjectsCmd.SetOut(nil) })

	// Act
	analyzeProjectsCmd.HelpFunc()(analyzeProjectsCmd, nil)

	// Assert
	assert.Contains(t, runtimeUsageLine(buf.String()), "python, java, nodejs, go, dotnet", "--runtime usage line; help:\n%s", buf.String())
}

// runtimeUsageLine returns the help line that documents --runtime.
func runtimeUsageLine(help string) string {
	for _, line := range strings.Split(help, "\n") {
		if strings.Contains(line, "--runtime string") {
			return line
		}
	}
	return ""
}
