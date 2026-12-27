package cli

import (
	"github.com/spf13/cobra"
)

func init() {
	addPhaseFlags(testCmd)
	rootCmd.AddCommand(testCmd)
}

var testCmd = &cobra.Command{
	Use:   "test [packages...] [-- arguments...]",
	Short: "Test packages in dependency order",
	Long: `Run tests for packages in dependency order. If no packages are specified,
tests all packages in the workspace. Use --affected to test only changed
packages and their downstream dependents.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		packages, arguments := splitPassthroughArgs(cmd, args)
		return runPhaseCommand(cmd, packages, "test", arguments)
	},
}
