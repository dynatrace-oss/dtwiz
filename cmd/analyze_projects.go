package cmd

import (
	"io"

	"github.com/spf13/cobra"

	"github.com/dynatrace-oss/dtwiz/pkg/installer/otel"
	"github.com/dynatrace-oss/dtwiz/pkg/installer/otel/analyzeprojects"
)

var (
	analyzeProjectsDir     string
	analyzeProjectsRuntime string
)

// detectProjectsFn is overridable in tests.
var detectProjectsFn = otel.DetectProjects

var analyzeProjectsCmd = &cobra.Command{
	Use:   "projects",
	Short: "List application projects that can be instrumented with OpenTelemetry",
	Long: `List the application projects below a directory that "dtwiz install otel" can instrument.

Read-only and non-interactive: needs no credentials and never prompts. Scans the
working directory, or the directory given by --dir, and nothing else. Each project
can be installed with:

  dtwiz install otel --project <path> --runtime <runtime>`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		// Input errors are reported on their own, without the usage text.
		cmd.Root().SilenceUsage = true
		err := runAnalyzeProjects(cmd.OutOrStdout())
		fireCompletedEvent(cmd, err)
		return err
	},
}

func runAnalyzeProjects(w io.Writer) error {
	runtimes, err := otel.ParseRuntimeFilter(analyzeProjectsRuntime)
	if err != nil {
		return err
	}
	inventory, err := detectProjectsFn(otel.ProjectQuery{Dir: analyzeProjectsDir, Runtimes: runtimes})
	if err != nil {
		return err
	}
	if analyzeJSON {
		return analyzeprojects.RenderJSON(w, inventory)
	}
	return analyzeprojects.RenderText(w, inventory)
}

// runtimeFlagUsage appends the valid runtime identifiers to a --runtime usage text.
func runtimeFlagUsage(prefix string) string {
	return prefix + ": " + otel.FormatRuntimeIDs(otel.ActiveRuntimeIDs())
}

func init() {
	analyzeProjectsCmd.Flags().StringVar(&analyzeProjectsDir, "dir", "", "directory to scan (default: working directory)")
	analyzeProjectsCmd.Flags().StringVar(&analyzeProjectsRuntime, "runtime", "", runtimeFlagUsage("comma-separated runtimes to list"))
	analyzeCmd.AddCommand(analyzeProjectsCmd)
}
