package dotnet

import (
	"encoding/xml"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
)

// ProjectFile is the statically read content of a project file. MSBuild is not
// evaluated: only unconditional properties are read, from the file itself and,
// for values it does not declare, from the Directory.Build.props that applies
// to it. Conditions and property references are not resolved.
type ProjectFile struct {
	Path         string
	Name         string   // file name without extension
	AssemblyName string   // empty when not declared
	Frameworks   []string // empty when not declared (unknown)
	IsService    bool     // executable, web or worker project that is not a test project
	IsTest       bool
	// IsClientApp is true for mobile and desktop UI apps (MAUI, Android, iOS):
	// they are executables but cannot run as a service on this machine.
	IsClientApp bool
	// IsAppHost is true for an Aspire AppHost: it orchestrates the other
	// services (and needs a container runtime), so it is not launched itself.
	IsAppHost     bool
	LegacyFormat  bool // non-SDK style project file
	SelfContained bool // self-contained or native-AOT publishing
	// DotNetFramework is true when every target framework is .NET Framework.
	DotNetFramework bool
}

type msbuildProject struct {
	XMLName xml.Name
	Sdk     string `xml:"Sdk,attr"`
	Sdks    []struct {
		Name string `xml:"Name,attr"`
	} `xml:"Sdk"`
	Imports []struct {
		Sdk     string `xml:"Sdk,attr"`
		Project string `xml:"Project,attr"`
	} `xml:"Import"`
	PropertyGroups []struct {
		Condition  string `xml:"Condition,attr"`
		Properties []struct {
			XMLName   xml.Name
			Condition string `xml:"Condition,attr"`
			Value     string `xml:",chardata"`
		} `xml:",any"`
	} `xml:"PropertyGroup"`
	ItemGroups []struct {
		PackageReferences []struct {
			Include string `xml:"Include,attr"`
		} `xml:"PackageReference"`
	} `xml:"ItemGroup"`
}

var netFrameworkMoniker = regexp.MustCompile(`^net\d+$`)

// parseProjectFile reads a project file and classifies it.
func parseProjectFile(path string) (ProjectFile, error) {
	doc, err := readMSBuildFile(path)
	if err != nil {
		return ProjectFile{}, err
	}

	// Properties the project does not declare come from Directory.Build.props,
	// which MSBuild imports before the project body: the project wins.
	props := unconditionalProperties(doc)
	for key, value := range sharedProperties(filepath.Dir(path)) {
		if _, declared := props[key]; !declared {
			props[key] = value
		}
	}

	sdks := []string{doc.Sdk}
	for _, s := range doc.Sdks {
		sdks = append(sdks, s.Name)
	}
	for _, i := range doc.Imports {
		sdks = append(sdks, i.Sdk)
	}
	hasSdk, isWeb, isWorker, isTestSdk, isAppHostSdk := false, false, false, false, false
	for _, s := range sdks {
		lower := strings.ToLower(s)
		if lower == "" {
			continue
		}
		hasSdk = true
		isWeb = isWeb || strings.Contains(lower, "microsoft.net.sdk.web") && !strings.Contains(lower, "blazorwebassembly")
		isWorker = isWorker || strings.Contains(lower, "microsoft.net.sdk.worker")
		isAppHostSdk = isAppHostSdk || strings.HasPrefix(lower, "aspire.apphost.sdk")
		isTestSdk = isTestSdk || strings.HasPrefix(lower, "mstest.sdk")
	}

	pf := ProjectFile{
		Path:         path,
		Name:         strings.TrimSuffix(filepath.Base(path), filepath.Ext(path)),
		AssemblyName: props["assemblyname"],
		LegacyFormat: !hasSdk,
	}

	pf.Frameworks = splitFrameworks(props["targetframeworks"])
	if len(pf.Frameworks) == 0 {
		pf.Frameworks = splitFrameworks(props["targetframework"])
	}
	if len(pf.Frameworks) == 0 && pf.LegacyFormat {
		if v := strings.TrimPrefix(strings.ToLower(props["targetframeworkversion"]), "v"); v != "" {
			pf.Frameworks = []string{"net" + strings.ReplaceAll(v, ".", "")}
		}
	}
	pf.DotNetFramework = pf.LegacyFormat
	if !pf.LegacyFormat && len(pf.Frameworks) > 0 {
		pf.DotNetFramework = true
		for _, f := range pf.Frameworks {
			if !netFrameworkMoniker.MatchString(strings.ToLower(f)) {
				pf.DotNetFramework = false
			}
		}
	}

	pf.SelfContained = isTrue(props["selfcontained"]) || isTrue(props["publishaot"])

	pf.IsTest = isTestSdk || isTrue(props["istestproject"])
	for _, ig := range doc.ItemGroups {
		for _, ref := range ig.PackageReferences {
			if isTestPackage(ref.Include) {
				pf.IsTest = true
			}
			if strings.EqualFold(ref.Include, "Aspire.Hosting.AppHost") {
				pf.IsAppHost = true
			}
			if strings.HasPrefix(strings.ToLower(ref.Include), "microsoft.maui.") {
				pf.IsClientApp = true
			}
		}
	}

	pf.IsAppHost = pf.IsAppHost || isAppHostSdk || isTrue(props["isaspirehost"])
	pf.IsTest = pf.IsTest || hasTestSuffix(pf.Name)
	pf.IsClientApp = pf.IsClientApp || isTrue(props["usemaui"]) || hasClientFramework(pf.Frameworks)

	outputType := strings.ToLower(props["outputtype"])
	switch outputType {
	case "exe", "winexe":
		pf.IsService = true
	case "library":
		pf.IsService = false
	default:
		pf.IsService = isWeb || isWorker
	}
	if pf.IsTest || pf.IsClientApp || pf.IsAppHost {
		pf.IsService = false
	}
	return pf, nil
}

// testPackagePrefixes name the packages only test projects reference. Newer
// runners (xUnit v3, MSTest and TUnit on Microsoft.Testing.Platform) are
// executables without Microsoft.NET.Test.Sdk.
var testPackagePrefixes = []string{
	"microsoft.net.test.sdk", "microsoft.testing.platform", "xunit", "mstest",
	"nunit", "tunit",
}

func isTestPackage(name string) bool {
	lower := strings.ToLower(name)
	for _, prefix := range testPackagePrefixes {
		if strings.HasPrefix(lower, prefix) {
			return true
		}
	}
	return false
}

// hasTestSuffix reports a project name that ends in Test or Tests
// (Basket.FunctionalTests, Foo.UnitTests).
func hasTestSuffix(name string) bool {
	lower := strings.ToLower(name)
	return strings.HasSuffix(lower, ".tests") || strings.HasSuffix(lower, ".test")
}

// hasClientFramework reports target frameworks of mobile platforms.
func hasClientFramework(frameworks []string) bool {
	for _, f := range frameworks {
		lower := strings.ToLower(f)
		for _, platform := range []string{"-android", "-ios", "-maccatalyst", "-tizen", "-tvos"} {
			if strings.Contains(lower, platform) {
				return true
			}
		}
	}
	return false
}

func splitFrameworks(value string) []string {
	var out []string
	for _, f := range strings.Split(value, ";") {
		// A reference to another property ("$(Tfm)") cannot be resolved here.
		if f = strings.TrimSpace(f); f != "" && !strings.Contains(f, "$(") {
			out = append(out, f)
		}
	}
	return out
}

func isTrue(v string) bool { return strings.EqualFold(strings.TrimSpace(v), "true") }

// sharedBuildFile is the file MSBuild imports for every project below it.
const sharedBuildFile = "Directory.Build.props"

// maxSharedDepth bounds how many chained Directory.Build.props files are read.
const maxSharedDepth = 8

// readMSBuildFile parses an MSBuild file (project file or props file).
func readMSBuildFile(path string) (msbuildProject, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return msbuildProject{}, fmt.Errorf("reading project file: %w", err)
	}
	var doc msbuildProject
	if err := xml.Unmarshal(data, &doc); err != nil {
		return msbuildProject{}, fmt.Errorf("parsing project file %s: %w", path, err)
	}
	if doc.XMLName.Local != "Project" {
		return msbuildProject{}, fmt.Errorf("parsing project file %s: root element is %q, want Project", path, doc.XMLName.Local)
	}
	return doc, nil
}

// unconditionalProperties returns the lowercase-named properties of doc that
// are not under a condition; the first declaration of a name wins.
func unconditionalProperties(doc msbuildProject) map[string]string {
	props := map[string]string{}
	for _, group := range doc.PropertyGroups {
		if group.Condition != "" {
			continue
		}
		for _, p := range group.Properties {
			if p.Condition != "" {
				continue
			}
			key := strings.ToLower(p.XMLName.Local)
			if _, seen := props[key]; !seen {
				props[key] = strings.TrimSpace(p.Value)
			}
		}
	}
	return props
}

// sharedProperties returns the unconditional properties of the
// Directory.Build.props files that apply to a project in dir: the nearest one
// upward and, while a file imports its parent's Directory.Build.props, the
// ones above it. A nearer file wins over a farther one. Unreadable files end
// the search.
func sharedProperties(dir string) map[string]string {
	merged := map[string]string{}
	for depth := 0; depth < maxSharedDepth; depth++ {
		path := findFileAbove(dir, sharedBuildFile)
		if path == "" {
			break
		}
		doc, err := readMSBuildFile(path)
		if err != nil {
			break
		}
		for key, value := range unconditionalProperties(doc) {
			if _, set := merged[key]; !set {
				merged[key] = value
			}
		}
		if !importsParentBuildFile(doc) {
			break
		}
		fileDir := filepath.Dir(path)
		if dir = filepath.Dir(fileDir); dir == fileDir {
			break
		}
	}
	return merged
}

// findFileAbove returns the path of the nearest file called name in dir or one
// of its ancestors, or "".
func findFileAbove(dir, name string) string {
	for {
		candidate := filepath.Join(dir, name)
		if info, err := os.Stat(candidate); err == nil && !info.IsDir() {
			return candidate
		}
		parent := filepath.Dir(dir)
		if parent == dir {
			return ""
		}
		dir = parent
	}
}

// importsParentBuildFile reports whether doc imports a Directory.Build.props
// from above (the usual `GetPathOfFileAbove('Directory.Build.props', ...)`).
func importsParentBuildFile(doc msbuildProject) bool {
	for _, imp := range doc.Imports {
		if strings.Contains(strings.ToLower(imp.Project), strings.ToLower(sharedBuildFile)) {
			return true
		}
	}
	return false
}
