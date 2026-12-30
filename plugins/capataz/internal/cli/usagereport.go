package cli

import "github.com/spf13/cobra"

func newUsageReport(env *Env) *cobra.Command {
	return &cobra.Command{
		Use: "usage-report <skill folder>",
		RunE: func(cmd *cobra.Command, args []string) error {
			return &Exit{Code: 70, Text: "not written yet"}
		},
	}
}
