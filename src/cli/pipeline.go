package cli

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"
	"time"

	"github.com/spf13/cobra"
	"github.com/tfitz/takumi/src/config"
	"github.com/tfitz/takumi/src/executor"
	"github.com/tfitz/takumi/src/ui"
	"github.com/tfitz/takumi/src/workspace"
)

func init() {
	pipelineCmd.Flags().Bool("dry-run", false, "Show the pipeline plan without executing stages")
	pipelineCmd.Flags().Bool("yes", false, "Approve stages that declare confirmation: required")
	pipelineCmd.Flags().Bool("verbose", false, "Stream complete command output")
	pipelineCmd.Flags().String("output", "text", "Output format: text or json")
	rootCmd.AddCommand(pipelineCmd)
}

var pipelineCmd = &cobra.Command{
	Use:   "pipeline <name>",
	Short: "Run a reusable pipeline defined in takumi.yaml",
	Args:  cobra.ExactArgs(1),
	RunE:  runPipeline,
}

func runPipeline(cmd *cobra.Command, args []string) error {
	ws := requireWorkspace()
	name := args[0]
	pipeline, exists := ws.Config.Workspace.Pipelines[name]
	if !exists {
		return fmt.Errorf("pipeline %q is not defined", name)
	}
	output, _ := cmd.Flags().GetString("output")
	if output != "text" && output != "json" {
		return fmt.Errorf("invalid output format %q (expected text or json)", output)
	}
	dryRun, _ := cmd.Flags().GetBool("dry-run")
	yes, _ := cmd.Flags().GetBool("yes")
	verbose, _ := cmd.Flags().GetBool("verbose")

	order, err := config.PipelineOrder(pipeline)
	if err != nil {
		return fmt.Errorf("invalid pipeline %q: %w", name, err)
	}
	if err := validatePipelineTargets(ws, name, pipeline); err != nil {
		return err
	}

	if dryRun {
		summary := plannedPipelineSummary(name, pipeline, order)
		if output == "json" {
			return printJSON(summary)
		}
		printPipelinePlan(name, summary.Stages)
		return nil
	}

	summary, runErr := executePipeline(ws, name, pipeline, order, yes, verbose, output == "json")
	if output == "json" {
		if err := printJSON(summary); err != nil {
			return err
		}
	} else {
		printPipelineSummary(summary)
	}
	return runErr
}

func validatePipelineTargets(ws *workspace.Info, pipelineName string, pipeline config.Pipeline) error {
	stageNames := make([]string, 0, len(pipeline.Stages))
	for stageName := range pipeline.Stages {
		stageNames = append(stageNames, stageName)
	}
	sort.Strings(stageNames)

	for _, stageName := range stageNames {
		stage := pipeline.Stages[stageName]
		if len(stage.Packages) == 0 {
			found := false
			for _, pkg := range ws.Packages {
				if pkg.Config.Phases[stage.Phase] != nil {
					found = true
					break
				}
			}
			if !found {
				return fmt.Errorf("pipeline %q stage %q: no package defines phase %q", pipelineName, stageName, stage.Phase)
			}
			continue
		}
		for _, packageName := range stage.Packages {
			pkg, exists := ws.Packages[packageName]
			if !exists {
				return fmt.Errorf("pipeline %q stage %q: package %q is not in the workspace", pipelineName, stageName, packageName)
			}
			if pkg.Config.Phases[stage.Phase] == nil {
				return fmt.Errorf("pipeline %q stage %q: package %q does not define phase %q", pipelineName, stageName, packageName, stage.Phase)
			}
		}
	}
	return nil
}

func plannedPipelineSummary(name string, pipeline config.Pipeline, order []string) executor.RunSummary {
	now := time.Now().UTC().Format(time.RFC3339Nano)
	summary := executor.RunSummary{
		SchemaVersion: executor.RunSummarySchemaVersion,
		Kind:          "pipeline",
		Pipeline:      name,
		StartedAt:     now,
		FinishedAt:    now,
		Status:        "planned",
	}
	for _, stageName := range order {
		stage := pipeline.Stages[stageName]
		summary.Stages = append(summary.Stages, pipelineStageSummary(stageName, stage, "planned"))
	}
	return summary
}

func executePipeline(ws *workspace.Info, name string, pipeline config.Pipeline, order []string, yes, verbose, quiet bool) (executor.RunSummary, error) {
	started := time.Now()
	summary := executor.RunSummary{
		SchemaVersion: executor.RunSummarySchemaVersion,
		RunID:         executor.NewRunID(),
		Kind:          "pipeline",
		Pipeline:      name,
		StartedAt:     started.UTC().Format(time.RFC3339Nano),
		Status:        "passed",
	}
	stageIndexes := make(map[string]int, len(order))
	for _, stageName := range order {
		stageIndexes[stageName] = len(summary.Stages)
		summary.Stages = append(summary.Stages, pipelineStageSummary(stageName, pipeline.Stages[stageName], "pending"))
	}

	var runErr error
	for _, stageName := range order {
		stage := pipeline.Stages[stageName]
		index := stageIndexes[stageName]
		stageSummary := &summary.Stages[index]

		if stage.Confirmation == "required" && !yes {
			stageSummary.Status = "blocked"
			summary.Status = "blocked"
			runErr = fmt.Errorf("pipeline %q stopped before stage %q: confirmation required (rerun with --yes after approval)", name, stageName)
			stageSummary.Error = runErr.Error()
			break
		}

		stageStarted := time.Now()
		stageSummary.StartedAt = stageStarted.UTC().Format(time.RFC3339Nano)
		if !quiet {
			fmt.Println()
			fmt.Println(ui.SectionHeader.Render(fmt.Sprintf("Pipeline %s: %s", name, stageName)))
			fmt.Println()
		}
		cacheEnabled := stageSummary.Cache
		results, err := executor.Run(ws, executor.RunOptions{
			Phase:       stage.Phase,
			Packages:    stage.Packages,
			Arguments:   stage.Arguments,
			RunID:       summary.RunID,
			Stage:       stageName,
			Parallel:    ws.Config.Workspace.Settings.Parallel,
			NoCache:     !cacheEnabled,
			Quiet:       quiet,
			Verbose:     verbose,
			SkipSummary: true,
		})
		stageSummary.FinishedAt = time.Now().UTC().Format(time.RFC3339Nano)
		stageSummary.Results = executor.SummarizeResults(results)
		if len(results) > 0 {
			var executed []executor.Result
			allCached := true
			for _, result := range results {
				if !result.CacheHit {
					allCached = false
					executed = append(executed, result)
				}
			}
			if len(executed) > 0 {
				_ = executor.RecordMetrics(ws.Root, executed)
			}
			if allCached {
				stageSummary.Status = "cached"
			} else {
				stageSummary.Status = "passed"
			}
		}
		if err != nil {
			stageSummary.Status = "failed"
			stageSummary.Error = err.Error()
			summary.Status = "failed"
			runErr = err
			break
		}
	}

	summary.FinishedAt = time.Now().UTC().Format(time.RFC3339Nano)
	if runErr != nil {
		summary.Error = runErr.Error()
	}
	if err := executor.WriteRunSummary(ws.Root, summary); err != nil {
		if runErr != nil {
			return summary, fmt.Errorf("%w; writing pipeline summary: %v", runErr, err)
		}
		return summary, fmt.Errorf("writing pipeline summary: %w", err)
	}
	return summary, runErr
}

func pipelineStageSummary(name string, stage config.PipelineStage, status string) executor.StageSummary {
	cacheEnabled := stage.Confirmation != "required"
	if stage.Cache != nil {
		cacheEnabled = *stage.Cache
	}
	return executor.StageSummary{
		Name:         name,
		Phase:        stage.Phase,
		Packages:     stage.Packages,
		Arguments:    stage.Arguments,
		Needs:        stage.Needs,
		Confirmation: stage.Confirmation,
		Cache:        cacheEnabled,
		Status:       status,
	}
}

func printPipelinePlan(name string, stages []executor.StageSummary) {
	fmt.Println()
	fmt.Println(ui.SectionHeader.Render("Pipeline plan: " + name))
	fmt.Println()
	for index, stage := range stages {
		details := []string{"phase " + stage.Phase}
		if len(stage.Packages) > 0 {
			details = append(details, "packages "+strings.Join(stage.Packages, ","))
		} else {
			details = append(details, "all matching packages")
		}
		if len(stage.Needs) > 0 {
			details = append(details, "needs "+strings.Join(stage.Needs, ","))
		}
		if stage.Confirmation == "required" {
			details = append(details, "confirmation required")
		}
		if !stage.Cache {
			details = append(details, "cache disabled")
		}
		fmt.Printf("  %d. %s — %s\n", index+1, ui.Bold.Render(stage.Name), strings.Join(details, "; "))
	}
	fmt.Println()
}

func printPipelineSummary(summary executor.RunSummary) {
	fmt.Println()
	fmt.Println(ui.Divider())
	fmt.Println(ui.Muted.Render("Run " + summary.RunID))
	for _, stage := range summary.Stages {
		switch stage.Status {
		case "passed":
			fmt.Println(ui.StepDone(stage.Name))
		case "cached":
			fmt.Println(ui.Check(stage.Name + " " + ui.Muted.Render("cached")))
		case "failed":
			fmt.Println(ui.Cross(stage.Name))
		case "blocked":
			fmt.Println(ui.Warn(stage.Name + " — confirmation required"))
		default:
			fmt.Println(ui.Muted.Render(stage.Name + " — not run"))
		}
		for _, result := range stage.Results {
			if result.Status == "failed" {
				fmt.Printf("    %s exit %d", result.Package, result.ExitCode)
				if result.LogFile != "" {
					fmt.Printf(" — %s", result.LogFile)
				}
				fmt.Println()
				if result.Diagnostic != "" {
					fmt.Println("    " + result.Diagnostic)
				}
			}
		}
	}
	fmt.Printf("Pipeline %s: %s\n\n", summary.Pipeline, summary.Status)
}

func printJSON(value any) error {
	data, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	fmt.Println(string(data))
	return nil
}

// sortedPipelineNames keeps pipeline listings stable across runs.
func sortedPipelineNames(pipelines map[string]config.Pipeline) []string {
	names := make([]string, 0, len(pipelines))
	for name := range pipelines {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}
