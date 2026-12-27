package cli

import (
	"maps"
	"slices"

	"github.com/spf13/cobra"
)

func addPhaseFlags(cmd *cobra.Command) {
	flags := cmd.Flags()
	flags.Bool("affected", false, "Run only changed packages and their dependents")
	flags.Bool("no-cache", false, "Run without reading or writing the cache")
	flags.Bool("dry-run", false, "Show the plan without running commands")
	flags.Bool("verbose", false, "Stream complete command output")
}

// Built-in commands and their aliases take precedence over phase names.
// A conflicting phase is still available through takumi run <phase>.
func registerPhaseCommands() {
	ws, err := loadWorkspace()
	if err != nil {
		return // Built-in commands such as init must work outside a workspace.
	}

	reserved := make(map[string]bool)
	for _, cmd := range rootCmd.Commands() {
		reserved[cmd.Name()] = true
		for _, alias := range cmd.Aliases {
			reserved[alias] = true
		}
	}

	phases := make(map[string]bool)
	for _, pkg := range ws.Packages {
		for name := range pkg.Config.Phases {
			if !reserved[name] {
				phases[name] = true
			}
		}
	}
	for _, name := range slices.Sorted(maps.Keys(phases)) {
		registerPhaseCmd(name)
	}
}

func registerPhaseCmd(phase string) {
	cmd := &cobra.Command{
		Use:   phase + " [packages...] [-- arguments...]",
		Short: "Run the " + phase + " phase defined in this workspace",
		Long: "This command comes from a " + phase + " phase in takumi-pkg.yaml.\n" +
			"Without package names, it runs in every package that defines the phase.",
		RunE: func(cmd *cobra.Command, args []string) error {
			packages, arguments := splitPassthroughArgs(cmd, args)
			return runPhaseCommand(cmd, packages, phase, arguments)
		},
	}
	addPhaseFlags(cmd)
	rootCmd.AddCommand(cmd)
}
