package otel

import (
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/dynatrace-oss/dtwiz/test/helpers"
)

// allToolchains makes every runtime binary available.
var allToolchains = map[string]string{"java": "/usr/bin/java", "node": "/usr/bin/node", "go": "/usr/bin/go"}

func realPath(t *testing.T, path string) string {
	t.Helper()
	resolved, err := filepath.EvalSymlinks(path)
	require.NoError(t, err)
	return resolved
}

// projectKeys renders projects as "runtime path" for compact comparisons.
func projectKeys(inv ProjectInventory) []string {
	keys := make([]string, 0, len(inv.Projects))
	for _, p := range inv.Projects {
		keys = append(keys, string(p.Runtime)+" "+p.Path)
	}
	return keys
}

func runtimeIDs(inv ProjectInventory) []RuntimeID {
	ids := make([]RuntimeID, 0, len(inv.Runtimes))
	for _, r := range inv.Runtimes {
		ids = append(ids, r.ID)
	}
	return ids
}

func TestDetectProjects_DefaultRootIsWorkingDirectory(t *testing.T) {
	// Arrange
	stubRuntimeToolchain(t, allToolchains, true)
	cwd := t.TempDir()
	writeTree(t, cwd, map[string]string{"gateway/go.mod": "module example.com/gateway\n"})
	helpers.SetTestWorkingDir(t, cwd)

	// Act
	inv, err := DetectProjects(ProjectQuery{})

	// Assert
	require.NoError(t, err)
	root := realPath(t, cwd)
	assert.Equal(t, []string{root}, inv.Roots)
	require.Equal(t, []string{"go " + filepath.Join(root, "gateway")}, projectKeys(inv))
	assert.Equal(t, "example.com/gateway", inv.Projects[0].Module)
	assert.Equal(t, Instrumentable, inv.Projects[0].Status)
}

func TestDetectProjects_ExplicitDirIsTheOnlyRoot(t *testing.T) {
	// Arrange
	stubRuntimeToolchain(t, allToolchains, true)
	cwd := t.TempDir()
	writeTree(t, cwd, map[string]string{"cwdapp/go.mod": "module cwd\n"})
	helpers.SetTestWorkingDir(t, cwd)
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{"other/go.mod": "module other\n"})

	// Act
	inv, err := DetectProjects(ProjectQuery{Dir: dir})

	// Assert
	require.NoError(t, err)
	assert.Equal(t, []string{"go " + filepath.Join(realPath(t, dir), "other")}, projectKeys(inv))
}

func TestDetectProjects_RelativeDirResolvesAgainstWorkingDirectory(t *testing.T) {
	// Arrange
	stubRuntimeToolchain(t, allToolchains, true)
	cwd := t.TempDir()
	writeTree(t, cwd, map[string]string{"sub/app/go.mod": "module app\n"})
	helpers.SetTestWorkingDir(t, cwd)

	// Act
	inv, err := DetectProjects(ProjectQuery{Dir: "sub"})

	// Assert
	require.NoError(t, err)
	assert.Equal(t, []string{filepath.Join(realPath(t, cwd), "sub")}, inv.Roots)
}

func TestDetectProjects_HomeAndBundledExamplesNotAdded(t *testing.T) {
	// Arrange
	stubRuntimeToolchain(t, allToolchains, true)
	home := fakeHome(t)
	writeTree(t, home, map[string]string{
		"homeapp/go.mod": "module homeapp\n",
		".dtwiz/examples/schnitzel/requirements.txt": "flask\n",
	})
	cwd := t.TempDir() // disjoint from home
	if pathsInSameLineage(cwd, home) {
		t.Skipf("temp dirs unexpectedly share lineage (cwd=%q home=%q)", cwd, home)
	}
	helpers.SetTestWorkingDir(t, cwd)

	// Act
	inv, err := DetectProjects(ProjectQuery{})

	// Assert
	require.NoError(t, err)
	assert.Empty(t, projectKeys(inv), "expected no projects from home or bundled examples")
}

func TestDetectProjects_BundledExamplesListedWhenTheyAreTheRoot(t *testing.T) {
	// Arrange
	stubRuntimeToolchain(t, allToolchains, true)
	home := fakeHome(t)
	writeTree(t, home, map[string]string{".dtwiz/examples/schnitzel/requirements.txt": "flask\n"})

	// Act
	inv, err := DetectProjects(ProjectQuery{Dir: filepath.Join(home, ".dtwiz", "examples"), Runtimes: []RuntimeID{RuntimePython}})

	// Assert
	require.NoError(t, err)
	require.Len(t, inv.Projects, 1)
	assert.Equal(t, "schnitzel", filepath.Base(inv.Projects[0].Path))
}

func TestDetectProjects_MissingDirectory(t *testing.T) {
	// Arrange
	missing := filepath.Join(t.TempDir(), "nope")

	// Act
	_, err := DetectProjects(ProjectQuery{Dir: missing})

	// Assert
	assert.EqualError(t, err, "directory not found: "+missing)
}

func TestDetectProjects_RuntimeFilter(t *testing.T) {
	// Arrange
	stubRuntimeToolchain(t, allToolchains, true)
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		"billing/pom.xml":  "<project/>",
		"gateway/go.mod":   "module gateway\n",
		"web/package.json": "{}",
	})

	// Act
	inv, err := DetectProjects(ProjectQuery{Dir: dir, Runtimes: []RuntimeID{RuntimeJava, RuntimeGo}})

	// Assert
	require.NoError(t, err)
	root := realPath(t, dir)
	want := []string{"java " + filepath.Join(root, "billing"), "go " + filepath.Join(root, "gateway")}
	assert.Equal(t, want, projectKeys(inv))
	assert.Equal(t, []RuntimeID{RuntimeJava, RuntimeGo}, runtimeIDs(inv))
}

func TestDetectProjects_UnavailableRuntimeIsListed(t *testing.T) {
	// Arrange
	stubRuntimeToolchain(t, allToolchains, false)
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{"api/requirements.txt": "flask\n"})

	// Act
	inv, err := DetectProjects(ProjectQuery{Dir: dir, Runtimes: []RuntimeID{RuntimePython}})

	// Assert
	require.NoError(t, err)
	require.Len(t, inv.Projects, 1)
	require.Equal(t, RuntimeUnavailable, inv.Projects[0].Status)
	want := []RuntimeStatus{{ID: RuntimePython, Available: false, Reason: "python3 not found on PATH"}}
	assert.Equal(t, want, inv.Runtimes)
}

func TestDetectProjects_UnavailableRuntimeOutsideFilterIsAbsent(t *testing.T) {
	// Arrange
	stubRuntimeToolchain(t, map[string]string{"java": "/usr/bin/java"}, true)
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{"web/package.json": "{}", "billing/pom.xml": "<project/>"})

	// Act
	inv, err := DetectProjects(ProjectQuery{Dir: dir, Runtimes: []RuntimeID{RuntimeJava}})

	// Assert
	require.NoError(t, err)
	assert.Equal(t, []RuntimeID{RuntimeJava}, runtimeIDs(inv))
	for _, p := range inv.Projects {
		assert.Equal(t, RuntimeJava, p.Runtime, "project outside the filter: %+v", p)
	}
}

func TestDetectProjects_DotNetProjectIsInstrumentable(t *testing.T) {
	// Arrange
	stubRuntimeToolchain(t, allToolchains, true)
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{"legacy/Legacy.csproj": "<Project Sdk=\"Microsoft.NET.Sdk\"/>"})

	// Act
	inv, err := DetectProjects(ProjectQuery{Dir: dir, Runtimes: []RuntimeID{RuntimeDotNet}})

	// Assert
	require.NoError(t, err)
	require.Equal(t, []string{"dotnet " + filepath.Join(realPath(t, dir), "legacy")}, projectKeys(inv))
	assert.Equal(t, Instrumentable, inv.Projects[0].Status)
	assert.Contains(t, runtimeIDs(inv), RuntimeDotNet)
}

func TestDetectProjects_ManualStepsRuntime(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	projectDir := filepath.Join(dir, "app")
	origTable := runtimeTableFn
	t.Cleanup(func() { runtimeTableFn = origTable })
	runtimeTableFn = func() []runtimeInfo {
		return []runtimeInfo{{
			id: RuntimePython, name: "Python", enabled: true, endsInManualSteps: true,
			detect: func([]string) []detectedProject {
				return []detectedProject{{ScannedProject: ScannedProject{Path: projectDir, Markers: []string{"marker"}}}}
			},
		}}
	}

	// Act
	inv, err := DetectProjects(ProjectQuery{Dir: dir})

	// Assert
	require.NoError(t, err)
	require.Len(t, inv.Projects, 1)
	assert.Equal(t, ManualSteps, inv.Projects[0].Status)
}

func TestDetectProjects_SortedByPathThenRuntime(t *testing.T) {
	// Arrange
	stubRuntimeToolchain(t, allToolchains, true)
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{
		"web/package.json":     "{}",
		"api/package.json":     "{}",
		"api/requirements.txt": "flask\n",
	})

	// Act
	inv, err := DetectProjects(ProjectQuery{Dir: dir, Runtimes: []RuntimeID{RuntimePython, RuntimeNodeJS}})

	// Assert
	require.NoError(t, err)
	root := realPath(t, dir)
	want := []string{
		"nodejs " + filepath.Join(root, "api"),
		"python " + filepath.Join(root, "api"),
		"nodejs " + filepath.Join(root, "web"),
	}
	assert.Equal(t, want, projectKeys(inv))
}

func TestDetectProjects_EmptyTree(t *testing.T) {
	// Arrange
	stubRuntimeToolchain(t, allToolchains, true)
	dir := t.TempDir()

	// Act
	inv, err := DetectProjects(ProjectQuery{Dir: dir})

	// Assert
	require.NoError(t, err)
	assert.NotNil(t, inv.Projects, "Projects must be an empty slice, not nil")
	assert.Empty(t, inv.Projects)
}

func TestDetectProjects_WritesNothingToStdout(t *testing.T) {
	// Arrange
	stubRuntimeToolchain(t, nil, false) // every runtime unavailable
	dir := t.TempDir()
	writeTree(t, dir, map[string]string{"api/requirements.txt": "flask\n", "web/package.json": "{}"})

	// Act
	var err error
	output := helpers.CaptureStdout(t, func() {
		_, err = DetectProjects(ProjectQuery{Dir: dir})
	})

	// Assert
	assert.NoError(t, err)
	assert.Empty(t, output, "expected no stdout output")
}

func TestDetectProjects_UnknownRuntimeRejected(t *testing.T) {
	// Arrange
	dir := t.TempDir()

	// Act
	_, err := DetectProjects(ProjectQuery{Dir: dir, Runtimes: []RuntimeID{"ruby"}})

	// Assert
	assert.ErrorContains(t, err, `unknown runtime "ruby"`)
}
