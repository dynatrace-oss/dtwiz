package otel

import (
	"errors"
	"os"
	"regexp"
	"strconv"
	"testing"

	"github.com/dynatrace-oss/dtwiz/pkg/installer/otel/dotnet"
)

const runtimes10 = "Microsoft.AspNetCore.App 10.0.1 [/usr/share/dotnet/shared/Microsoft.AspNetCore.App]\n" +
	"Microsoft.NETCore.App 10.0.1 [/usr/share/dotnet/shared/Microsoft.NETCore.App]\n"

const runtimes8 = "Microsoft.AspNetCore.App 8.0.4 [/usr/share/dotnet/shared/Microsoft.AspNetCore.App]\n" +
	"Microsoft.NETCore.App 8.0.4 [/usr/share/dotnet/shared/Microsoft.NETCore.App]\n"

// stubDotNet replaces the dotnet lookup and runtime listing for one test.
func stubDotNet(t *testing.T, found bool, listOut string, listErr error) {
	t.Helper()
	oldLook, oldList := dotnetLookPathFn, dotnetListRuntimesFn
	t.Cleanup(func() { dotnetLookPathFn, dotnetListRuntimesFn = oldLook, oldList })
	dotnetLookPathFn = func(string) (string, error) {
		if !found {
			return "", errors.New("not found")
		}
		return "/usr/bin/dotnet", nil
	}
	dotnetListRuntimesFn = func() (string, error) { return listOut, listErr }
}

func TestCheckDotNetPrerequisites(t *testing.T) {
	tests := []struct {
		name        string
		found       bool
		listOut     string
		listErr     error
		service     dotnet.Service
		wantMissing bool
		wantInstr   bool
		wantNote    string
	}{
		{name: "dotnet missing", found: false,
			service: dotnet.Service{Name: "Api", Frameworks: []string{"net10.0"}}, wantMissing: true, wantNote: ".NET is not installed"},
		{name: "runtime present", found: true, listOut: runtimes10,
			service: dotnet.Service{Name: "Api", Frameworks: []string{"net10.0"}}, wantInstr: true},
		{name: "below the instrumentation's minimum even with the runtime installed", found: true, listOut: runtimes8,
			service: dotnet.Service{Name: "Api", Frameworks: []string{"net8.0"}}, wantNote: "targets .NET 8, the instrumentation needs .NET 10 or newer"},
		{name: "netcoreapp moniker below the minimum", found: true, listOut: "Microsoft.NETCore.App 3.1.32 [/x]\n",
			service: dotnet.Service{Name: "Api", Frameworks: []string{"netcoreapp3.1"}}, wantNote: "targets .NET 3, the instrumentation needs .NET 10 or newer"},
		{name: "newer runtime does not run an older application", found: true,
			listOut: "Microsoft.NETCore.App 11.0.0 [/x]\n",
			service: dotnet.Service{Name: "Api", Frameworks: []string{"net10.0"}}, wantNote: "requires .NET 10 runtime, not installed (found .NET 11)"},
		{name: "runtime missing", found: true, listOut: runtimes10,
			service: dotnet.Service{Name: "Api", Frameworks: []string{"net11.0"}}, wantNote: "requires .NET 11 runtime, not installed (found .NET 10)"},
		{name: "found list is distinct and sorted", found: true,
			listOut: "Microsoft.NETCore.App 11.0.1 [/x]\nMicrosoft.NETCore.App 10.0.4 [/x]\nMicrosoft.NETCore.App 10.0.5 [/x]\n",
			service: dotnet.Service{Name: "Api", Frameworks: []string{"net12.0"}}, wantNote: "requires .NET 12 runtime, not installed (found .NET 10 or 11)"},
		{name: "multi-target passes on any satisfied framework", found: true, listOut: runtimes10,
			service: dotnet.Service{Name: "Api", Frameworks: []string{"net11.0", "net10.0"}}, wantInstr: true},
		{name: "multi-target ignores a framework below the minimum", found: true, listOut: runtimes10,
			service: dotnet.Service{Name: "Api", Frameworks: []string{"net8.0", "net10.0"}}, wantInstr: true},
		{name: "multi-target with only the unsupported runtime installed", found: true, listOut: runtimes8,
			service: dotnet.Service{Name: "Api", Frameworks: []string{"net8.0", "net10.0"}}, wantNote: "requires .NET 10 runtime, not installed (found .NET 8)"},
		{name: "multi-target all missing", found: true, listOut: runtimes10,
			service: dotnet.Service{Name: "Api", Frameworks: []string{"net11.0", "net12.0"}}, wantNote: "requires .NET 11 or 12 runtime, not installed (found .NET 10)"},
		{name: "unknown framework is not blocked", found: true, listOut: runtimes10,
			service: dotnet.Service{Name: "Api"}, wantInstr: true, wantNote: "target framework not found in the project or Directory.Build.props, so the runtime was not checked; the instrumentation needs .NET 10 or newer and older runtimes start without telemetry"},
		{name: "unparseable output is not blocked", found: true, listOut: "something unexpected\n",
			service: dotnet.Service{Name: "Api", Frameworks: []string{"net10.0"}}, wantInstr: true,
			wantNote: "installed runtimes could not be determined, runtime not checked"},
		{name: "listing fails is not blocked", found: true, listErr: errors.New("exit 1"),
			service: dotnet.Service{Name: "Api", Frameworks: []string{"net10.0"}}, wantInstr: true,
			wantNote: "installed runtimes could not be determined, runtime not checked"},
		{name: ".NET Framework reason wins", found: true, listOut: runtimes8,
			service:  dotnet.Service{Name: "Legacy", Frameworks: []string{"net48"}, DotNetFramework: true},
			wantNote: ".NET Framework, not supported yet"},
		{name: "self-contained reason wins", found: true, listOut: runtimes8,
			service:  dotnet.Service{Name: "Sc", Frameworks: []string{"net8.0"}, SelfContained: true},
			wantNote: "self-contained, not supported"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			stubDotNet(t, tt.found, tt.listOut, tt.listErr)

			// Act
			got := checkDotNetPrerequisites([]dotnet.Service{tt.service})

			// Assert
			if got.DotnetMissing != tt.wantMissing {
				t.Errorf("DotnetMissing = %v, want %v", got.DotnetMissing, tt.wantMissing)
			}
			if len(got.Services) != 1 {
				t.Fatalf("got %d service checks, want 1", len(got.Services))
			}
			if c := got.Services[0]; c.Instrumented != tt.wantInstr || c.Note != tt.wantNote {
				t.Errorf("check = {Instrumented:%v Note:%q}, want {%v %q}", c.Instrumented, c.Note, tt.wantInstr, tt.wantNote)
			}
		})
	}
}

func TestParseNetCoreRuntimeMajors(t *testing.T) {
	// Arrange
	out := "Microsoft.AspNetCore.App 9.0.1 [/x]\nMicrosoft.NETCore.App 6.0.30 [/x]\nMicrosoft.NETCore.App 8.0.4 [/x]\r\nMicrosoft.WindowsDesktop.App 8.0.4 [/x]\n"

	// Act
	got := parseNetCoreRuntimeMajors(out)

	// Assert
	if len(got) != 2 || got[0] != 6 || got[1] != 8 {
		t.Errorf("majors = %v, want [6 8]", got)
	}
}

func TestChooseTargetFramework(t *testing.T) {
	tests := []struct {
		name       string
		frameworks []string
		installed  []int
		known      bool
		want       string
	}{
		{"highest supported with runtime", []string{"net8.0", "net10.0"}, []int{8, 10}, true, "net10.0"},
		{"declared order does not matter", []string{"net10.0", "net8.0"}, []int{8, 10}, true, "net10.0"},
		{"only the installed one", []string{"net10.0", "net11.0"}, []int{10}, true, "net10.0"},
		{"runtimes unknown picks highest supported", []string{"net8.0", "net10.0", "net11.0"}, nil, false, "net11.0"},
		{"single framework is not chosen", []string{"net10.0"}, []int{10}, true, ""},
		{"none supported", []string{"net8.0", "net9.0"}, []int{8, 9}, true, ""},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			s := dotnet.Service{Name: "Api", Frameworks: tt.frameworks}

			got := chooseTargetFramework(s, tt.installed, tt.known)

			if got != tt.want {
				t.Errorf("chooseTargetFramework() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestCheckDotNetPrerequisites_SetsTargetFrameworkForMultiTarget(t *testing.T) {
	// Arrange
	stubDotNet(t, true, runtimes10, nil)
	services := []dotnet.Service{{Name: "Api", Frameworks: []string{"net8.0", "net10.0"}}}

	// Act
	res := checkDotNetPrerequisites(services)

	// Assert
	if !res.Services[0].Instrumented || res.Services[0].Service.TargetFramework != "net10.0" {
		t.Errorf("service = %+v, want instrumented with TargetFramework net10.0", res.Services[0])
	}
}

// The scheduled workflow .github/workflows/dotnet-instrumentation-minimum.yml
// reads both constants from dotnet_prereq.go with sed, so their declaration
// format is a contract. This fails if a refactor would break the workflow.
func TestDotNetMinRuntimeConstantsAreReadableByWorkflow(t *testing.T) {
	src, err := os.ReadFile("dotnet_prereq.go")
	if err != nil {
		t.Fatal(err)
	}

	if !regexp.MustCompile(`(?m)^const dotNetMinRuntimeReviewedRelease = "` + regexp.QuoteMeta(dotNetMinRuntimeReviewedRelease) + `"$`).Match(src) {
		t.Errorf("dotNetMinRuntimeReviewedRelease must be declared as a single-line string const")
	}
	if !regexp.MustCompile(`(?m)^const dotNetMinRuntimeMajor = ` + strconv.Itoa(dotNetMinRuntimeMajor) + `$`).Match(src) {
		t.Errorf("dotNetMinRuntimeMajor must be declared as a single-line integer const")
	}
	if !regexp.MustCompile(`^v\d+\.\d+\.\d+$`).MatchString(dotNetMinRuntimeReviewedRelease) {
		t.Errorf("dotNetMinRuntimeReviewedRelease = %q, want an upstream tag such as v1.20.0", dotNetMinRuntimeReviewedRelease)
	}
}
