package cmd

import (
	"errors"

	"github.com/spf13/cobra"

	"github.com/dynatrace-oss/dtwiz/pkg/featureflags"
	"github.com/dynatrace-oss/dtwiz/pkg/logger"
	"github.com/dynatrace-oss/dtwiz/pkg/oauth"
)

// newOAuthLoginClient returns the client auth login and logout use. Tests
// replace it to log in without a browser.
var newOAuthLoginClient = oauth.New

var errOAuthLoginDisabled = errors.New("auth is an experimental feature; enable it with --oauth-login or DTWIZ_OAUTH_LOGIN=true")

// requireOAuthLogin returns the experimental-feature error while the oauth-login flag is off.
func requireOAuthLogin() error {
	if !featureflags.IsEnabled(featureflags.OAuthLogin) {
		return errOAuthLoginDisabled
	}
	return nil
}

// syncAuthVisibility shows the auth command in help only while the oauth-login flag is on.
func syncAuthVisibility() {
	authCmd.Hidden = !featureflags.IsEnabled(featureflags.OAuthLogin)
}

var authCmd = &cobra.Command{
	Use:    "auth <command>",
	Short:  "Log in to a Dynatrace environment through the browser (experimental)",
	Hidden: true,
	Args:   cobra.MinimumNArgs(1),
	PersistentPreRun: func(cmd *cobra.Command, args []string) {
		// authCmd.PersistentPreRun overrides root's, so reproduce its behaviour here.
		cmd.Root().SilenceUsage = true
		logger.Init(debugFlag, verbosityFlag)
		logger.Verbose("logging: verbose")
		logger.Debug("logging: debug")
		featureflags.ApplyCLIOverrides(cmd.Flags())
		fireInvokedEvent(cmd)
	},
}

func init() {
	authCmd.AddCommand(authLoginCmd)
	authCmd.AddCommand(authLogoutCmd)
	authCmd.AddCommand(authStatusCmd)
}
