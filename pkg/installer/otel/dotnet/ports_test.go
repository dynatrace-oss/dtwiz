package dotnet_test

import (
	"net"
	"testing"

	"github.com/dynatrace-oss/dtwiz/pkg/installer/otel/dotnet"
)

func TestLaunchSettingsHTTPURL(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    string
	}{
		{name: "http profile", content: `{"profiles":{"http":{"commandName":"Project","applicationUrl":"http://localhost:5221"}}}`, want: "http://localhost:5221"},
		{name: "https ignored, http of same profile used", content: `{"profiles":{"https":{"commandName":"Project","applicationUrl":"https://localhost:7000;http://localhost:5000"}}}`, want: "http://localhost:5000"},
		{name: "only https", content: `{"profiles":{"https":{"commandName":"Project","applicationUrl":"https://localhost:7000"}}}`},
		{name: "IIS profile ignored", content: `{"profiles":{"IIS Express":{"commandName":"IISExpress","applicationUrl":"http://localhost:1111"}}}`},
		{name: "comments tolerated", content: "{\n// dev\n\"profiles\":{\"http\":{\"commandName\":\"Project\",\"applicationUrl\":\"http://localhost:5300\"}}}", want: "http://localhost:5300"},
		{name: "invalid JSON", content: `{`},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			// Arrange
			dir := t.TempDir()
			writeFile(t, dir, "Properties/launchSettings.json", tt.content)

			// Act
			got := dotnet.LaunchSettingsHTTPURL(dir)

			// Assert
			if got != tt.want {
				t.Errorf("LaunchSettingsHTTPURL() = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestLaunchSettingsHTTPURL_NoFile(t *testing.T) {
	if got := dotnet.LaunchSettingsHTTPURL(t.TempDir()); got != "" {
		t.Errorf("LaunchSettingsHTTPURL() = %q, want empty", got)
	}
}

func TestPortFree_TakenPort(t *testing.T) {
	// Arrange
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Skip("cannot listen:", err)
	}
	defer l.Close()
	port := l.Addr().(*net.TCPAddr).Port

	// Act / Assert
	if dotnet.PortFree(port) {
		t.Errorf("PortFree(%d) = true while a listener holds it", port)
	}
}

func TestDiscoverProjects_ReportsAppHostsSeparately(t *testing.T) {
	// Arrange
	dir := t.TempDir()
	writeFile(t, dir, "Api/Api.csproj", `<Project Sdk="`+webProj+`"><PropertyGroup><TargetFramework>net8.0</TargetFramework></PropertyGroup></Project>`)
	writeFile(t, dir, "AppHost/AppHost.csproj", `<Project Sdk="Microsoft.NET.Sdk"><PropertyGroup><OutputType>Exe</OutputType></PropertyGroup><ItemGroup><PackageReference Include="Aspire.Hosting.AppHost"/></ItemGroup></Project>`)

	// Act
	got := dotnet.DiscoverProjects(dir, nil)

	// Assert
	if names := serviceNames(got.Services); len(names) != 1 || names[0] != "Api" {
		t.Errorf("services = %v, want [Api]", names)
	}
	if len(got.AppHosts) != 1 || got.AppHosts[0] != "AppHost" {
		t.Errorf("AppHosts = %v, want [AppHost]", got.AppHosts)
	}
}
