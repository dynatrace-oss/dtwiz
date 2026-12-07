package oauthlogin

import (
	"os"

	"github.com/dynatrace-oss/dtctl/sdk/session"
)

// DtctlEnvironment returns the environment of dtctl's current context, or ""
// when dtctl has no config or no current context. It only reads dtctl's
// config. It honors DTCTL_CONFIG like dtctl, and never uses a .dtctl.yaml in
// the working directory, which dtctl treats as untrusted.
func DtctlEnvironment() string {
	path := os.Getenv(session.EnvConfig)
	if path == "" {
		path = session.DefaultConfigPath()
	}
	if _, err := os.Stat(path); err != nil {
		return ""
	}
	cfg, err := session.LoadFrom(path)
	if err != nil {
		return ""
	}
	nc, err := cfg.GetContext(cfg.CurrentContext)
	if err != nil {
		return ""
	}
	return normalize(nc.Context.Environment)
}
