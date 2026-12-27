// Package mcp provides a Model Context Protocol server that exposes
// takumi workspace operations as tools for AI agents.
package mcp

import (
	"fmt"
	"maps"
	"os"
	"slices"

	"github.com/mark3labs/mcp-go/server"
	"github.com/tfitz/takumi/src/config"
	"github.com/tfitz/takumi/src/workspace"
)

// NewServer preserves the no-argument constructor. Use NewWorkspaceServer
// to select an agent or report configuration errors to the caller.
func NewServer() *server.MCPServer {
	s, err := NewWorkspaceServer("")
	if err != nil {
		return server.NewMCPServer("takumi", "0.1.0")
	}
	return s
}

// NewWorkspaceServer registers only the capabilities allowed for this
// process. A client cannot select a different profile through a tool call.
func NewWorkspaceServer(agent string) (*server.MCPServer, error) {
	cwd, err := os.Getwd()
	if err != nil {
		return nil, err
	}
	ws, err := workspace.Load(cwd)
	if err != nil {
		return nil, err
	}
	s := server.NewMCPServer("takumi", "0.1.0")
	if ws == nil {
		if agent != "" {
			return nil, fmt.Errorf("MCP profile %q requires a workspace", agent)
		}
		s.AddTools(builtinTools()...)
		return s, nil
	}
	profiles := ws.Config.Workspace.MCP.Agents
	if agent == "" && profiles != nil {
		return nil, fmt.Errorf("select an MCP profile with --agent")
	}
	profile, ok := profiles[agent]
	if agent != "" && !ok {
		return nil, fmt.Errorf("unknown MCP profile %q", agent)
	}
	if len(ws.ParseErrors) > 0 {
		// Keep validation available for workspaces with broken manifests.
		if agent == "" || slices.Contains(profile.Tools, "takumi_validate") {
			s.AddTool(validateTool, handleValidate)
		}
		return s, nil
	}
	tools, resources, err := catalog(ws)
	if err != nil {
		return nil, err
	}
	for _, tool := range tools {
		if agent == "" || slices.Contains(profile.Tools, tool.Tool.Name) {
			s.AddTool(tool.Tool, tool.Handler)
		}
	}
	for _, resource := range resources {
		if agent == "" || slices.Contains(profile.Resources, resource.Resource.Name) {
			s.AddResource(resource.Resource, resource.Handler)
		}
	}
	return s, nil
}

func validateAgents(profiles map[string]config.MCPAgent, tools []server.ServerTool, resources []server.ServerResource) error {
	if profiles == nil {
		return nil
	}
	if len(profiles) == 0 {
		return fmt.Errorf("workspace.mcp.agents requires at least one profile")
	}
	names := map[string]bool{}
	for _, tool := range tools {
		names[tool.Tool.Name] = true
	}
	keys := map[string]bool{}
	for _, resource := range resources {
		keys[resource.Resource.Name] = true
	}
	for _, name := range slices.Sorted(maps.Keys(profiles)) {
		profile := profiles[name]
		if !toolSuffix.MatchString(name) || len(profile.Tools)+len(profile.Resources) == 0 {
			return fmt.Errorf("workspace.mcp.agents.%s requires a valid name and at least one tool or resource", name)
		}
		if err := checkAccessList(name, "tools", profile.Tools, names); err != nil {
			return err
		}
		if err := checkAccessList(name, "resources", profile.Resources, keys); err != nil {
			return err
		}
	}
	return nil
}

func checkAccessList(profile, field string, items []string, known map[string]bool) error {
	seen := map[string]bool{}
	for _, item := range items {
		if !known[item] || seen[item] {
			return fmt.Errorf("workspace.mcp.agents.%s.%s: unknown or duplicate entry %q", profile, field, item)
		}
		seen[item] = true
	}
	return nil
}
