package cli

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/spf13/cobra"
)

func init() {
	agent := &cobra.Command{Use: "agent", Short: "Manage workspace instructions"}
	setup := &cobra.Command{Use: "setup codex", Short: "Add Codex instructions to an existing workspace", Args: cobra.ExactArgs(1), RunE: func(cmd *cobra.Command, args []string) error {
		if args[0] != "codex" {
			return fmt.Errorf("use takumi agent setup codex")
		}
		ws, err := loadWorkspace()
		if err != nil {
			return err
		}
		dry, err := cmd.Flags().GetBool("dry-run")
		if err != nil {
			return fmt.Errorf("reading --dry-run: %w", err)
		}
		return configureInstructions(ws.Root, "codex", dry)
	}}
	setup.Flags().Bool("dry-run", false, "List proposed changes only")
	agent.AddCommand(setup)
	rootCmd.AddCommand(agent)
}

func safeConfigPath(path string) error {
	for ; filepath.Dir(path) != path; path = filepath.Dir(path) {
		info, err := os.Lstat(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			return fmt.Errorf("refusing symlink %s, use a regular file or directory", path)
		}
	}
	return nil
}

const beginTakumi = "<!-- takumi:begin -->"
const endTakumi = "<!-- takumi:end -->"

func instructions(old string) (string, error) {
	newline := "\n"
	if strings.Contains(old, "\r\n") {
		newline = "\r\n"
	}
	block := beginTakumi + newline + includeLine + newline + endTakumi
	if strings.Contains(old, "<!-- takumi:") {
		if strings.Count(old, "<!-- takumi:") != 2 || strings.Count(old, block) != 1 {
			return "", fmt.Errorf("review malformed or edited Takumi markers in AGENTS.md before retrying")
		}
		return old, nil
	}
	for _, line := range strings.Split(old, "\n") {
		if strings.TrimSpace(line) == includeLine {
			return old, nil
		}
	}
	if old != "" && !strings.HasSuffix(old, "\n") {
		old += newline
	}
	return old + block + newline, nil
}

func configureInstructions(root, agent string, dry bool) error {
	path := filepath.Join(root, "AGENTS.md")
	guide := filepath.Join(root, ".takumi", "TAKUMI.md")
	for _, file := range []string{path, guide} {
		if err := safeConfigPath(file); err != nil {
			return err
		}
		if info, err := os.Stat(file); err == nil && !info.Mode().IsRegular() {
			return fmt.Errorf("expected regular file at %s", file)
		} else if err != nil && !errors.Is(err, os.ErrNotExist) {
			return err
		}
	}
	data, err := os.ReadFile(path)
	if err != nil && !os.IsNotExist(err) {
		return err
	}
	updated, err := instructions(string(data))
	if err != nil {
		return err
	}
	if agent == "kiro" && updated != string(data) {
		updated = string(data) + "\n" + includeLine + "\n"
	}
	if _, err := os.Stat(guide); os.IsNotExist(err) {
		fmt.Println("Create", guide)
		if !dry {
			if err := writeTakumiMD(root, filepath.Base(root)); err != nil {
				return err
			}
		}
	}
	if updated == string(data) {
		return nil
	}
	fmt.Println("Update", path)
	if dry {
		return nil
	}
	f, err := os.OpenFile(path, os.O_APPEND|os.O_CREATE|os.O_WRONLY, 0644)
	if err != nil {
		return err
	}
	_, err = f.WriteString(updated[len(data):])
	return errors.Join(err, f.Close())
}

func desktopConfig(home string) (string, error) {
	switch runtime.GOOS {
	case "darwin":
		return filepath.Join(home, "Library", "Application Support", "Claude", "claude_desktop_config.json"), nil
	case "windows":
		if dir := os.Getenv("APPDATA"); filepath.IsAbs(dir) {
			return filepath.Join(dir, "Claude", "claude_desktop_config.json"), nil
		}
	}
	return "", fmt.Errorf("Claude Desktop requires macOS or Windows with APPDATA")
}

func registerClient(agent, bin string, dry bool) error {
	client := "codex"
	args := []string{"mcp", "add", "takumi", "--", bin, "mcp", "serve"}
	if agent == "claude-code" {
		client = "claude"
		args = []string{"mcp", "add", "--scope", "user", "takumi", "--", bin, "mcp", "serve"}
	}
	path, err := exec.LookPath(client)
	if err != nil {
		return fmt.Errorf("install %s and add it to PATH: %w", client, err)
	}
	// Avoid project overrides when inspecting user-level server registrations.
	dir, err := os.UserHomeDir()
	if err != nil {
		return err
	}

	run := func(args ...string) ([]byte, error) {
		c := exec.Command(path, args...)
		c.Dir = dir
		return c.Output()
	}
	if agent == "codex" {
		out, err := run("mcp", "list", "--json")
		if err != nil {
			return fmt.Errorf("inspect codex mcp list --json and repair the configuration: %w", err)
		}
		var entries []struct {
			Name      string
			Enabled   bool
			Transport struct {
				Type, Command string
				Args          []string
				Cwd           *string
			}
		}
		if json.Unmarshal(out, &entries) != nil || entries == nil {
			return fmt.Errorf("unexpected codex mcp list JSON")
		}
		for _, entry := range entries {
			if entry.Name == "" {
				return fmt.Errorf("invalid Codex server name")
			}
			if entry.Name != "takumi" {
				continue
			}
			tr := entry.Transport
			if entry.Enabled && tr.Type == "stdio" && tr.Command == bin && len(tr.Args) == 2 && tr.Args[0] == "mcp" && tr.Args[1] == "serve" && tr.Cwd == nil {
				fmt.Println("Already registered")
				return nil
			}
			return fmt.Errorf("conflicting server, inspect codex mcp get takumi before removing it")
		}
	} else {
		out, err := run("mcp", "list")
		if err != nil {
			return fmt.Errorf("inspect claude mcp list: %w", err)
		}
		if bytes.Contains(out, []byte("takumi:")) {
			return fmt.Errorf("existing registration, inspect claude mcp get takumi")
		}
	}
	fmt.Printf("Global registration: %s %q\n", path, args)
	if dry {
		return nil
	}
	_, err = run(args...)
	if err != nil {
		return fmt.Errorf("registration failed, inspect %s mcp list: %w", client, err)
	}
	return nil
}
