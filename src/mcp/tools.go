package mcp

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"time"

	gomcp "github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/tfitz/takumi/src/config"
	"github.com/tfitz/takumi/src/executor"
	"github.com/tfitz/takumi/src/graph"
	"github.com/tfitz/takumi/src/workspace"
)

func builtinTools() []server.ServerTool {
	return []server.ServerTool{
		{Tool: statusTool, Handler: handleStatus},
		{Tool: buildTool, Handler: handleBuild},
		{Tool: testTool, Handler: handleTest},
		{Tool: affectedTool, Handler: handleAffected},
		{Tool: validateTool, Handler: handleValidate},
		{Tool: graphTool, Handler: handleGraph},
	}
}

func localInspection(tool *gomcp.Tool) {
	tool.Annotations = gomcp.ToolAnnotation{
		ReadOnlyHint:    new(true),
		DestructiveHint: new(false),
		IdempotentHint:  new(true),
		OpenWorldHint:   new(false),
	}
}

var statusTool = gomcp.NewTool("takumi_status", localInspection,
	gomcp.WithDescription("Inspect the current workspace before choosing packages or phases. Lists packages, pipelines, source directories and recent runs without executing commands or changing files."),
)

var buildTool = gomcp.NewTool("takumi_build",
	gomcp.WithSchemaAdditionalProperties(false),
	gomcp.WithDescription("Run the repository's build commands in dependency order. Commands can modify files. Returns package results and log paths for failures. Use takumi_affected to preview the scope of an affected build."),
	gomcp.WithString("packages", gomcp.Description("Comma-separated string of package names to build. Omit to build all packages.")),
	gomcp.WithBoolean("affected", gomcp.Description("Build changed packages and their dependents since HEAD. Overrides packages.")),
	gomcp.WithBoolean("no_cache", gomcp.Description("Skip cache and force rebuild.")),
)

var testTool = gomcp.NewTool("takumi_test",
	gomcp.WithSchemaAdditionalProperties(false),
	gomcp.WithDescription("Run the repository's test commands in dependency order to verify changes. Commands can modify files. Returns package results and log paths for failures. Use takumi_validate for configuration checks alone."),
	gomcp.WithString("packages", gomcp.Description("Comma-separated string of package names to test. Omit to test all packages.")),
	gomcp.WithBoolean("affected", gomcp.Description("Test changed packages and their dependents since HEAD. Overrides packages.")),
	gomcp.WithBoolean("no_cache", gomcp.Description("Skip cache and force re-run.")),
)

var affectedTool = gomcp.NewTool("takumi_affected", localInspection,
	gomcp.WithDescription("Preview which packages to build or test. Reads the local Git diff and lists directly changed packages and their transitive dependents without modifying files or running phases."),
	gomcp.WithString("since", gomcp.Description("Git ref to compare against the working tree. Defaults to HEAD.")),
)

var validateTool = gomcp.NewTool("takumi_validate", localInspection,
	gomcp.WithDescription("Check configuration before building or testing. Reports manifest errors, missing dependencies, version set issues and cycles without changing files or running phases."),
)

var graphTool = gomcp.NewTool("takumi_graph", localInspection,
	gomcp.WithDescription("Inspect build order without running phases or changing files. Groups workspace packages by dependency level, starting with packages that have no dependencies. Use takumi_affected to focus on Git changes."),
)

func handleStatus(ctx context.Context, request gomcp.CallToolRequest) (*gomcp.CallToolResult, error) {
	ws, err := loadWorkspace()
	if err != nil {
		// Status also helps clients discover how to initialize a workspace.
		// This helps agents that have Takumi registered globally discover and init.
		return gomcp.NewToolResultText(
			"Takumi is available but this directory is not a Takumi workspace.\n\n" +
				"To set up Takumi here, run: takumi init\n" +
				"This will create takumi.yaml, a package config, and AI agent integration.\n\n" +
				"Takumi manages builds, tests, and custom phases (deploy, lint, dev) across\n" +
				"multi-package workspaces with dependency-aware execution and caching.\n\n" +
				"After init, use takumi_status to see the workspace dashboard.",
		), nil
	}

	var b strings.Builder
	fmt.Fprintf(&b, "Workspace: %s\n", ws.Config.Workspace.Name)
	fmt.Fprintf(&b, "Root: %s\n\n", ws.Root)

	names := sortedPackageNames(ws)
	fmt.Fprintf(&b, "Packages (%d):\n", len(names))
	for _, name := range names {
		pkg := ws.Packages[name]
		var parts []string
		if nd := len(pkg.Config.Dependencies); nd > 0 {
			parts = append(parts, fmt.Sprintf("%d deps", nd))
		}
		if np := len(pkg.Config.Phases); np > 0 {
			parts = append(parts, fmt.Sprintf("%d phases", np))
		}
		if pkg.Config.Runtime != nil {
			parts = append(parts, "runtime")
		}
		detail := ""
		if len(parts) > 0 {
			detail = ": " + strings.Join(parts, ", ")
		}
		fmt.Fprintf(&b, "  %s v%s%s\n", name, pkg.Config.Package.Version, detail)
	}
	if len(ws.Config.Workspace.Pipelines) > 0 {
		var pipelineNames []string
		for name := range ws.Config.Workspace.Pipelines {
			pipelineNames = append(pipelineNames, name)
		}
		sort.Strings(pipelineNames)
		fmt.Fprintf(&b, "\nPipelines (%d):\n", len(pipelineNames))
		for _, name := range pipelineNames {
			fmt.Fprintf(&b, "  %s: %d stages\n", name, len(ws.Config.Workspace.Pipelines[name].Stages))
		}
	}

	if len(ws.Config.Workspace.Sources) > 0 {
		fmt.Fprintf(&b, "\nSources (%d):\n", len(ws.Config.Workspace.Sources))
		for name, src := range ws.Config.Workspace.Sources {
			srcPath := src.Path
			if srcPath == "" {
				srcPath = name
			}
			full := filepath.Join(ws.Root, srcPath)
			if _, serr := os.Stat(full); serr == nil {
				fmt.Fprintf(&b, "  ✓ %s: %s\n", name, srcPath)
			} else {
				fmt.Fprintf(&b, "  ✗ %s: missing\n", name)
			}
		}
	}

	metricsPath := filepath.Join(ws.Root, workspace.MarkerDir, "metrics.json")
	if data, rerr := os.ReadFile(metricsPath); rerr == nil {
		var metrics executor.MetricsFile
		if json.Unmarshal(data, &metrics) == nil && len(metrics.Runs) > 0 {
			fmt.Fprintf(&b, "\nRecent Builds:\n")
			start := 0
			if len(metrics.Runs) > 5 {
				start = len(metrics.Runs) - 5
			}
			for _, run := range metrics.Runs[start:] {
				status := "✓"
				if run.ExitCode != 0 {
					status = "✗"
				}
				fmt.Fprintf(&b, "  %s %s %s %dms\n", status, run.Package, run.Phase, run.DurationMs)
			}
		}
	}

	if ws.Config.Workspace.AI.Agent != "" {
		fmt.Fprintf(&b, "\nAI Agent: %s\n", ws.Config.Workspace.AI.Agent)
	}

	return gomcp.NewToolResultText(b.String()), nil
}

func handleBuild(ctx context.Context, request gomcp.CallToolRequest) (*gomcp.CallToolResult, error) {
	return handlePhase(ctx, request, "build")
}

func handleTest(ctx context.Context, request gomcp.CallToolRequest) (*gomcp.CallToolResult, error) {
	return handlePhase(ctx, request, "test")
}

type phaseArguments struct {
	packages []string
	affected bool
	noCache  bool
}

// An omitted package list runs the entire workspace. Never fall back to
// that scope when a caller supplied an invalid filter.
func parsePhaseArguments(request gomcp.CallToolRequest, ws *workspace.Info) (phaseArguments, error) {
	var args phaseArguments
	raw := request.GetRawArguments()
	fields, ok := raw.(map[string]any)
	if raw != nil && !ok {
		return args, fmt.Errorf("expected an arguments object")
	}
	for key, value := range fields {
		switch key {
		case "packages":
			names, ok := value.(string)
			if !ok {
				return args, fmt.Errorf("packages must be a comma-separated string")
			}
			for name := range strings.SplitSeq(names, ",") {
				name = strings.TrimSpace(name)
				if name == "" {
					return args, fmt.Errorf("packages must contain non-empty names")
				}
				args.packages = append(args.packages, name)
			}
		case "affected":
			args.affected, ok = value.(bool)
			if !ok {
				return args, fmt.Errorf("affected must be a boolean")
			}
		case "no_cache":
			args.noCache, ok = value.(bool)
			if !ok {
				return args, fmt.Errorf("no_cache must be a boolean")
			}
		default:
			return args, fmt.Errorf("unknown argument %q", key)
		}
	}
	if !args.affected {
		for _, name := range args.packages {
			if ws.Packages[name] == nil {
				return args, fmt.Errorf("unknown package %q", name)
			}
		}
	}
	return args, nil
}

func handlePhase(_ context.Context, request gomcp.CallToolRequest, phase string) (*gomcp.CallToolResult, error) {
	ws, err := loadWorkspace()
	if err != nil {
		return gomcp.NewToolResultError(err.Error()), nil
	}

	args, err := parsePhaseArguments(request, ws)
	if err != nil {
		return gomcp.NewToolResultError(err.Error()), nil
	}

	packages := args.packages
	if args.affected {
		changedFiles, gerr := workspace.ChangedFiles(ws.Root, "HEAD")
		if gerr != nil {
			return gomcp.NewToolResultError("failed to determine affected packages: " + gerr.Error()), nil
		}
		affected := workspace.MapFilesToPackages(ws, changedFiles)
		g := newGraph(ws)
		allAffected := make(map[string]bool)
		for pkg := range affected {
			allAffected[pkg] = true
			for _, dep := range g.TransitiveDependents(pkg) {
				allAffected[dep] = true
			}
		}
		packages = nil
		for pkg := range allAffected {
			packages = append(packages, pkg)
		}
		if len(packages) == 0 {
			return gomcp.NewToolResultText("No affected packages to " + phase + "."), nil
		}
	}

	results, execErr := executor.Run(ws, executor.RunOptions{
		Phase:    phase,
		Packages: packages,
		Parallel: ws.Config.Workspace.Settings.Parallel,
		NoCache:  args.noCache,
		Quiet:    true,
	})

	// If the executor failed before producing any results (e.g. cycle detection),
	// return the error directly so the agent sees the root cause.
	if execErr != nil && len(results) == 0 {
		return gomcp.NewToolResultError(execErr.Error()), nil
	}

	var b strings.Builder
	var passed, failed, cached int
	var failedLogs []string
	if len(results) > 0 && results[0].RunID != "" {
		fmt.Fprintf(&b, "Run: %s\n\n", results[0].RunID)
	}

	for _, r := range results {
		if r.CacheHit {
			cached++
		} else if r.Error != nil || r.ExitCode != 0 {
			failed++
			if r.LogFile != "" {
				failedLogs = append(failedLogs, r.LogFile)
			}
		} else {
			passed++
		}
	}

	label := capitalize(phase)
	if failed > 0 {
		fmt.Fprintf(&b, "%s failed: %d passed, %d failed", label, passed, failed)
	} else {
		fmt.Fprintf(&b, "%s completed: %d passed", label, passed)
	}
	if cached > 0 {
		fmt.Fprintf(&b, ", %d cached", cached)
	}
	fmt.Fprintln(&b)
	fmt.Fprintln(&b)

	fmt.Fprintln(&b, "Results:")
	for _, r := range results {
		if r.CacheHit {
			fmt.Fprintf(&b, "  ✓ %s: cached\n", r.Package)
		} else if r.Error != nil || r.ExitCode != 0 {
			fmt.Fprintf(&b, "  ✗ %s: exit code %d (log: %s)\n", r.Package, r.ExitCode, r.LogFile)
			if r.OutputExcerpt != "" {
				fmt.Fprintf(&b, "    Recent output: %s\n", compactOutput(r.OutputExcerpt, 600))
			}
			if r.Diagnostic != "" {
				fmt.Fprintf(&b, "    Diagnostic: %s\n", r.Diagnostic)
			}
		} else {
			fmt.Fprintf(&b, "  ✓ %s: %s", r.Package, r.Duration.Round(time.Millisecond))
			if r.LogFile != "" {
				fmt.Fprintf(&b, " (log: %s)", r.LogFile)
			}
			fmt.Fprintln(&b)
		}
	}

	if len(failedLogs) > 0 {
		fmt.Fprintln(&b)
		fmt.Fprintln(&b, "Failed package logs:")
		for _, logPath := range failedLogs {
			fmt.Fprintf(&b, "  %s\n", logPath)
		}
	}

	if execErr != nil {
		fmt.Fprintln(&b, execErr)
		return gomcp.NewToolResultError(b.String()), nil
	}
	return gomcp.NewToolResultText(b.String()), nil
}

func compactOutput(output string, limit int) string {
	output = strings.Join(strings.Fields(output), " ")
	runes := []rune(output)
	if len(runes) <= limit {
		return output
	}
	return "..." + string(runes[len(runes)-(limit-3):])
}

func handleAffected(_ context.Context, request gomcp.CallToolRequest) (*gomcp.CallToolResult, error) {
	ws, err := loadWorkspace()
	if err != nil {
		return gomcp.NewToolResultError(err.Error()), nil
	}

	since := request.GetString("since", "HEAD")

	changedFiles, err := workspace.ChangedFiles(ws.Root, since)
	if err != nil {
		return gomcp.NewToolResultError("failed to get changed files: " + err.Error()), nil
	}

	if len(changedFiles) == 0 {
		return gomcp.NewToolResultText(fmt.Sprintf("No changed files since %s.", since)), nil
	}

	direct := workspace.MapFilesToPackages(ws, changedFiles)
	g := newGraph(ws)
	transitive := make(map[string]bool)
	for pkg := range direct {
		for _, dep := range g.TransitiveDependents(pkg) {
			if !direct[dep] {
				transitive[dep] = true
			}
		}
	}

	var b strings.Builder
	fmt.Fprintf(&b, "Since: %s\n", since)
	fmt.Fprintf(&b, "Changed files: %d\n\n", len(changedFiles))

	if len(direct) > 0 {
		fmt.Fprintln(&b, "Directly affected:")
		for _, name := range sortedKeys(direct) {
			fmt.Fprintf(&b, "  %s\n", name)
		}
	}

	if len(transitive) > 0 {
		fmt.Fprintln(&b, "\nTransitively affected:")
		for _, name := range sortedKeys(transitive) {
			fmt.Fprintf(&b, "  %s\n", name)
		}
	}

	total := len(direct) + len(transitive)
	fmt.Fprintf(&b, "\nTotal affected: %d packages\n", total)

	return gomcp.NewToolResultText(b.String()), nil
}

func handleValidate(_ context.Context, _ gomcp.CallToolRequest) (*gomcp.CallToolResult, error) {
	ws, err := loadWorkspace()
	if err != nil {
		return gomcp.NewToolResultError(err.Error()), nil
	}

	var b strings.Builder
	var errCount, warnCount int

	writeFindings := func(prefix string, findings []config.Finding) {
		for _, f := range findings {
			marker := "!"
			if f.Severity == config.SeverityError {
				marker = "✗"
				errCount++
			} else {
				warnCount++
			}
			fmt.Fprintf(&b, "%s %s%s: %s\n", marker, prefix, f.Field, f.Message)
		}
	}

	writeFindings("", config.ValidateWorkspace(ws.Config))
	if err := ValidateConfig(ws); err != nil {
		errCount++
		fmt.Fprintf(&b, "✗ MCP: %v\n", err)
	}

	for _, pe := range ws.ParseErrors {
		errCount++
		fmt.Fprintf(&b, "✗ %s: parse error: %s\n", pe.Path, pe.Err)
	}

	if file := ws.Config.Workspace.VersionSet.File; file != "" {
		vs, err := config.LoadVersionSetConfig(filepath.Join(ws.Root, file))
		switch {
		case err == nil:
			writeFindings("version-set: ", config.ValidateVersionSet(vs))
		case !errors.Is(err, os.ErrNotExist):
			errCount++
			fmt.Fprintf(&b, "✗ version-set: failed to load: %s\n", err)
		}
	}

	for _, name := range sortedPackageNames(ws) {
		pkg := ws.Packages[name]
		writeFindings(name+": ", config.ValidatePackage(pkg.Config))
		for _, dep := range pkg.Config.Dependencies {
			if _, exists := ws.Packages[dep]; !exists {
				errCount++
				fmt.Fprintf(&b, "✗ %s: depends on %q which is not in the workspace\n", name, dep)
			}
		}
	}

	g := newGraph(ws)
	if _, sortErr := g.Sort(); sortErr != nil {
		errCount++
		fmt.Fprintf(&b, "✗ dependency cycle detected: %s\n", sortErr)
	}

	if errCount == 0 && warnCount == 0 {
		return gomcp.NewToolResultText("All configurations valid."), nil
	}

	fmt.Fprintf(&b, "\nValidation: %d errors, %d warnings\n", errCount, warnCount)

	if errCount > 0 {
		return gomcp.NewToolResultError(b.String()), nil
	}
	return gomcp.NewToolResultText(b.String()), nil
}

func handleGraph(_ context.Context, _ gomcp.CallToolRequest) (*gomcp.CallToolResult, error) {
	ws, err := loadWorkspace()
	if err != nil {
		return gomcp.NewToolResultError(err.Error()), nil
	}

	g := newGraph(ws)
	levels, err := g.Sort()
	if err != nil {
		return gomcp.NewToolResultError("cycle detected: " + err.Error()), nil
	}

	var b strings.Builder
	fmt.Fprintf(&b, "Dependency Graph (%d packages, %d levels):\n\n", len(ws.Packages), len(levels))

	for _, level := range levels {
		sort.Strings(level.Packages)
		if level.Index == 0 {
			fmt.Fprintf(&b, "Level %d (no dependencies):\n", level.Index)
		} else {
			fmt.Fprintf(&b, "Level %d:\n", level.Index)
		}
		for _, name := range level.Packages {
			deps := g.DepsOf(name)
			if len(deps) > 0 {
				sorted := make([]string, len(deps))
				copy(sorted, deps)
				sort.Strings(sorted)
				fmt.Fprintf(&b, "  %s → %s\n", name, strings.Join(sorted, ", "))
			} else {
				fmt.Fprintf(&b, "  %s\n", name)
			}
		}
		fmt.Fprintln(&b)
	}

	return gomcp.NewToolResultText(b.String()), nil
}

func loadWorkspace() (*workspace.Info, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return nil, fmt.Errorf("failed to get working directory: %w", err)
	}
	ws, err := workspace.Load(cwd)
	if err != nil {
		return nil, fmt.Errorf("failed to load workspace: %w", err)
	}
	if ws == nil {
		return nil, fmt.Errorf("no takumi workspace found in %s", cwd)
	}
	return ws, nil
}

func newGraph(ws *workspace.Info) *graph.Graph {
	g := graph.New()
	for name, pkg := range ws.Packages {
		g.AddNode(name, pkg.Config.Dependencies)
	}
	return g
}

func sortedPackageNames(ws *workspace.Info) []string {
	names := make([]string, 0, len(ws.Packages))
	for name := range ws.Packages {
		names = append(names, name)
	}
	sort.Strings(names)
	return names
}

func sortedKeys(m map[string]bool) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func capitalize(s string) string {
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
