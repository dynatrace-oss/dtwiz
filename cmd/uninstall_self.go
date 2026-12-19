package cmd

import (
	"github.com/spf13/cobra"

	"github.com/dynatrace-oss/dtwiz/pkg/installer"
)

var uninstallSelfCmd = &cobra.Command{
	Use:   "self",
	Short: "Remove the dtwiz binary and its PATH entry",
	Long: `Remove the dtwiz binary and the PATH entry added by the install script.

On Linux/macOS the binary is deleted and the shell profile is updated.
On Windows, ready-to-paste PowerShell commands are printed instead.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		return installer.UninstallSelf()
	},
}

func init() {
	uninstallCmd.AddCommand(uninstallSelfCmd)
}
