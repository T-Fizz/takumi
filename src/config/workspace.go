// Package config handles parsing and validation of Takumi configuration files.
package config

import (
	"fmt"
	"os"
	"sort"

	"gopkg.in/yaml.v3"
)

// WorkspaceConfig represents the top-level takumi.yaml file.
type WorkspaceConfig struct {
	Workspace Workspace `yaml:"workspace"`
}

// Workspace defines workspace-level settings and metadata.
type Workspace struct {
	MCP        WorkspaceMCP        `yaml:"mcp,omitempty"`
	Name       string              `yaml:"name"`
	Ignore     []string            `yaml:"ignore,omitempty"`
	Sources    map[string]Source   `yaml:"sources,omitempty"`
	Pipelines  map[string]Pipeline `yaml:"pipelines,omitempty"`
	VersionSet VersionSetRef       `yaml:"version-set,omitempty"`
	Settings   WorkspaceSettings   `yaml:"settings"`
	AI         WorkspaceAIRef      `yaml:"ai,omitempty"`
}

// WorkspaceMCP declares the documents and access profiles available to the server.
type WorkspaceMCP struct {
	Resources map[string]MCPResource `yaml:"resources,omitempty"`
	Agents    map[string]MCPAgent    `yaml:"agents,omitempty"`
}

// MCPAgent allows only the listed MCP tool names and resource keys.
type MCPAgent struct {
	Tools     []string `yaml:"tools,omitempty"`
	Resources []string `yaml:"resources,omitempty"`
}

// MCPResource identifies a text file relative to the workspace root.
type MCPResource struct {
	Path        string `yaml:"path"`
	Description string `yaml:"description"`
}

// Pipeline defines a reusable DAG of package phase invocations.
type Pipeline struct {
	Description string                   `yaml:"description,omitempty"`
	Stages      map[string]PipelineStage `yaml:"stages"`
}

// PipelineStage invokes one phase, optionally for a package subset, after all
// named prerequisite stages have completed successfully.
type PipelineStage struct {
	Phase        string   `yaml:"phase"`
	Packages     []string `yaml:"packages,omitempty"`
	Arguments    []string `yaml:"arguments,omitempty"`
	Needs        []string `yaml:"needs,omitempty"`
	Confirmation string   `yaml:"confirmation,omitempty"`
	Cache        *bool    `yaml:"cache,omitempty"`
}

// PipelineOrder returns a deterministic topological ordering of stages.
func PipelineOrder(p Pipeline) ([]string, error) {
	indegree := make(map[string]int, len(p.Stages))
	dependents := make(map[string][]string, len(p.Stages))
	for name := range p.Stages {
		indegree[name] = 0
	}
	for name, stage := range p.Stages {
		seen := make(map[string]bool)
		for _, need := range stage.Needs {
			if _, exists := p.Stages[need]; !exists {
				return nil, fmt.Errorf("stage %q needs unknown stage %q", name, need)
			}
			if seen[need] {
				continue
			}
			seen[need] = true
			indegree[name]++
			dependents[need] = append(dependents[need], name)
		}
	}

	var ready []string
	for name, degree := range indegree {
		if degree == 0 {
			ready = append(ready, name)
		}
	}
	sort.Strings(ready)

	order := make([]string, 0, len(p.Stages))
	for len(ready) > 0 {
		name := ready[0]
		ready = ready[1:]
		order = append(order, name)
		for _, dependent := range dependents[name] {
			indegree[dependent]--
			if indegree[dependent] == 0 {
				ready = append(ready, dependent)
			}
		}
		sort.Strings(ready)
	}
	if len(order) != len(p.Stages) {
		return nil, fmt.Errorf("stage dependency cycle detected")
	}
	return order, nil
}

// Source tracks a git repository cloned into the workspace.
type Source struct {
	URL    string `yaml:"url"`
	Branch string `yaml:"branch"`
	Path   string `yaml:"path"`
}

// VersionSetRef points to the version-set file.
type VersionSetRef struct {
	File string `yaml:"file,omitempty"`
}

// WorkspaceSettings holds workspace-level build settings.
type WorkspaceSettings struct {
	Parallel bool `yaml:"parallel"`
}

// WorkspaceAIRef points to the AI instructions file and agent config.
type WorkspaceAIRef struct {
	Instructions string `yaml:"instructions,omitempty"`
	Agent        string `yaml:"agent,omitempty"`
}

// LoadWorkspaceConfig reads and parses a takumi.yaml file.
func LoadWorkspaceConfig(path string) (*WorkspaceConfig, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, fmt.Errorf("reading workspace config: %w", err)
	}

	var cfg WorkspaceConfig
	if err := decodeStrict(data, &cfg); err != nil {
		return nil, fmt.Errorf("parsing workspace config: %w", err)
	}

	return &cfg, nil
}

// DefaultWorkspaceConfig returns a minimal workspace config for takumi init.
func DefaultWorkspaceConfig(name string) *WorkspaceConfig {
	return &WorkspaceConfig{
		Workspace: Workspace{
			Name:      name,
			Ignore:    []string{"vendor/", "node_modules/", ".git/"},
			Sources:   make(map[string]Source),
			Pipelines: make(map[string]Pipeline),
			Settings: WorkspaceSettings{
				Parallel: true,
			},
		},
	}
}

// Marshal serializes the workspace config to YAML bytes.
func (c *WorkspaceConfig) Marshal() ([]byte, error) {
	return yaml.Marshal(c)
}

// SaveWorkspaceConfig writes the workspace config to the given path.
func SaveWorkspaceConfig(path string, cfg *WorkspaceConfig) error {
	data, err := cfg.Marshal()
	if err != nil {
		return fmt.Errorf("marshaling workspace config: %w", err)
	}
	if err := os.WriteFile(path, data, 0644); err != nil {
		return fmt.Errorf("writing workspace config: %w", err)
	}
	return nil
}
