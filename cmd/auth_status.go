package cmd

import (
	"fmt"
	"time"

	"github.com/spf13/cobra"

	"github.com/dynatrace-oss/dtwiz/pkg/display"
	"github.com/dynatrace-oss/dtwiz/pkg/oauthlogin"
)

var authStatusCmd = &cobra.Command{
	Use:   "status",
	Short: "Show the environments dtwiz is logged in to",
	Args:  cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		if err := requireOAuthLogin(); err != nil {
			return err
		}
		sessions, err := oauthlogin.List()
		if err != nil {
			return fmt.Errorf("read logins: %w", err)
		}
		if len(sessions) == 0 {
			display.Println("Not logged in. Run dtwiz auth login.")
			return nil
		}
		for i := range sessions {
			s := &sessions[i]
			display.Println("%s: logged in %s.", s.Environment, s.LoggedInAt.Local().Format(time.DateTime))
			printMissingScopes(s)
		}
		return nil
	},
}
