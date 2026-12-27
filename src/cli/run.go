package cli

import (
	"fmt"

	"github.com/spf13/cobra"
)

func init() {
	runCmd.Flags().Bool("affected", false, "Only run for packages affected by changes")
	runCmd.Flags().Bool("no-cache", false, "Skip cache and force execution")
	runCmd.Flags().Bool("dry-run", false, "Show execution plan without running anything")
	runCmd.Flags().Bool("verbose", false, "Stream complete command output")
	rootCmd.AddCommand(runCmd)
}

var runCmd = &cobra.Command{
	Use:   "run <phase> [packages...] [-- arguments...]",
	Short: "Run any named phase (alias — you can also use 'takumi <phase>' directly)",
	Long: `Run an arbitrary phase (e.g., lint, deploy) for one or more packages.
If no packages are specified, runs the phase for all packages that define it.

Note: phases defined in your workspace are also available as top-level commands.
For example, 'takumi deploy' is equivalent to 'takumi run deploy'.`,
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
