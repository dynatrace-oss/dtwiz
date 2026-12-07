package cmd

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/dynatrace-oss/dtwiz/pkg/display"
	"github.com/dynatrace-oss/dtwiz/pkg/featureflags"
	"github.com/dynatrace-oss/dtwiz/pkg/installer"
	"github.com/dynatrace-oss/dtwiz/pkg/logger"
	"github.com/dynatrace-oss/dtwiz/pkg/oauthlogin"
)

// loginTimeout bounds the browser login, matching dtctl auth login's default.
const loginTimeout = 5 * time.Minute

// newOAuthLoginClient returns the client auth login and logout use. Tests
// replace it to log in without a browser.
var newOAuthLoginClient = oauthlogin.New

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

var authLoginCmd = &cobra.Command{
	Use:   "login",
	Short: "Log in to a Dynatrace environment through the browser",
	Long: `Log in to a Dynatrace environment through the browser.

The environment comes from --environment or DT_ENVIRONMENT. Without either,
dtwiz uses the environment of dtctl's current context, if dtctl is set up.

dtwiz keeps the session in its own config, with the refresh token in the OS
keyring (or in a file with DTWIZ_TOKEN_STORAGE=file). Running login again
reuses a valid session without opening the browser.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := requireOAuthLogin(); err != nil {
			return err
		}
		envURL := environmentHint()
		if envURL == "" {
			envURL = oauthlogin.DtctlEnvironment()
			if envURL != "" {
				display.Println("Using %s from dtctl's current context.", envURL)
			}
		}
		if envURL == "" {
			return fmt.Errorf("no Dynatrace environment URL configured\n\n" +
				"Set one with --environment or the DT_ENVIRONMENT env var:\n" +
				"  dtwiz auth login --environment https://<your-env>.apps.dynatrace.com")
		}

		ctx, cancel := context.WithTimeout(cmd.Context(), loginTimeout)
		defer cancel()
		s, err := newOAuthLoginClient().Login(ctx, installer.AppsURL(envURL))
		if err != nil {
			return fmt.Errorf("login failed: %w", err)
		}

		if s.Reused {
			display.Println("Already logged in to %s.", s.Environment)
		} else {
			display.Println("Logged in to %s.", s.Environment)
		}
		printMissingScopes(s)
		return nil
	},
}

// printMissingScopes warns when the login lacks scopes dtwiz needs. SSO grants
// only the scopes the user's permissions allow, so this names what to ask an
// admin for.
func printMissingScopes(s *oauthlogin.Session) {
	missing := oauthlogin.MissingScopes(s)
	if len(missing) == 0 {
		return
	}
	display.PrintlnColored(display.ColorWarning, "⚠ The login was not granted %s.", strings.Join(missing, ", "))
	display.PrintlnColored(display.ColorWarning, "  dtwiz can't create its token until your user has the permissions for them.")
}

var authLogoutCmd = &cobra.Command{
	Use:   "logout",
	Short: "Remove dtwiz's stored login",
	Long: `Remove the session dtwiz stored for a Dynatrace environment.

The environment comes from --environment or DT_ENVIRONMENT. Without either,
dtwiz removes its only session. dtctl's logins are not affected.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := requireOAuthLogin(); err != nil {
			return err
		}
		envURL := environmentHint()
		if envURL != "" {
			envURL = installer.AppsURL(envURL)
		}

		s, err := newOAuthLoginClient().Logout(envURL)
		if errors.Is(err, oauthlogin.ErrNoSession) {
			display.Println("Not logged in; nothing to remove.")
			return nil
		}
		if err != nil {
			return fmt.Errorf("logout failed: %w", err)
		}
		display.Println("Logged out of %s.", s.Environment)
		return nil
	},
}

func init() {
	authCmd.AddCommand(authLoginCmd)
	authCmd.AddCommand(authLogoutCmd)
	authCmd.AddCommand(authStatusCmd)
}
