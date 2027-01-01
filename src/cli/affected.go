package cli

import (
	"encoding/json"
	"fmt"

	"github.com/spf13/cobra"
	"github.com/tfitz/takumi/src/ui"
)

func init() {
	affectedCmd.Flags().String("since", "", "Git ref to compare against (e.g., main, HEAD~3)")
	affectedCmd.Flags().Bool("json", false, "Print changed file count, direct packages and downstream dependents as JSON")
	rootCmd.AddCommand(affectedCmd)
}

var affectedCmd = &cobra.Command{
	Use:   "affected",
	Short: "List packages affected by recent changes",
	Long: `Compare tracked files with a Git ref (default HEAD). Includes staged edits
and downstream dependents. Untracked files are excluded.`,
	RunE: runAffected,
}

func runAffected(cmd *cobra.Command, args []string) error {
	ws := requireWorkspace()
	since, err := cmd.Flags().GetString("since")
	if err != nil {
		return fmt.Errorf("reading --since: %w", err)
	}

	if since == "" {
		since = "HEAD"
	}

	asJSON, err := cmd.Flags().GetBool("json")
	if err != nil {
		return err
	}
	impact, err := ws.Affected(since)
	if err != nil {
		return err
	}
	if asJSON {
		return json.NewEncoder(cmd.OutOrStdout()).Encode(impact)
	}
	if impact.ChangedFiles == 0 {
		fmt.Println(ui.Check("No changes detected since " + ui.Bold.Render(since)))
		return nil
	}
	direct, downstream := impact.Direct, impact.Downstream
	if len(direct) == 0 {
		fmt.Println(ui.Check("Changed files don't belong to any tracked package"))
		return nil
	}

	fmt.Println()
	fmt.Println(ui.SectionHeader.Render("Affected Packages"))
	fmt.Println()

	fmt.Println("  " + ui.Bold.Render("Directly changed:"))
	for _, pkg := range direct {
		fmt.Println("    " + ui.Bullet(ui.Bold.Render(pkg)))
	}

	if len(downstream) > 0 {
		fmt.Println()
		fmt.Println("  " + ui.Bold.Render("Downstream dependents:"))
		for _, pkg := range downstream {
			fmt.Println("    " + ui.Bullet(ui.Accent.Render(pkg)))
		}
	}

	fmt.Println()
	fmt.Println(ui.Divider())
	fmt.Printf("%s affected (%s direct, %s downstream)\n",
		ui.FormatCount(len(direct)+len(downstream), "package", "packages"),
		ui.FormatCount(len(direct), "package", "packages"),
		ui.FormatCount(len(downstream), "package", "packages"),
	)
	fmt.Println()

	return nil
}
