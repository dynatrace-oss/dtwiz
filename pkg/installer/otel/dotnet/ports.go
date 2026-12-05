package dotnet

import (
	"encoding/json"
	"net"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

// launchSettingsFile is where a project declares the addresses it listens on
// when started from the SDK.
var launchSettingsFile = filepath.Join("Properties", "launchSettings.json")

var lineComment = regexp.MustCompile(`(?m)^\s*//.*$`)

type launchSettings struct {
	Profiles map[string]struct {
		CommandName    string `json:"commandName"`
		ApplicationURL string `json:"applicationUrl"`
	} `json:"profiles"`
}

// LaunchSettingsHTTPURL returns the plain-HTTP address from the project's
// launchSettings.json, or "". HTTPS addresses are ignored: they need the
// developer certificate, which a background launch cannot prompt for. Profiles
// are read in name order and the first `Project` profile with an HTTP address wins.
func LaunchSettingsHTTPURL(projectDir string) string {
	data, err := os.ReadFile(filepath.Join(projectDir, launchSettingsFile))
	if err != nil {
		return ""
	}
	var ls launchSettings
	if err := json.Unmarshal([]byte(lineComment.ReplaceAllString(string(data), "")), &ls); err != nil {
		return ""
	}
	names := make([]string, 0, len(ls.Profiles))
	for name := range ls.Profiles {
		names = append(names, name)
	}
	sort.Strings(names)
	for _, name := range names {
		profile := ls.Profiles[name]
		if !strings.EqualFold(profile.CommandName, "Project") {
			continue
		}
		for _, raw := range strings.Split(profile.ApplicationURL, ";") {
			raw = strings.TrimSpace(raw)
			if strings.HasPrefix(strings.ToLower(raw), "http://") && URLPort(raw) > 0 {
				return raw
			}
		}
	}
	return ""
}

// URLPort returns the port of an address, or 0.
func URLPort(raw string) int {
	u, err := url.Parse(raw)
	if err != nil {
		return 0
	}
	port, err := strconv.Atoi(u.Port())
	if err != nil {
		return 0
	}
	return port
}

// PortFree reports whether nothing listens on the port on this machine.
func PortFree(port int) bool {
	l, err := net.Listen("tcp", net.JoinHostPort("127.0.0.1", strconv.Itoa(port)))
	if err != nil {
		return false
	}
	_ = l.Close()
	return true
}

// FreePort returns a port nothing listens on.
func FreePort() (int, error) {
	l, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer l.Close()
	return l.Addr().(*net.TCPAddr).Port, nil
}
