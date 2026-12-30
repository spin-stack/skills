package cli

import "github.com/spf13/cobra"

func newHeavy(env *Env) *cobra.Command {
	return &cobra.Command{
		Use: "heavy <command>...",
		RunE: func(cmd *cobra.Command, args []string) error {
			return &Exit{Code: 70, Text: "not written yet"}
		},
	}
}
