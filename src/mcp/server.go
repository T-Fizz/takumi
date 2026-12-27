// Package mcp provides a Model Context Protocol server that exposes
// takumi workspace operations as tools for AI agents.
package mcp

import (
	"errors"
	"fmt"
	"os"
	"regexp"
	"slices"

	"github.com/mark3labs/mcp-go/server"
	"github.com/tfitz/takumi/src/workspace"
)

// All MCP names use the same alphabet. Leave room for "takumi_" in a 64-byte tool name.
var mcpName = regexp.MustCompile(`^[a-zA-Z0-9_-]{1,57}$`)

// NewServer returns a server with no capabilities if configuration fails.
// Use NewWorkspaceServer to select a profile and receive startup errors.
func NewServer() *server.MCPServer {
	s, err := NewWorkspaceServer("")
	if err != nil {
		return emptyServer()
	}
	return s
}

func emptyServer() *server.MCPServer {
	return server.NewMCPServer("takumi", "0.1.0")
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
	s := emptyServer()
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
		if agent == "" || slices.Contains(profile.Tools, validateTool.Name) {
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

// ValidateConfig checks exactly the declarations used at server startup.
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
