package dotnet

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// BuildRunner runs `dotnet` with args in dir with exactly env as its
// environment and returns the combined output. It must stop when ctx is done.
type BuildRunner func(ctx context.Context, dir string, env []string, args ...string) (output string, err error)

// BuildError is a failed build of one service; Output holds the end of the
// build output.
type BuildError struct {
	Service string
	Output  string
	Err     error
}

func (e *BuildError) Error() string {
	return fmt.Sprintf("build of %s failed: %v", e.Service, e.Err)
}

func (e *BuildError) Unwrap() error { return e.Err }

// maxBuildOutputLines is how many trailing lines of a failed build are kept.
const maxBuildOutputLines = 20

// activationEnvKeys are the variables that turn the instrumentation on; a
// build must not see them, or the compiler and MSBuild would be profiled.
var activationEnvKeys = map[string]bool{
	"CORECLR_ENABLE_PROFILING": true,
	"CORECLR_PROFILER":         true,
	"CORECLR_PROFILER_PATH":    true,
	"CORECLR_PROFILER_PATH_32": true,
	"CORECLR_PROFILER_PATH_64": true,
	"DOTNET_STARTUP_HOOKS":     true,
	"OTEL_DOTNET_AUTO_HOME":    true,
}

// withoutActivation returns env without the instrumentation activation
// variables.
func withoutActivation(env []string) []string {
	out := make([]string, 0, len(env))
	for _, kv := range env {
		key, _, _ := strings.Cut(kv, "=")
		if activationEnvKeys[strings.ToUpper(key)] {
			continue
		}
		out = append(out, kv)
	}
	return out
}

// Build builds the service with `dotnet build` in its project directory,
// without the activation environment, and returns the library it launches
// from. A failed build returns a *BuildError with the end of the output.
func Build(ctx context.Context, run BuildRunner, s Service, env []string) (library string, err error) {
	args := []string{"build", s.ProjectFile, "--nologo", "-v", "quiet"}
	if s.TargetFramework != "" && len(s.Frameworks) > 1 {
		args = append(args, "-f", s.TargetFramework)
	}
	out, err := run(ctx, s.Dir, withoutActivation(env), args...)
	if err != nil {
		return "", &BuildError{Service: s.Name, Output: tailLines(out, maxBuildOutputLines), Err: err}
	}
	if lib := msbuildTargetPath(ctx, run, s, env); lib != "" {
		return lib, nil
	}
	if lib, _, found := findBuiltLibrary(s); found {
		return lib, nil
	}
	if lib := defaultLibrary(s); lib != "" {
		if _, err := os.Stat(lib); err == nil {
			return lib, nil
		}
	}
	return "", &BuildError{Service: s.Name, Output: tailLines(out, maxBuildOutputLines),
		Err: fmt.Errorf("the build produced no library for %s", s.Name)}
}

func tailLines(s string, n int) string {
	lines := strings.Split(strings.TrimRight(s, "\r\n"), "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	return strings.TrimSpace(strings.Join(lines, "\n"))
}

// msbuildTargetPath asks MSBuild where the build wrote the library, which
// covers custom output layouts (artifacts output, OutputPath). It returns ""
// when MSBuild cannot say or the file does not exist.
func msbuildTargetPath(ctx context.Context, run BuildRunner, s Service, env []string) string {
	args := []string{"msbuild", s.ProjectFile, "-nologo", "-getProperty:TargetPath"}
	switch {
	case s.TargetFramework != "" && len(s.Frameworks) > 1:
		args = append(args, "-p:TargetFramework="+s.TargetFramework)
	case len(s.Frameworks) > 1:
		args = append(args, "-p:TargetFramework="+s.Frameworks[0])
	}
	out, err := run(ctx, s.Dir, withoutActivation(env), args...)
	if err != nil {
		return ""
	}
	lib := strings.TrimSpace(tailLines(out, 1))
	if !filepath.IsAbs(lib) || !strings.EqualFold(filepath.Ext(lib), ".dll") {
		return ""
	}
	if info, err := os.Stat(lib); err != nil || info.IsDir() {
		return ""
	}
	return lib
}
