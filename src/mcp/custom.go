package mcp

import (
	"context"
	"errors"
	"fmt"
	"maps"
	"regexp"
	"slices"
	"strings"

	gomcp "github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/tfitz/takumi/src/executor"
	"github.com/tfitz/takumi/src/workspace"
)

// Keep the complete, prefixed tool name within 64 ASCII characters.
var toolSuffix = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,57}$`)

func workspaceTools(ws *workspace.Info) ([]server.ServerTool, error) {
	tools := builtinTools()
	owners := map[string]string{}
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
			tool := cfg.MCP
			field := fmt.Sprintf("%s phases.%s.mcp", pkg, phase)
			if !toolSuffix.MatchString(tool.Name) || strings.TrimSpace(tool.Description) == "" {
				return nil, fmt.Errorf("%s requires a name (1-57 letters, digits, _ or -) and description", field)
			}
			if strings.TrimSpace(pkg) == "" || strings.TrimSpace(phase) == "" || strings.ContainsAny(pkg+phase, "/\\\x00") || len(cfg.Commands) == 0 {
				return nil, fmt.Errorf("%s requires valid package and phase names and at least one command", field)
			}
			name := "takumi_" + tool.Name
			if owner, ok := owners[name]; ok {
				return nil, fmt.Errorf("%s conflicts with %s for tool %q", field, owner, name)
			}
			owners[name] = field
			def := gomcp.NewTool(name,
				gomcp.WithDescription(strings.TrimSpace(tool.Description)),
				gomcp.WithReadOnlyHintAnnotation(tool.ReadOnly),
				gomcp.WithBoolean("no_cache", gomcp.Description("Run again even if the phase is cached.")))
			tools = append(tools, server.ServerTool{Tool: def, Handler: phaseHandler(ws, pkg, phase)})
		}
	}
	return tools, nil
}

// Bind the package and phase at registration. Requests cannot select another
// package, supply shell arguments or change the registered action.
func phaseHandler(ws *workspace.Info, pkg, phase string) server.ToolHandlerFunc {
	return func(_ context.Context, req gomcp.CallToolRequest) (*gomcp.CallToolResult, error) {
		args := req.GetArguments()
		if req.GetRawArguments() != nil && args == nil {
			return gomcp.NewToolResultError("expected an arguments object"), nil
		}
		for k, v := range args {
			if _, ok := v.(bool); k != "no_cache" || !ok {
				return gomcp.NewToolResultError("only the boolean no_cache argument is accepted"), nil
			}
		}
		results, err := executor.Run(ws, executor.RunOptions{
			Phase: phase, Packages: []string{pkg}, Quiet: true, CaptureOutput: true, NoCache: req.GetBool("no_cache", false),
		})
		if len(results) != 1 {
			return gomcp.NewToolResultError(fmt.Sprintf("cannot run %s for %s: %v", phase, pkg, err)), nil
		}
		result := results[0]
		if !result.CacheHit {
			_ = executor.RecordMetrics(ws.Root, results)
		}
		if err != nil {
			return gomcp.NewToolResultError(fmt.Sprintf("%v (exit %d)\n%s", err, result.ExitCode, result.Output)), nil
		}
		if result.CacheHit {
			return gomcp.NewToolResultText("Cached. Set no_cache to true to run again and retrieve output."), nil
		}
		if result.Output == "" {
			return gomcp.NewToolResultText(fmt.Sprintf("%s completed for %s", phase, pkg)), nil
		}
		return gomcp.NewToolResultText(result.Output), nil
	}
}

// ValidateConfig checks the same declarations used to construct the server.
func ValidateConfig(ws *workspace.Info) error {
	_, _, err := catalog(ws)
	return err
}

func catalog(ws *workspace.Info) ([]server.ServerTool, []server.ServerResource, error) {
	tools, toolErr := workspaceTools(ws)
	resources, resourceErr := workspaceResources(ws)
	if err := errors.Join(toolErr, resourceErr); err != nil {
		return nil, nil, err
	}
	if err := validateAgents(ws.Config.Workspace.MCP.Agents, tools, resources); err != nil {
		return nil, nil, err
	}
	return tools, resources, nil
}
