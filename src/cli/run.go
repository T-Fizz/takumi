package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

func init() {
	addPhaseFlags(runCmd)
	rootCmd.AddCommand(runCmd)
}

var runCmd = &cobra.Command{
	Use:   "run <phase> [packages...] [-- arguments...]",
	Short: "Run a named phase",
	Long: `Run a phase in the selected packages or in every package that defines it.
For example, takumi run lint runs the lint phase. You can also use takumi lint
unless a built-in command already uses that name.`,
	Args: cobra.MinimumNArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		beforeDash, arguments := splitPassthroughArgs(cmd, args)
		if len(beforeDash) == 0 {
			return fmt.Errorf("phase is required before --")
		}
		phase := beforeDash[0]
		packages := beforeDash[1:]
		return runPhaseCommand(cmd, packages, phase, arguments)
	},
}
