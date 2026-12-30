package cmd

import (
	"github.com/spf13/cobra"

	"github.com/dynatrace-oss/dtwiz/pkg/featureflags"
	"github.com/dynatrace-oss/dtwiz/pkg/installer"
	"github.com/dynatrace-oss/dtwiz/pkg/logger"
)

var updateDryRun bool
var updateAutoConfirm bool

var updateCmd = &cobra.Command{
	Use:   "update <method>",
	Short: "Update an existing ingestion method configuration",
	Args:  cobra.MinimumNArgs(1),
	PersistentPreRun: func(cmd *cobra.Command, args []string) {
		// updateCmd.PersistentPreRun overrides root's, so reproduce its behaviour here.
		cmd.Root().SilenceUsage = true
		logger.Init(debugFlag, verbosityFlag)
		logger.Verbose("logging: verbose")
		logger.Debug("logging: debug")
		featureflags.ApplyCLIOverrides(cmd.Flags())
		installer.AutoConfirm = updateAutoConfirm
		fireInvokedEvent(cmd)
	},
}

func init() {
	updateCmd.PersistentFlags().BoolVar(&updateDryRun, "dry-run", false, "show what would be done without executing")
	updateCmd.PersistentFlags().BoolVarP(&updateAutoConfirm, "yes", "y", false, "skip confirmation prompts")

	// PersistentPreRun doesn't run for --help, so resolve the experimental flag here
	// to conditionally show the otel subcommand in help output.
	defaultUpdateHelp := updateCmd.HelpFunc()
	updateCmd.SetHelpFunc(func(cmd *cobra.Command, args []string) {
		featureflags.ApplyCLIOverrides(cmd.Flags())
		updateOtelCmd.Hidden = !featureflags.IsEnabled(featureflags.Experimental)
		defaultUpdateHelp(cmd, args)
	})
}
