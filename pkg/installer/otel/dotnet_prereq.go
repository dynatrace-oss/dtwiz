package otel

import (
	"fmt"
	"os/exec"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/dynatrace-oss/dtwiz/pkg/installer"
	"github.com/dynatrace-oss/dtwiz/pkg/installer/otel/dotnet"
)

// dotNetMinRuntimeMajor is the lowest modern .NET major the upstream
// instrumentation attaches to (its native profiler logs "Not supported .NET
// version (lower than 10.0)" and the startup hook refuses to load on older
// runtimes, in release 1.20.0). The services still start, uninstrumented, so
// the check has to happen before launching. The scheduled workflow
// .github/workflows/dotnet-instrumentation-minimum.yml opens an issue when
// upstream publishes a release newer than dotNetMinRuntimeReviewedRelease.
const dotNetMinRuntimeMajor = 10

// dotNetMinRuntimeReviewedRelease is the latest upstream release whose notes
// were checked for a change of the minimum runtime. After reviewing a newer
// release (and updating dotNetMinRuntimeMajor if needed), bump this tag.
const dotNetMinRuntimeReviewedRelease = "v1.20.0"

// dotNetDownloadURL is where users get .NET when it is missing.
const dotNetDownloadURL = "https://dotnet.microsoft.com/download"

// Seams replaced in tests.
var (
	dotnetLookPathFn     = func(file string) (string, error) { return installer.ExecLookPath(file) }
	dotnetListRuntimesFn = func() (string, error) {
		out, err := exec.Command("dotnet", "--list-runtimes").Output()
		return string(out), err
	}
)

var (
	netCoreRuntimeLine = regexp.MustCompile(`(?m)^Microsoft\.NETCore\.App (\d+)\.`)
	// modernFramework matches the target framework monikers of modern .NET:
	// net5.0 and later, and netcoreapp2.0 and later.
	modernFramework = regexp.MustCompile(`^(?:net|netcoreapp)(\d+)\.\d+`)
)

// dotNetServiceCheck is the prerequisite verdict for one service.
type dotNetServiceCheck struct {
	Service dotnet.Service
	// Instrumented is true when the service can be instrumented.
	Instrumented bool
	// Note explains why a service is skipped, or qualifies one that is not.
	Note string
}

// dotNetPrerequisites is the result of checking the machine against a project's services.
type dotNetPrerequisites struct {
	// DotnetMissing is true when `dotnet` is not on PATH.
	DotnetMissing bool
	Services      []dotNetServiceCheck
}

// checkDotNetPrerequisites checks that `dotnet` is available and that, for each
// service the instrumentation supports, a runtime of exactly its target
// framework's major version is installed: a newer major does not run an older
// application unless the runtime rolls forward, which is not the default and
// which dtwiz does not change. Services that cannot be instrumented
// regardless of the machine are reported with their reason; services whose
// framework or installed runtimes cannot be determined are not blocked.
func checkDotNetPrerequisites(services []dotnet.Service) dotNetPrerequisites {
	res := dotNetPrerequisites{}
	if _, err := dotnetLookPathFn("dotnet"); err != nil {
		res.DotnetMissing = true
	}

	var majors []int
	runtimesKnown := false
	if !res.DotnetMissing {
		if out, err := dotnetListRuntimesFn(); err == nil {
			majors = parseNetCoreRuntimeMajors(out)
			runtimesKnown = len(majors) > 0
		}
	}

	for _, s := range services {
		check := dotNetServiceCheck{Service: s}
		switch {
		case s.UnsupportedReason() != "":
			check.Note = s.UnsupportedReason()
		case res.DotnetMissing:
			check.Note = ".NET is not installed"
		default:
			check.Instrumented, check.Note = checkRuntimeFor(s, majors, runtimesKnown)
			if check.Instrumented {
				check.Service.TargetFramework = chooseTargetFramework(s, majors, runtimesKnown)
			}
		}
		res.Services = append(res.Services, check)
	}
	return res
}

// modernMajors returns the majors of the service's modern target frameworks.
func modernMajors(s dotnet.Service) []int {
	var majors []int
	for _, f := range s.Frameworks {
		if m := modernFramework.FindStringSubmatch(f); m != nil {
			if major, err := strconv.Atoi(m[1]); err == nil {
				majors = append(majors, major)
			}
		}
	}
	return majors
}

// supportedMajors returns the majors at or above the instrumentation's minimum.
func supportedMajors(majors []int) []int {
	var supported []int
	for _, major := range majors {
		if major >= dotNetMinRuntimeMajor {
			supported = append(supported, major)
		}
	}
	return supported
}

func checkRuntimeFor(s dotnet.Service, installed []int, runtimesKnown bool) (ok bool, note string) {
	required := modernMajors(s)
	if len(required) == 0 {
		return true, "target framework not found in the project or Directory.Build.props, so the runtime was not checked; the instrumentation needs .NET 10 or newer and older runtimes start without telemetry"
	}
	supported := supportedMajors(required)
	if len(supported) == 0 {
		return false, fmt.Sprintf("targets %s, the instrumentation needs .NET %d or newer",
			describeMajors(required), dotNetMinRuntimeMajor)
	}
	required = supported
	if !runtimesKnown {
		return true, "installed runtimes could not be determined, runtime not checked"
	}
	for _, need := range required {
		for _, have := range installed {
			if have == need {
				return true, ""
			}
		}
	}
	note = "requires " + describeMajors(required) + " runtime, not installed"
	if found := distinctMajors(installed); len(found) > 0 {
		note += " (found " + describeMajors(found) + ")"
	}
	return false, note
}

// chooseTargetFramework picks the framework a multi-target service is built
// and launched for: the highest one the instrumentation supports and, when the
// installed runtimes are known, that has a runtime. It returns "" for a service
// with fewer than two frameworks or none that qualifies.
func chooseTargetFramework(s dotnet.Service, installed []int, runtimesKnown bool) string {
	if len(s.Frameworks) < 2 {
		return ""
	}
	has := make(map[int]bool, len(installed))
	for _, m := range installed {
		has[m] = true
	}
	best, bestMajor := "", -1
	for _, f := range s.Frameworks {
		m := modernFramework.FindStringSubmatch(f)
		if m == nil {
			continue
		}
		major, err := strconv.Atoi(m[1])
		if err != nil || major < dotNetMinRuntimeMajor || (runtimesKnown && !has[major]) {
			continue
		}
		if major > bestMajor {
			best, bestMajor = f, major
		}
	}
	return best
}

// distinctMajors returns the major versions in ascending order without duplicates.
func distinctMajors(majors []int) []int {
	seen := make(map[int]bool, len(majors))
	var out []int
	for _, m := range majors {
		if !seen[m] {
			seen[m] = true
			out = append(out, m)
		}
	}
	sort.Ints(out)
	return out
}

// describeMajors renders ".NET 8" or ".NET 6 or 8" for the required majors.
func describeMajors(majors []int) string {
	parts := make([]string, len(majors))
	for i, m := range majors {
		parts[i] = strconv.Itoa(m)
	}
	return ".NET " + strings.Join(parts, " or ")
}

// parseNetCoreRuntimeMajors extracts the major versions of the installed
// Microsoft.NETCore.App runtimes from `dotnet --list-runtimes` output.
func parseNetCoreRuntimeMajors(out string) []int {
	var majors []int
	for _, m := range netCoreRuntimeLine.FindAllStringSubmatch(out, -1) {
		if major, err := strconv.Atoi(m[1]); err == nil {
			majors = append(majors, major)
		}
	}
	return majors
}
