package cli

import (
	"encoding/json"
	"fmt"
	"maps"
	"os"
	"path/filepath"
	"reflect"
	"slices"

	"github.com/mark3labs/mcp-go/server"
	"github.com/spf13/cobra"
	takumimcp "github.com/tfitz/takumi/src/mcp"
	"github.com/tfitz/takumi/src/ui"
)

func init() {
	mcpServeCmd.Flags().String("agent", "", "Workspace MCP access profile")
	mcpInstallCmd.Flags().String("agent", "legacy", "Global client: codex, claude-code, claude-desktop, legacy")
	mcpInstallCmd.Flags().Bool("dry-run", false, "Preview global registration")
	mcpCmd.AddCommand(mcpServeCmd, mcpInstallCmd, mcpResourcesCmd)
	rootCmd.AddCommand(mcpCmd)
}

var mcpCmd = &cobra.Command{
	Use:   "mcp",
	Short: "Model Context Protocol integration",
	Long:  `Serve workspace tools and resources, register a client or read a resource.`,
}

var mcpResourcesCmd = &cobra.Command{
	Use:   "resources [name]",
	Short: "List declared workspace resources or print one text file",
	Args:  cobra.MaximumNArgs(1),
	RunE:  runMCPResources,
}

func runMCPResources(cmd *cobra.Command, args []string) error {
	ws := requireWorkspace()
	out := cmd.OutOrStdout()
	if len(args) == 1 {
		text, err := takumimcp.ReadResource(ws, args[0])
		if err != nil {
			return err
		}
		_, err = fmt.Fprint(out, text)
		return err
	}

	resources := ws.Config.Workspace.MCP.Resources
	for _, name := range slices.Sorted(maps.Keys(resources)) {
		if _, err := fmt.Fprintf(out, "%s\t%s\n", name, resources[name].Description); err != nil {
			return err
		}
	}
	return nil
}

var mcpServeCmd = &cobra.Command{
	Use:   "serve",
	Short: "Start MCP server over stdio",
	Args:  cobra.NoArgs,
	Long: `Serve workspace tools and resources over stdio.
If takumi.yaml defines agent profiles, select one with --agent <profile>.`,
	RunE: runMCPServe,
}

func runMCPServe(cmd *cobra.Command, args []string) error {
	agent, err := cmd.Flags().GetString("agent")
	if err != nil {
		return fmt.Errorf("reading --agent: %w", err)
	}
	s, err := takumimcp.NewWorkspaceServerWithVersion(agent, version)
	if err != nil {
		return err
	}
	return server.ServeStdio(s, server.WithWorkerPoolSize(1))
}

var mcpInstallCmd = &cobra.Command{
	Use:   "install",
	Short: "Register Takumi as a global MCP server for AI agents",
	Long:  "Choose a client with --agent and preview the change with --dry-run. Without --agent, Takumi writes to ~/.claude/claude_desktop_config.json.",
	RunE:  runMCPInstall,
}

func runMCPInstall(cmd *cobra.Command, args []string) error {
	agent, err := cmd.Flags().GetString("agent")
	if err != nil {
		return fmt.Errorf("reading --agent: %w", err)
	}
	dry, err := cmd.Flags().GetBool("dry-run")
	if err != nil {
		return fmt.Errorf("reading --dry-run: %w", err)
	}
	binPath, err := os.Executable()
	if err != nil {
		return err
	}
	binPath, err = filepath.Abs(binPath)
	if err != nil {
		return err
	}
	if agent == "codex" || agent == "claude-code" {
		return registerClient(agent, binPath, dry)
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return err
	}
	path := filepath.Join(home, ".claude", "claude_desktop_config.json")
	switch agent {
	case "legacy":
	case "claude-desktop":
		path, err = desktopConfig(home)
		if err != nil {
			return err
		}
	default:
		return fmt.Errorf("choose codex, claude-code, claude-desktop or legacy")
	}
	return configureDesktop(path, binPath, dry)
}

func installClaudeMCP(configPath, binPath string) error {
	return configureDesktop(configPath, binPath, false)
}

func configureDesktop(configPath, binPath string, dry bool) error {
	if err := safeConfigPath(configPath); err != nil {
		return err
	}
	// Read existing config or start fresh
	var config map[string]any

	if data, err := os.ReadFile(configPath); err == nil {
		if err := json.Unmarshal(data, &config); err != nil {
			return fmt.Errorf("invalid JSON in %s: %w", configPath, err)
		}
	} else if os.IsNotExist(err) {
		config = make(map[string]any)
	} else {
		return err
	}

	// Ensure mcpServers key exists
	servers, ok := config["mcpServers"].(map[string]any)
	if config == nil {
		return fmt.Errorf("invalid desktop config")
	}
	if _, present := config["mcpServers"]; present && !ok {
		return fmt.Errorf("invalid mcpServers")
	}
	if !ok {
		servers = make(map[string]any)
	}

	// Add or update takumi entry
	registration := map[string]any{
		"command": binPath,
		"args":    []any{"mcp", "serve"},
	}
	if existing, ok := servers["takumi"]; ok {
		if reflect.DeepEqual(existing, registration) {
			return nil
		}
		return fmt.Errorf("conflicting takumi entry in %s", configPath)
	}
	servers["takumi"] = registration
	config["mcpServers"] = servers
	fmt.Println(ui.StepInfo("Global MCP configuration: " + configPath + " -> " + binPath + " mcp serve"))
	if dry {
		return nil
	}

	// Write back
	if err := os.MkdirAll(filepath.Dir(configPath), 0755); err != nil {
		return fmt.Errorf("creating config directory: %w", err)
	}

	data, err := json.MarshalIndent(config, "", "  ")
	if err != nil {
		return fmt.Errorf("marshaling config: %w", err)
	}

	if err := os.WriteFile(configPath, data, 0600); err != nil {
		return fmt.Errorf("writing %s: %w", configPath, err)
	}

	return nil
}
