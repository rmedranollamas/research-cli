package cmd

import (
	"github.com/google/research-cli/internal/ui"
	"github.com/spf13/cobra"
)

var statusCmd = &cobra.Command{
	Use:   "status [interaction_id]",
	Short: "Check the status of a research task",
	Args:  cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		id := args[0]

		ctx := cmd.Context()
		a, err := newAgentFromConfig(ctx)
		if err != nil {
			return err
		}

		report, err := a.GetStatus(ctx, id)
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
	},
}

func init() {
	rootCmd.AddCommand(statusCmd)
	statusCmd.Flags().StringP("output", "o", "", "Output file to save the report")
	statusCmd.Flags().BoolP("force", "f", false, "Force overwrite output file")
}
