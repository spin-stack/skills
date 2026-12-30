package cli

import "github.com/spf13/cobra"

func newWaitFor(env *Env) *cobra.Command {
	return &cobra.Command{
		Use: "wait-for <command>...",
		RunE: func(cmd *cobra.Command, args []string) error {
			return &Exit{Code: 70, Text: "not written yet"}
		},
	}
}
