# Architecture Diagrams

## System Overview

```mermaid
graph TB
    subgraph User["User / AI Agent"]
        CLI_USER["Terminal<br/><code>takumi build</code>"]
        MCP_CLIENT["AI Agent<br/>(Claude, Cursor, etc.)"]
    end

    subgraph Entry["Entry Points"]
        MAIN["cmd/takumi<br/>main.go"]
        MCP_STDIO["MCP Server<br/>stdio transport"]
    end

    CLI_USER --> MAIN
    MCP_CLIENT -->|"Model Context Protocol"| MCP_STDIO

    MAIN --> CLI
    MCP_STDIO --> MCP

    subgraph Core["Core Packages"]
        direction TB

        CLI["cli<br/>Cobra command tree<br/>+ dynamic phase registration"]
        MCP["mcp<br/>Built-in tools, custom<br/>phases and resources"]

        WS["workspace<br/>Detection, package<br/>discovery, git integration"]
        CFG["config<br/>YAML parsing<br/>+ validation"]

        EXEC["executor<br/>Phase execution engine<br/>parallelism + caching"]
        GRAPH["graph<br/>Dependency DAG<br/>topological sort"]
        CACHE["cache<br/>Content-addressed<br/>SHA-256 keys"]

        AGENT_PKG["agent<br/>Multi-turn LLM loop<br/>tool calling"]
        UI["ui<br/>Terminal styling<br/>+ logging"]
    end

    CLI --> WS
    CLI --> EXEC
    CLI --> GRAPH
    CLI --> CACHE
    CLI --> CFG
    CLI --> AGENT_PKG
    CLI --> UI
    CLI --> MCP

    MCP --> WS
    MCP --> EXEC
    MCP --> GRAPH
    MCP --> CFG

    WS --> CFG
    EXEC --> CACHE
    EXEC --> GRAPH
    EXEC --> WS
    EXEC --> UI

    subgraph External["External Systems"]
        GIT["Git<br/>diff, clone, pull"]
        ANTHROPIC["Anthropic API<br/>Claude models"]
        OPENAI["OpenAI API<br/>GPT models"]
        SHELL["Shell<br/>sh -c commands"]
    end

    WS -->|"exec git diff"| GIT
    AGENT_PKG -->|"HTTP REST"| ANTHROPIC
    AGENT_PKG -->|"HTTP REST"| OPENAI
    EXEC -->|"exec sh -c"| SHELL

    subgraph Files["Workspace Files"]
        direction LR
        TYAML["takumi.yaml<br/>workspace config"]
        TPKG["takumi-pkg.yaml<br/>package config<br/>(one per package)"]
        TVER["takumi-versions.yaml<br/>version pinning"]
        TAKUMI_DIR[".takumi/<br/>cache/ logs/ envs/<br/>metrics.json<br/>TAKUMI.md"]
    end

    CFG -.->|"parse"| TYAML
    CFG -.->|"parse"| TPKG
    CFG -.->|"parse"| TVER
    EXEC -.->|"read/write"| TAKUMI_DIR
    CACHE -.->|"read/write"| TAKUMI_DIR

    classDef entry fill:#4a9eff,stroke:#2d7cd6,color:#fff
    classDef core fill:#2d2d2d,stroke:#555,color:#fff
    classDef external fill:#e85d04,stroke:#c44d03,color:#fff
    classDef files fill:#40916c,stroke:#2d6a4f,color:#fff
    classDef user fill:#7b2cbf,stroke:#5a189a,color:#fff

    class MAIN,MCP_STDIO entry
    class CLI,MCP,WS,CFG,EXEC,GRAPH,CACHE,AGENT_PKG,UI core
    class GIT,ANTHROPIC,OPENAI,SHELL external
    class TYAML,TPKG,TVER,TAKUMI_DIR files
    class CLI_USER,MCP_CLIENT user
```

## Phase execution

`takumi build` and `takumi test` run built-in phases. Takumi also registers phases from package manifests. A custom phase named `lint` can run as `takumi lint` or `takumi run lint`.

```mermaid
flowchart TD
    Load["Load workspace and select packages"] --> Plan["Sort the dependency graph"]
    Plan --> Level["Start a dependency level"]
    Level --> Package["For each selected package with this phase"]
    Package --> Cache{"Cache enabled and inputs available?"}
    Cache -->|yes| Match{"Keys match?"}
    Cache -->|no| Run["Run pre, commands and post"]
    Match -->|yes| Done["Collect result"]
    Match -->|no| Run
    Run --> Success{"Succeeded?"}
    Success -->|yes| Save["Store result if cacheable"]
    Save --> Done
    Success -->|no| Done
    Done --> Wait["Wait for all packages in the level"]
    Wait --> Next{"Level passed and more work remains?"}
    Next -->|yes| Level
    Next -->|no| Summary["Write run summary"]
```

## Cache keys

```mermaid
flowchart TD
    Version["Takumi version and platform"] --> Workspace["Workspace key"]
    Settings["Workspace manifest and version set"] --> Workspace
    Files["Package manifest and source files"] --> Package["Package key"]
    Command["Phase and arguments"] --> Package
    Dependencies["Dependency keys"] --> Package
    Workspace --> Key["Stored key"]
    Package --> Key
```

## Package Dependency DAG Example

```mermaid
graph TD
    subgraph Level 0
        LIB["lib<br/>build, test"]
        SHARED["shared<br/>build, test, lint"]
    end

    subgraph Level 1
        API["api<br/>build, test, deploy"]
        WORKER["worker<br/>build, test"]
    end

    subgraph Level 2
        GATEWAY["gateway<br/>build, test, deploy"]
    end

    LIB --> API
    LIB --> WORKER
    SHARED --> API
    SHARED --> GATEWAY
    API --> GATEWAY

    classDef l0 fill:#2d6a4f,stroke:#1b4332,color:#fff
    classDef l1 fill:#40916c,stroke:#2d6a4f,color:#fff
    classDef l2 fill:#52b788,stroke:#40916c,color:#fff

    class LIB,SHARED l0
    class API,WORKER l1
    class GATEWAY l2
```

## MCP tool call

This example shows a build with a cache miss. The server reads the workspace from its working directory.

```mermaid
sequenceDiagram
    participant Client
    participant Server as MCP server
    participant Workspace
    participant Executor
    Client->>Server: tools/list
    Server-->>Client: Tools allowed by the selected profile
    Client->>Server: Call takumi_build for api
    Server->>Workspace: Load current packages and dependencies
    Workspace-->>Server: Workspace info
    Server->>Executor: Run build for api
    Executor->>Executor: Check inputs, run commands and write log
    Executor-->>Server: Package results
    Server-->>Client: Build summary and log paths
```
