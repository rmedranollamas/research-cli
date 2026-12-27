package cmd

import (
	"fmt"
	"os"

	"github.com/google/research-cli/internal/config"
	"github.com/google/research-cli/internal/ui"
	"github.com/spf13/cobra"
)

var version = "0.5.0"

var rootCmd = &cobra.Command{
	Use:   "research",
	Short: "A specialized CLI for Gemini Deep Research and multimodal interactions",
	Long: `research-cli is a specialized, stateful CLI for Gemini Deep Research
and multimodal interactions, supporting streaming, polling, and local state management.`,
	Args: cobra.ArbitraryArgs,
	PersistentPreRun: func(cmd *cobra.Command, args []string) {
		config.Load()
	},
	RunE: func(cmd *cobra.Command, args []string) error {
		showVersion, err := cmd.Flags().GetBool("version")
		if err != nil {
			return err
		}
		if showVersion {
			fmt.Printf("research-cli %s\n", getVersionString())
			return nil
		}
		if len(args) > 0 {
			return runDefaultQuery(cmd, args[0])
		}
		return cmd.Help()
	},
}

func Execute() {
	if err := rootCmd.Execute(); err != nil {
		if _, printErr := fmt.Fprintln(os.Stderr, err); printErr != nil {
			os.Exit(1)
		}
		os.Exit(1)
	}
}

func init() {
	rootCmd.Flags().Bool("version", false, "Print the version number")
}

func runDefaultQuery(cmd *cobra.Command, query string) error {
	ctx := cmd.Context()
	a, err := newAgentFromConfig(ctx)
	if err != nil {
		return err
	}

	ui.PrintPanel("Deep Research Starting", query, config.DefaultModel)
	report, err := a.RunResearch(ctx, query, config.DefaultModel, "", nil, nil, true, "", false, false, false)
	if err != nil {
		return err
	}

	ui.PrintReport(report)
	return nil
}

func getVersionString() string {
	if version == "" {
		return "unknown"
	}
	return version
}
