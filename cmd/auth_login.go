package cmd

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/dynatrace-oss/dtwiz/pkg/display"
	"github.com/dynatrace-oss/dtwiz/pkg/installer"
	"github.com/dynatrace-oss/dtwiz/pkg/oauth"
)

// loginTimeout bounds the browser login, matching dtctl auth login's default.
const loginTimeout = 5 * time.Minute

var authLoginCmd = &cobra.Command{
	Use:   "login",
	Short: "Log in to a Dynatrace environment through the browser",
	Long: `Log in to a Dynatrace environment through the browser.

The environment comes from --environment or DT_ENVIRONMENT. Without either,
dtwiz uses the environment of dtctl's current context, if dtctl is set up.

dtwiz keeps the session in its own config, with the refresh token in the OS
keyring (or in a file with DTWIZ_TOKEN_STORAGE=file). Running login again
reuses a valid session without opening the browser.

After login, dtwiz creates a service user with the DtWiz Ingestion User
policy and a platform token for it, as the QuickStart app does, and stores
the token next to the session. Your user needs the iam:service-users:create,
iam:service-users:use and iam:bindings:write permissions.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := requireOAuthLogin(); err != nil {
			return err
		}
		envURL := environmentHint()
		if envURL == "" {
			envURL = oauth.DtctlEnvironment()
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
		client := newOAuthLoginClient()
		s, err := client.Login(ctx, installer.AppsURL(envURL))
		if err != nil {
			return fmt.Errorf("login failed: %w", err)
		}

		if s.Reused {
			display.Println("Already logged in to %s.", s.Environment)
		} else {
			display.Println("Logged in to %s.", s.Environment)
		}
		printMissingScopes(s)
		return provisionToken(ctx, client, s.Environment)
	},
}

// provisionToken makes sure dtwiz has its platform token for environment,
// creating the service user and token on first login.
func provisionToken(ctx context.Context, client *oauth.Client, environment string) error {
	t, err := client.PlatformToken(ctx, environment)
	if errors.Is(err, oauth.ErrProvisioningNotAllowed) {
		display.PrintlnColored(display.ColorWarning, "⚠ dtwiz can't create its platform token: your user needs the %s permissions.",
			strings.Join(oauth.ProvisioningPermissions, ", "))
		display.PrintlnColored(display.ColorWarning, "  Ask an admin for them, or create a token in the QuickStart app and pass it with --platform-token or DT_PLATFORM_TOKEN.")
		return err
	}
	if err != nil {
		return fmt.Errorf("create dtwiz's platform token: %w", err)
	}
	if t.Created {
		display.Println("Created dtwiz's platform token for service user %s.", t.ServiceUser)
	}
	return nil
}

// printMissingScopes warns when the login lacks scopes dtwiz needs. SSO grants
// only the scopes the user's permissions allow, so this names what to ask an
// admin for.
func printMissingScopes(s *oauth.Session) {
	missing := oauth.MissingScopes(s)
	if len(missing) == 0 {
		return
	}
	display.PrintlnColored(display.ColorWarning, "⚠ The login was not granted %s.", strings.Join(missing, ", "))
	display.PrintlnColored(display.ColorWarning, "  dtwiz can't create its token until your user has the permissions for them.")
}
