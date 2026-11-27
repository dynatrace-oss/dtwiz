package cmd

import (
	"github.com/spf13/cobra"

	"github.com/dynatrace-oss/dtwiz/pkg/featureflags"
	"github.com/dynatrace-oss/dtwiz/pkg/installer"
	"github.com/dynatrace-oss/dtwiz/pkg/logger"
)

var installDryRun bool
var installAutoConfirm bool

var installCmd = &cobra.Command{
	Use:   "install <method>",
	Short: "Install a Dynatrace ingestion method",
	Args:  cobra.MinimumNArgs(1),
	PersistentPreRun: func(cmd *cobra.Command, args []string) {
		// installCmd.PersistentPreRun overrides root's, so reproduce its behaviour here.
		cmd.Root().SilenceUsage = true
		logger.Init(debugFlag, verbosityFlag)
		logger.Verbose("logging: verbose")
		logger.Debug("logging: debug")
		featureflags.ApplyCLIOverrides(cmd.Flags())
		installer.AutoConfirm = installAutoConfirm
		fireInvokedEvent(cmd)
	},
}

func init() {
	installCmd.PersistentFlags().BoolVar(&installDryRun, "dry-run", false, "show what would be done without executing")
	installCmd.PersistentFlags().BoolVarP(&installAutoConfirm, "yes", "y", false, "skip confirmation prompts")

	// PersistentPreRun doesn't run for --help, so resolve the experimental flag here
	// to conditionally show the docker subcommand in help output.
	defaultInstallHelp := installCmd.HelpFunc()
	installCmd.SetHelpFunc(func(cmd *cobra.Command, args []string) {
		featureflags.ApplyCLIOverrides(cmd.Flags())
		installDockerCmd.Hidden = !featureflags.IsEnabled(featureflags.Experimental)
		installOneAgentCmd.Flags().Lookup("host-property").Hidden = !featureflags.IsEnabled(featureflags.OneAgentHostProperties)
		installOtelCmd.Flags().Lookup("runtime").Usage = runtimeFlagUsage(installOtelRuntimeUsage)
		defaultInstallHelp(cmd, args)
	})
}
