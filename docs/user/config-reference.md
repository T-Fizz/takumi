# Takumi Config Reference

Replace the placeholders with values for your workspace.

## takumi.yaml (Workspace Config)

```yaml
workspace:
  name: <string>          # Workspace name
  ignore:                  # Directories to skip during package scan
    - vendor/
  sources:                 # Tracked git repos
    <name>:
      url: <string>        # Git clone URL
      branch: <string>     # Branch to track
      path: <string>       # Local path
  version-set:
    file: <string>         # Path to takumi-versions.yaml
  settings:
    parallel: <bool>       # Run independent packages in parallel
  ai:
    agent: <string>        # AI agent (claude, cursor, copilot, windsurf, cline, kiro, codex)
    instructions: <string> # Path to takumi-ai.yaml
  mcp:                     # Optional
    resources:
      roadmap:
        path: docs/ROADMAP.md
        description: Current priorities
    agents:                # Optional. Select with mcp serve --agent reader
      reader:
        tools: [takumi_status, takumi_roadmap]
        resources: [roadmap]
```

## takumi-pkg.yaml (Package Config)

```yaml
package:
  name: <string>           # Package name
  version: <string>        # Semver version
dependencies:              # Other takumi packages this depends on
  - <package-name>
runtime:                   # Optional: isolated runtime environment
  setup:                   # Commands to create the env
    - <command>
  env:                     # Env vars injected into all commands
    KEY: VALUE
phases:                    # Build phases
  build:
    pre: [<command>]
    commands: [<command>]
    post: [<command>]
  roadmap:                 # Example custom phase
    cache: false           # Optional. Defaults to true
    commands: ['echo "docs/ROADMAP.md"']
    mcp:                   # Optional. Expose as takumi_roadmap
      name: roadmap
      description: Print the roadmap path
      read_only: true      # Client hint
```

