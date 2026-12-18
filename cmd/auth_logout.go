package cmd

import (
	"errors"
	"fmt"

	"github.com/spf13/cobra"

	"github.com/dynatrace-oss/dtwiz/pkg/display"
	"github.com/dynatrace-oss/dtwiz/pkg/installer"
	"github.com/dynatrace-oss/dtwiz/pkg/oauth"
)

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
		if errors.Is(err, oauth.ErrNoSession) {
			display.Println("Not logged in; nothing to remove.")
			return nil
		}
		if err != nil {
			return fmt.Errorf("logout failed: %w", err)
		}
		display.Println("Logged out of %s.", s.Environment)
		if s.ServiceUser != "" {
			display.Println("Configs dtwiz wrote keep working. To revoke their token, delete the platform tokens of service user %s in Identity & access management, then the service user.", serviceUserLabel(s.ServiceUserName, s.ServiceUser))
		}
		return nil
	},
}
