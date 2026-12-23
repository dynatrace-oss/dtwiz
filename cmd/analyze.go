package cmd

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/dynatrace-oss/dtwiz/pkg/analyzer"
	"github.com/dynatrace-oss/dtwiz/pkg/installer"
	"github.com/dynatrace-oss/dtwiz/pkg/installer/azure"
	"github.com/dynatrace-oss/dtwiz/pkg/installer/gcp"
	"github.com/dynatrace-oss/dtwiz/pkg/logger"
)

var analyzeJSON bool

var analyzeCmd = &cobra.Command{
	Use:   "analyze",
	Short: "Analyze the current system for observability configuration",
	Long: `Detect platform, container runtime, orchestration, existing agents, cloud providers, and running services.

Use "dtwiz analyze projects" to list the application projects that can be instrumented with OpenTelemetry.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		info, err := analyzeSystem()
		if err != nil {
			err = fmt.Errorf("analysis failed: %w", err)
			fireCompletedEvent(cmd, err)
			return err
		}

		if analyzeJSON {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			err = enc.Encode(info)
			fireCompletedEvent(cmd, err)
			return err
		}

		fmt.Println(info.Summary())
		fireCompletedEvent(cmd, nil)
		return nil
	},
}

func init() {
	analyzeCmd.PersistentFlags().BoolVar(&analyzeJSON, "json", false, "output as JSON")
}

// analyzeSystem runs AnalyzeSystem and enriches the result with cloud connection
// status. All cmd callers should use this instead of calling AnalyzeSystem directly.
func analyzeSystem() (*analyzer.SystemInfo, error) {
	info, err := analyzer.AnalyzeSystem()
	if err != nil {
		return nil, err
	}
	checkCloudConnections(info)
	return info, nil
}

// checkCloudConnections records whether the Azure and GCP environments found on
// this machine are already connected to Dynatrace. It reads credentials the way
// dtwiz status does and never creates dtwiz's platform token, because analyze,
// recommend, setup and status call it only to look. Without a token it skips
// the checks.
func checkCloudConnections(info *analyzer.SystemInfo) {
	if !info.AzureDetected() && !info.GCPDetected() {
		return
	}
	envURL, platformTok, _ := statusCredential()
	if envURL == "" || platformTok == "" {
		return
	}
	var checks []func() error
	if info.AzureDetected() {
		checks = append(checks, func() error {
			exists, err := azure.ConnectionExists(envURL, platformTok)
			info.AzureConfigured = exists
			return err
		})
	}
	if info.GCPDetected() {
		checks = append(checks, func() error {
			exists, err := gcp.ConnectionExists(envURL, platformTok)
			info.GCPConfigured = exists
			return err
		})
	}
	if err := installer.RunConcurrently(checks...); err != nil {
		logger.Debug("connection existence check failed, assuming not configured", "err", err)
	}
}
