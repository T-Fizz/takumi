package mcp

import (
	"fmt"
	"maps"
	"slices"

	"github.com/mark3labs/mcp-go/server"
	"github.com/tfitz/takumi/src/config"
)

func validateAgents(profiles map[string]config.MCPAgent, tools []server.ServerTool, resources []server.ServerResource) error {
	if profiles == nil {
		return nil
	}
	if len(profiles) == 0 {
		return fmt.Errorf("workspace.mcp.agents requires at least one profile")
	}
	toolNames := map[string]bool{}
	for _, tool := range tools {
		toolNames[tool.Tool.Name] = true
	}
	resourceNames := map[string]bool{}
	for _, resource := range resources {
		resourceNames[resource.Resource.Name] = true
	}
	for _, name := range slices.Sorted(maps.Keys(profiles)) {
		profile := profiles[name]
		if !mcpName.MatchString(name) || len(profile.Tools)+len(profile.Resources) == 0 {
			return fmt.Errorf("workspace.mcp.agents.%s requires a valid name and at least one tool or resource", name)
		}
		if err := checkAccessList(name, "tools", profile.Tools, toolNames); err != nil {
			return err
		}
		if err := checkAccessList(name, "resources", profile.Resources, resourceNames); err != nil {
			return err
		}
	}
	return nil
}

func checkAccessList(profile, field string, items []string, known map[string]bool) error {
	seen := map[string]bool{}
	for _, item := range items {
		if !known[item] {
			return fmt.Errorf("workspace.mcp.agents.%s.%s: unknown entry %q", profile, field, item)
		}
		if seen[item] {
			return fmt.Errorf("workspace.mcp.agents.%s.%s: duplicate entry %q", profile, field, item)
		}
		seen[item] = true
	}
	return nil
}
