package cli

import (
	"github.com/spf13/cobra"
)

func newRootCmd() *cobra.Command {
	cmd := &cobra.Command{
		Use:           "cog",
		Short:         "CLI for experimenting with LLMs",
		SilenceUsage:  true,
		SilenceErrors: true,
	}

	return cmd
}
