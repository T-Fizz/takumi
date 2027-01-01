package cli

import (
	"context"
	"fmt"
	"os"

	"github.com/spf13/cobra"
	"github.com/tfitz/takumi/src/executor"
	"github.com/tfitz/takumi/src/ui"
)

func init() {
	envCmd.AddCommand(envSetupCmd, envCleanCmd, envListCmd)
	rootCmd.AddCommand(envCmd)
}

var envCmd = &cobra.Command{
	Use:   "env",
	Short: "Manage per-package runtime environments",
}

var envSetupCmd = &cobra.Command{
	Use:   "setup [packages...]",
	Short: "Create runtime environments for packages",
	Long: `Run user-defined runtime.setup commands to create isolated environments.
If no packages are specified, sets up environments for all packages that
define a runtime section.`,
	RunE: runEnvSetup,
}

var envCleanCmd = &cobra.Command{
	Use:   "clean [packages...]",
	Short: "Tear down runtime environments",
	RunE:  runEnvClean,
}

var envListCmd = &cobra.Command{
	Use:   "list",
	Short: "Show runtime environment status for all packages",
	RunE:  runEnvList,
}

func runEnvSetup(cmd *cobra.Command, args []string) error {
	ws := requireWorkspace()

	fmt.Println()
	fmt.Println(ui.SectionHeader.Render("Setting up environments"))
	fmt.Println()

	ctx := cmd.Context()
	if ctx == nil {
		ctx = context.Background()
	}
	var setupCount int
	for name, pkg := range ws.Packages {
		if len(args) > 0 && !contains(args, name) {
			continue
		}
		if pkg.Config.Runtime == nil || len(pkg.Config.Runtime.Setup) == 0 {
			continue
		}

		env, err := executor.InspectEnvironment(ws, name)
		if err != nil {
			return err
		}
		fmt.Println(ui.StepInfo("Setting up " + ui.Bold.Render(name)))
		for _, command := range env.Commands {
			fmt.Println("    " + ui.Muted.Render("$ "+command))
		}
		if err := env.Setup(ctx, os.Stdout, os.Stderr); err != nil {
			return err
		}
		fmt.Println(ui.StepDone("Environment ready for " + ui.Bold.Render(name)))
		setupCount++
	}

	if setupCount == 0 {
		fmt.Println(ui.Muted.Render("  No packages define a runtime section"))
	}

	fmt.Println()
	return nil
}

func runEnvClean(cmd *cobra.Command, args []string) error {
	ws := requireWorkspace()

	fmt.Println()
	fmt.Println(ui.SectionHeader.Render("Cleaning environments"))
	fmt.Println()

	var cleanCount int
	for name := range ws.Packages {
		if len(args) > 0 && !contains(args, name) {
			continue
		}
		env, err := executor.InspectEnvironment(ws, name)
		if err != nil {
			return err
		}
		if !env.Exists() {
			continue
		}
		if err := env.Clean(); err != nil {
			return fmt.Errorf("cleaning %s: %w", name, err)
		}
		fmt.Println(ui.StepDone("Cleaned " + ui.Bold.Render(name)))
		cleanCount++
	}

	if cleanCount == 0 {
		fmt.Println(ui.Muted.Render("  No environments to clean"))
	}

	fmt.Println()
	return nil
}

func runEnvList(cmd *cobra.Command, args []string) error {
	ws := requireWorkspace()

	fmt.Println()
	fmt.Println(ui.SectionHeader.Render("Environment Status"))
	fmt.Println()

	var hasRuntime bool

	for name, pkg := range ws.Packages {
		if pkg.Config.Runtime == nil {
			continue
		}
		hasRuntime = true

		env, err := executor.InspectEnvironment(ws, name)
		if err != nil {
			return err
		}
		if !env.Exists() {
			fmt.Println("  " + ui.Cross(ui.Bold.Render(name)+" "+ui.Error.Render("not set up")))
		} else {
			fmt.Println("  " + ui.Check(ui.Bold.Render(name)+" "+ui.Success.Render("ready")+" "+ui.Muted.Render(env.Dir)))
		}
	}

	if !hasRuntime {
		fmt.Println(ui.Muted.Render("  No packages define a runtime section"))
	}

	fmt.Println()
	return nil
}
