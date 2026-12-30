package cli

import "github.com/spf13/cobra"

func newPreflight(env *Env) *cobra.Command {
	return &cobra.Command{
		Use: "preflight [repo]",
		RunE: func(cmd *cobra.Command, args []string) error {
			return &Exit{Code: 70, Text: "not written yet"}
		},
	}
}
