package cli

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/charmbracelet/huh"
	"github.com/tfitz/takumi/src/ui"
)

// AgentType identifies a supported AI agent.
type AgentType struct {
	Name     string // key used in --agent flag and takumi.yaml
	Label    string // display name for menu
	FilePath string // config file path relative to workspace root
}

// SupportedAgents lists all AI agents Takumi can onboard.
var SupportedAgents = []AgentType{
	{Name: "claude", Label: "Claude Code", FilePath: "CLAUDE.md"},
	{Name: "cursor", Label: "Cursor", FilePath: ".cursor/rules"},
	{Name: "copilot", Label: "GitHub Copilot", FilePath: ".github/copilot-instructions.md"},
	{Name: "windsurf", Label: "Windsurf", FilePath: ".windsurfrules"},
	{Name: "cline", Label: "Cline", FilePath: ".clinerules"},
	{Name: "kiro", Label: "Kiro", FilePath: "AGENTS.md"},
	{Name: "codex", Label: "OpenAI Codex", FilePath: "AGENTS.md"},
	{Name: "none", Label: "Skip (no AI agent)", FilePath: ""},
}

// AgentByName returns the AgentType for the given name, or nil if not found.
func AgentByName(name string) *AgentType {
	for i := range SupportedAgents {
		if SupportedAgents[i].Name == name {
			return &SupportedAgents[i]
		}
	}
	return nil
}

// agentNames returns all valid agent names for flag help text.
func agentNames() string {
	names := make([]string, len(SupportedAgents))
	for i, a := range SupportedAgents {
		names[i] = a.Name
	}
	return strings.Join(names, ", ")
}

// promptAgentSelection shows an interactive select menu and returns the pick.
// Replaced in tests with a mock.
var promptAgentSelection = func() (*AgentType, error) {
	options := make([]huh.Option[string], len(SupportedAgents))
	for i, a := range SupportedAgents {
		options[i] = huh.NewOption(a.Label, a.Name)
	}

	var selected string
	err := huh.NewSelect[string]().
		Title("Select your AI agent").
		Description("Takumi will create the config file for your chosen agent.").
		Options(options...).
		Value(&selected).
		Run()

	if err != nil {
		return nil, fmt.Errorf("agent selection: %w", err)
	}

	return AgentByName(selected), nil
}

// includeLine is what gets appended to the agent's config file.
const includeLine = "Read .takumi/TAKUMI.md for Takumi build tool instructions."

// setupAgentConfig creates the agent's config file with an include line pointing
// to .takumi/TAKUMI.md. If the file already exists, appends the include line
// only if it's not already present.
func setupAgentConfig(wsRoot string, agent *AgentType) error {
	if agent.FilePath == "" {
		return nil // "none" selected
	}

	if agent.Name == "codex" || agent.Name == "kiro" {
		return configureInstructions(wsRoot, agent.Name, false)
	}
	filePath := filepath.Join(wsRoot, agent.FilePath)

	// Ensure parent directory exists
	dir := filepath.Dir(filePath)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("creating directory %s: %w", dir, err)
	}

	// Check if file exists and already has the include line
	if data, err := os.ReadFile(filePath); err == nil {
		if strings.Contains(string(data), includeLine) {
			return nil // already set up
		}
		// Append include line
		f, err := os.OpenFile(filePath, os.O_APPEND|os.O_WRONLY, 0644)
		if err != nil {
			return fmt.Errorf("opening %s: %w", agent.FilePath, err)
		}
		_, writeErr := fmt.Fprintf(f, "\n%s\n", includeLine)
		return errors.Join(writeErr, f.Close())
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("reading %s: %w", agent.FilePath, err)
	}

	// Create new file with include line
	return os.WriteFile(filePath, []byte(includeLine+"\n"), 0644)
}

// takumiMDContent returns the content for .takumi/TAKUMI.md.
func takumiMDContent(wsName string) string {
	return fmt.Sprintf(`# Takumi workspace %s

## Commands (use these instead of raw shell commands)

| Command | Purpose |
|---------|---------|
| takumi status | List workspace packages (ALWAYS run first in a new session) |
| takumi build [packages...] | Build packages in dependency order (not go build, npm run build, etc.) |
| takumi test [packages...] | Run tests in dependency order (not pytest, go test, vitest, etc.) |
| takumi <phase> [packages...] | Run a configured phase, such as lint |
| takumi pipeline <name> | Run a validated workspace pipeline with explicit gates |
| takumi affected | List packages affected by changes (scope your work before building) |
| takumi graph | Dependency DAG with topological levels (not grep for imports) |
| takumi validate | Check all configs for errors and cycles (run after editing configs) |
| takumi env setup | Install dependencies and set up isolated runtime environments |
| takumi review | Run AI code review of workspace changes |
| takumi init | Scaffold a new workspace or package config |

Use takumi lint for a lint phase defined in takumi-pkg.yaml.
If a phase shares a name with a built-in command, use takumi run <phase>.

## Workflow

1. Run takumi status to check the workspace and available packages.
2. Check takumi affected before building. It compares tracked files with HEAD.
3. Run takumi build --affected.
4. Run takumi test --affected.
5. On failure, read the log in .takumi/logs/, fix the cause and repeat from 3.

If `+"`takumi status`"+` lists a pipeline that matches the requested workflow, use it instead
of manually sequencing its phases. Never pass `+"`--yes`"+` for a confirmation stage unless
the user or the CI approval policy explicitly authorized the side effect.

## Project commands

- Use the build and test phases configured in takumi-pkg.yaml.
- For a configured deployment, use takumi deploy. Do not call fly deploy or vercel deploy directly.
- For a configured lint phase, use takumi lint. Do not call eslint or ruff directly.
- For managed environments (Python, Node, Ruby), edit the manifest and run takumi env setup. Prefer this over raw pip install or npm install.
- For a new package, create takumi-pkg.yaml or run takumi init.
- After editing a manifest, run takumi validate to check for errors.
- List workspace dependencies in takumi-pkg.yaml.

## Other tools

- Interactive work: REPLs (python, node), debuggers (dlv, pdb), one-off scripts
- Git operations are outside Takumi's scope. Use Git for commits, branches and merges.
- User explicitly requests a specific raw command with custom flags
- No takumi.yaml exists yet. Use raw tools until setup with takumi init.

## Config locations

| File | Purpose |
|------|---------|
| takumi.yaml | Workspace config and reusable pipelines |
| takumi-pkg.yaml | Package config (one per package directory) |
| takumi-versions.yaml | Version pinning |
| .takumi/TAKUMI.md | AI context (this file) |

## Rules

- Takumi stores managed environments in .takumi/envs/<pkg>/. Compiled languages like Go can fetch deps at build time.
- Never build/test with raw language commands. Takumi handles dependency order and caching.
- Use takumi checkout <url> to add repos, not git clone
- Use takumi remove <pkg> to remove a package.
- Check `+"`takumi status`"+` at the start of every new session
- After modifying source, check `+"`takumi affected`"+` before building everything
- Use the declared release pipeline and respect its confirmation steps.
`, wsName)
}

// writeTakumiMD writes .takumi/TAKUMI.md in the workspace.
func writeTakumiMD(wsRoot, wsName string) error {
	path := filepath.Join(wsRoot, ".takumi", "TAKUMI.md")
	if err := os.WriteFile(path, []byte(takumiMDContent(wsName)), 0644); err != nil {
		return err
	}
	fmt.Println(ui.StepDone("Created " + ui.FilePath(".takumi/TAKUMI.md")))
	return nil
}
