package cmd

import (
	"fmt"

	"github.com/google/research-cli/internal/config"
	"github.com/google/research-cli/internal/ui"
	"github.com/spf13/cobra"
)

var runCmd = &cobra.Command{
	Use:   "run [query]",
	Short: "Run a deep research task",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		return runResearchCommand(cmd, args[0])
	},
}

func runResearchCommand(cmd *cobra.Command, query string) error {
	filePaths, err := cmd.Flags().GetStringSlice("file")
	if err != nil {
		return err
	}
	urls, err := cmd.Flags().GetStringSlice("url")
	if err != nil {
		return err
	}
	model, err := cmd.Flags().GetString("model")
	if err != nil {
		return err
	}
	if !cmd.Flags().Changed("model") {
		model = config.DefaultModel
	}
	parent, err := cmd.Flags().GetString("parent")
	if err != nil {
		return err
	}
	thinkingLevel, err := cmd.Flags().GetString("thinking")
	if err != nil {
		return err
	}
	if thinkingLevel == "" {
		thinkingLevel, err = cmd.Flags().GetString("thinking-level")
		if err != nil {
			return err
		}
	}
	collaborativePlanning, err := cmd.Flags().GetBool("plan")
	if err != nil {
		return err
	}
	noSearch, err := cmd.Flags().GetBool("no-search")
	if err != nil {
		return err
	}
	visualization, err := cmd.Flags().GetBool("visualization")
	if err != nil {
		return err
	}
	visAlias, err := cmd.Flags().GetBool("vis")
	if err != nil {
		return err
	}
	visualization = visualization || visAlias
	verbose, err := cmd.Flags().GetBool("verbose")
	if err != nil {
		return err
	}

	ctx := cmd.Context()
	a, err := newAgentFromConfig(ctx)
	if err != nil {
		return err
	}

	var fileURIs []string
	if len(filePaths) > 0 {
		fileURIs, err = a.UploadFiles(ctx, filePaths)
		if err != nil {
			return err
		}
	}

	ui.PrintPanel("Deep Research Starting", query, model)

	report, err := a.RunResearch(ctx, query, model, parent, urls, fileURIs, !noSearch, thinkingLevel, collaborativePlanning, visualization, verbose)
	if err != nil {
		return err
	}

	ui.PrintReport(report)

	output, err := cmd.Flags().GetString("output")
	if err != nil {
		return err
	}
	force, err := cmd.Flags().GetBool("force")
	if err != nil {
		return err
	}
	return saveReportIfRequested(report, output, force)
}

func init() {
	rootCmd.AddCommand(runCmd)
	runCmd.Flags().StringSlice("file", []string{}, "Local file context (PDF, TXT, Image)")
	runCmd.Flags().StringSliceP("url", "u", []string{}, "URL context")
	runCmd.Flags().StringP("model", "m", config.DefaultModelFallback, "Model ID")
	runCmd.Flags().String("parent", "", "Previous interaction ID")
	runCmd.Flags().String("thinking", "", "Thinking level (minimal, low, medium, high)")
	runCmd.Flags().String("thinking-level", "", "Thinking level")
	runCmd.Flags().Bool("plan", false, "Enable collaborative planning")
	runCmd.Flags().Bool("no-search", false, "Disable Google Search grounding")
	runCmd.Flags().Bool("visualization", false, "Enable automatic visualizations")
	runCmd.Flags().Bool("vis", false, "Enable automatic visualizations")
	runCmd.Flags().BoolP("verbose", "v", false, "Show detailed reasoning thoughts")
	runCmd.Flags().StringP("output", "o", "", "Output file to save the report")
	runCmd.Flags().BoolP("force", "f", false, "Force overwrite output file")
	if err := runCmd.Flags().MarkHidden("thinking-level"); err != nil {
		panic(fmt.Sprintf("failed to mark thinking-level flag hidden: %v", err))
	}
}
