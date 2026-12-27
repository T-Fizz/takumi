package cli

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"reflect"

	"github.com/mark3labs/mcp-go/server"
	"github.com/spf13/cobra"
	takumimcp "github.com/tfitz/takumi/src/mcp"
	"github.com/tfitz/takumi/src/ui"
)

func init() {
	mcpInstallCmd.Flags().String("agent", "legacy", "Global client: codex, claude-code, claude-desktop, legacy")
	mcpInstallCmd.Flags().Bool("dry-run", false, "Preview global registration")
	mcpCmd.AddCommand(mcpServeCmd, mcpInstallCmd)
	rootCmd.AddCommand(mcpCmd)
}

var mcpCmd = &cobra.Command{
	Use:   "mcp",
	Short: "Model Context Protocol integration",
	Long:  `Commands for MCP server integration with AI agents.`,
}

var mcpServeCmd = &cobra.Command{
	Use:   "serve",
	Short: "Start MCP server over stdio",
	Long: `Start a Model Context Protocol server that exposes takumi workspace
tools over stdio. Configure in your AI agent's MCP settings to give
the agent direct access to build, test, and other operations.`,
	RunE: runMCPServe,
}

func runMCPServe(cmd *cobra.Command, args []string) error {
	s := takumimcp.NewServer()
	return server.ServeStdio(s, server.WithWorkerPoolSize(1))
}

var mcpInstallCmd = &cobra.Command{
	Use:   "install",
	Short: "Register Takumi as a global MCP server for AI agents",
	Long:  "Register a global stdio server. Default retains the historical ~/.claude/claude_desktop_config.json location. Select an explicit client for new installations.",
	RunE:  runMCPInstall,
}

func runMCPInstall(cmd *cobra.Command, args []string) error {
	agent, _ := cmd.Flags().GetString("agent")
	dry, _ := cmd.Flags().GetBool("dry-run")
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
