package mcp

import (
	"context"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"

	gomcp "github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/tfitz/takumi/src/config"
	"github.com/tfitz/takumi/src/executor"
	"github.com/tfitz/takumi/src/workspace"
)

func workspaceTools(ws *workspace.Info) ([]server.ServerTool, error) {
	tools := builtinTools(ws)
	owners := make(map[string]string)
	for _, builtin := range tools {
		owners[builtin.Tool.Name] = "built-in tool"
	}

	for _, pkg := range sortedPackageNames(ws) {
		phases := ws.Packages[pkg].Config.Phases
		for _, phase := range slices.Sorted(maps.Keys(phases)) {
			cfg := phases[phase]
			if cfg == nil || cfg.MCP == nil {
				continue
			}

			field := fmt.Sprintf("%s phases.%s", pkg, phase)
			if err := validatePhaseTool(pkg, phase, cfg); err != nil {
				return nil, fmt.Errorf("%s: %w", field, err)
			}
			name := "takumi_" + cfg.MCP.Name
			if owner, exists := owners[name]; exists {
				return nil, fmt.Errorf("%s.mcp conflicts with %s for tool %q", field, owner, name)
			}
			owners[name] = field + ".mcp"

			tool := gomcp.NewTool(name,
				gomcp.WithDescription(strings.TrimSpace(cfg.MCP.Description)),
				gomcp.WithReadOnlyHintAnnotation(cfg.MCP.ReadOnly),
				gomcp.WithDestructiveHintAnnotation(!cfg.MCP.ReadOnly),
				gomcp.WithBoolean("no_cache", gomcp.Description("Run even if the phase is cached.")),
			)
			tools = append(tools, server.ServerTool{
				Tool:    tool,
				Handler: phaseHandler(ws, pkg, phase),
			})
		}
	}
	return tools, nil
}

func validatePhaseTool(pkg, phase string, cfg *config.Phase) error {
	// Both names become part of the log and cache filenames.
	if strings.TrimSpace(pkg) == "" || strings.TrimSpace(phase) == "" || strings.ContainsAny(pkg+phase, "/\\\x00") {
		return fmt.Errorf("invalid package or phase name")
	}
	if !mcpName.MatchString(cfg.MCP.Name) {
		return fmt.Errorf("mcp.name must contain 1-57 letters, digits, underscores or hyphens")
	}
	if strings.TrimSpace(cfg.MCP.Description) == "" {
		return fmt.Errorf("mcp.description is required")
	}
	if len(cfg.Commands) == 0 {
		return fmt.Errorf("commands must contain at least one command")
	}
	for i, command := range cfg.Commands {
		if strings.TrimSpace(command) == "" {
			return fmt.Errorf("commands[%d] cannot be blank", i)
		}
	}
	return nil
}

// Bind the package and phase at registration so callers cannot change the command.
func phaseHandler(ws *workspace.Info, pkg, phase string) server.ToolHandlerFunc {
	return func(_ context.Context, req gomcp.CallToolRequest) (*gomcp.CallToolResult, error) {
		noCache, err := parseNoCache(req)
		if err != nil {
			return gomcp.NewToolResultError(err.Error()), nil
		}

		current, err := refreshPackage(ws, pkg)
		if err != nil {
			return gomcp.NewToolResultError(err.Error()), nil
		}

		results, err := executor.Run(current, executor.RunOptions{
			Phase:         phase,
			Packages:      []string{pkg},
			CaptureOutput: true,
			NoCache:       noCache,
		})
		if len(results) == 0 && err != nil {
			return gomcp.NewToolResultError(err.Error()), nil
		}
		if len(results) != 1 {
			return gomcp.NewToolResultError(fmt.Sprintf("expected one result for %s in %s, got %d", phase, pkg, len(results))), nil
		}
		return phaseResult(results[0], err), nil
	}
}

func parseNoCache(req gomcp.CallToolRequest) (bool, error) {
	args := req.GetArguments()
	if req.GetRawArguments() != nil && args == nil {
		return false, fmt.Errorf("expected an arguments object")
	}
	if len(args) == 0 {
		return false, nil
	}
	noCache, ok := args["no_cache"].(bool)
	if !ok || len(args) != 1 {
		return false, fmt.Errorf("only the boolean no_cache argument is accepted")
	}
	return noCache, nil
}

func phaseResult(result executor.Result, err error) *gomcp.CallToolResult {
	switch {
	case result.ExitCode != 0:
		return gomcp.NewToolResultError(fmt.Sprintf("%v (exit %d)\n%s", err, result.ExitCode, result.Output))
	case err != nil:
		return gomcp.NewToolResultError(err.Error())
	case result.CacheHit:
		return gomcp.NewToolResultText("Cached. Set no_cache to true to run again and retrieve output.")
	case result.Output == "":
		return gomcp.NewToolResultText(fmt.Sprintf("%s completed for %s", result.Phase, result.Package))
	default:
		return gomcp.NewToolResultText(result.Output)
	}
}

// Reload the graph without silently changing the selected manifest or profile.
func refreshPackage(ws *workspace.Info, pkg string) (*workspace.Info, error) {
	if ws == nil {
		return nil, fmt.Errorf("no Takumi workspace, start the MCP server in a workspace")
	}
	if ws.Packages[pkg] == nil {
		return nil, fmt.Errorf("unknown package %q", pkg)
	}
	current, err := workspace.Load(ws.Root)
	if err != nil {
		return nil, err
	}
	if current == nil || len(current.ParseErrors) > 0 {
		return nil, fmt.Errorf("invalid workspace, run takumi validate")
	}
	if !reflect.DeepEqual(current.Config, ws.Config) || !reflect.DeepEqual(current.Packages[pkg], ws.Packages[pkg]) {
		return nil, fmt.Errorf("manifest changed, restart the MCP server")
	}
	return current, nil
}
