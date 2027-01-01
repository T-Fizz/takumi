package mcp

import (
	"os"
	"strings"
	"testing"

	gomcp "github.com/mark3labs/mcp-go/mcp"
	"github.com/stretchr/testify/require"
)

const customPackage = `package: {name: docs, version: 1.0.0}
phases:
  roadmap:
    cache: false
    commands: ['echo docs/ROADMAP.md']
    mcp: {name: roadmap, description: Show roadmap, read_only: true}
  test:subscriptions:
    commands: ['echo tested']
    mcp: {name: test_subscriptions, description: Run subscription tests}
  broken:
    commands: ['echo missing-invoice >&2 && exit 7']
    mcp: {name: broken, description: Simulate failure}
  deploy:
    commands: ['touch deployed']
`

func TestCustomMCPTools(t *testing.T) {
	setupWorkspace(t)
	writeFixture(t, "my-pkg/takumi-pkg.yaml", `package: {name: other, version: 1.0.0}
phases:
  roadmap:
    commands: ['touch unexpected']
`)
	writeFixture(t, "takumi-pkg.yaml", customPackage)
	s, err := NewWorkspaceServer("")
	require.NoError(t, err)
	require.Len(t, s.ListTools(), 11)
	require.Nil(t, s.GetTool("takumi_deploy"))
	listing := rpc(t, s, "tools/list", map[string]any{})
	require.Nil(t, listing.Error)
	hints := make(map[string]gomcp.ToolAnnotation)
	for _, tool := range listing.Result.Tools {
		hints[tool.Name] = tool.Annotations
	}
	require.Equal(t, new(true), hints["takumi_roadmap"].ReadOnlyHint)
	require.Equal(t, new(false), hints["takumi_roadmap"].DestructiveHint)
	require.Equal(t, new(false), hints["takumi_test_subscriptions"].ReadOnlyHint)
	require.Equal(t, new(true), hints["takumi_test_subscriptions"].DestructiveHint)

	for range 2 {
		text, failed := toolCall(t, s, "takumi_roadmap", nil)
		require.False(t, failed)
		require.Equal(t, "docs/ROADMAP.md\n", text)
	}
	require.NoFileExists(t, "my-pkg/unexpected")
}

func TestCustomToolRejectsExtraArguments(t *testing.T) {
	setupWorkspace(t)
	writeFixture(t, "takumi-pkg.yaml", customPackage)
	s, err := NewWorkspaceServer("")
	require.NoError(t, err)

	for _, args := range []map[string]any{
		{"packages": "my-pkg"},
		{"phase": "deploy"},
		{"no_cache": "yes"},
		{"no_cache": true, "phase": "deploy"},
	} {
		_, failed := toolCall(t, s, "takumi_roadmap", args)
		require.True(t, failed)
	}
	require.NoFileExists(t, "deployed")
}

func TestCustomToolCacheOverride(t *testing.T) {
	setupWorkspace(t)
	writeFixture(t, "takumi-pkg.yaml", customPackage)
	s, err := NewWorkspaceServer("")
	require.NoError(t, err)

	text, failed := toolCall(t, s, "takumi_test_subscriptions", nil)
	require.False(t, failed)
	require.Contains(t, text, "tested")
	text, failed = toolCall(t, s, "takumi_test_subscriptions", nil)
	require.False(t, failed)
	require.Contains(t, text, "Cached")
	text, failed = toolCall(t, s, "takumi_test_subscriptions", map[string]any{"no_cache": true})
	require.False(t, failed)
	require.Equal(t, "tested\n", text)
	text, failed = toolCall(t, s, "takumi_test_subscriptions", nil)
	require.False(t, failed)
	require.Contains(t, text, "Cached")
}

func TestCustomToolReportsStderrAndExitCode(t *testing.T) {
	setupWorkspace(t)
	writeFixture(t, "takumi-pkg.yaml", customPackage)
	s, err := NewWorkspaceServer("")
	require.NoError(t, err)

	text, failed := toolCall(t, s, "takumi_broken", nil)
	require.True(t, failed)
	require.Contains(t, text, "exit 7")
	require.Contains(t, text, "missing-invoice")
}

func TestCustomToolWithoutOutputRunsEveryTime(t *testing.T) {
	setupWorkspace(t)
	// Keep the execution count outside hashed inputs so the first invocation
	// cannot invalidate its own cache entry.
	cfg := strings.Replace(customPackage, "echo docs/ROADMAP.md", "echo ran >> .takumi/invocations", 1)
	writeFixture(t, "takumi-pkg.yaml", cfg)
	s, err := NewWorkspaceServer("")
	require.NoError(t, err)
	for range 2 {
		text, failed := toolCall(t, s, "takumi_roadmap", nil)
		require.False(t, failed)
		require.Contains(t, text, "completed")
	}
	data, err := os.ReadFile(".takumi/invocations")
	require.NoError(t, err)
	require.Equal(t, "ran\nran\n", string(data))
}

func TestCustomToolBoundsOutput(t *testing.T) {
	setupWorkspace(t)
	cfg := strings.Replace(customPackage, "echo docs/ROADMAP.md", "printf %070000d 0", 1)
	writeFixture(t, "takumi-pkg.yaml", cfg)
	s, err := NewWorkspaceServer("")
	require.NoError(t, err)
	text, failed := toolCall(t, s, "takumi_roadmap", nil)
	require.False(t, failed)
	require.Contains(t, text, "output truncated")
	output, _, found := strings.Cut(text, "\n... output truncated")
	require.True(t, found)
	require.Len(t, output, 64*1024)
}

func TestInvalidMCPTool(t *testing.T) {
	setupWorkspace(t)
	for _, name := range []string{"bad name", "status", "test_subscriptions", strings.Repeat("x", 58)} {
		writeFixture(t, "takumi-pkg.yaml", strings.Replace(customPackage, "name: roadmap", "name: "+name, 1))
		_, err := NewWorkspaceServer("")
		require.Error(t, err)
	}
}

func TestValidateMCPCrossPackageCollision(t *testing.T) {
	setupWorkspace(t)
	writeFixture(t, "takumi-pkg.yaml", customPackage)
	s, err := NewWorkspaceServer("")
	require.NoError(t, err)
	other := strings.Replace(customPackage, "name: docs", "name: other", 1)
	writeFixture(t, "my-pkg/takumi-pkg.yaml", other)
	text, failed := toolCall(t, s, "takumi_validate", nil)
	require.True(t, failed)
	require.Contains(t, text, "conflicts")
	_, err = NewWorkspaceServer("")
	require.ErrorContains(t, err, "conflicts")
	writeFixture(t, "my-pkg/takumi-pkg.yaml", customPackage)
	s, err = NewWorkspaceServer("")
	require.NoError(t, err)
	require.Len(t, s.ListTools(), 1)
	text, failed = toolCall(t, s, "takumi_validate", nil)
	require.True(t, failed)
	require.Contains(t, text, "duplicate package")
}

func TestCustomToolRejectsChangedManifest(t *testing.T) {
	setupWorkspace(t)
	writeFixture(t, "takumi-pkg.yaml", customPackage)
	s, err := NewWorkspaceServer("")
	require.NoError(t, err)

	// A long-lived server must not cache the old command under the new manifest.
	updated := strings.Replace(customPackage, "echo tested", "echo updated", 1)
	writeFixture(t, "takumi-pkg.yaml", updated)
	text, failed := toolCall(t, s, "takumi_test_subscriptions", nil)
	require.True(t, failed, text)
	require.Contains(t, text, "restart")
	require.NoFileExists(t, ".takumi/cache/docs.test:subscriptions.json")

	restarted, err := NewWorkspaceServer("")
	require.NoError(t, err)
	text, failed = toolCall(t, restarted, "takumi_test_subscriptions", nil)
	require.False(t, failed, text)
	require.Equal(t, "updated\n", text)
}

func TestCustomToolRejectsBlankCommand(t *testing.T) {
	setupWorkspace(t)
	cfg := strings.Replace(customPackage, "echo docs/ROADMAP.md", " ", 1)
	writeFixture(t, "takumi-pkg.yaml", cfg)
	_, err := NewWorkspaceServer("")
	require.ErrorContains(t, err, "phases.roadmap: commands[0] cannot be blank")
}

func TestCustomToolTracksDependencyChanges(t *testing.T) {
	setupWorkspace(t)
	writeFixture(t, "takumi-pkg.yaml", "package: {name: core, version: 1.0.0}\n")
	writeFixture(t, "my-pkg/takumi-pkg.yaml", customPackage+"dependencies: [core]\n")
	s, err := NewWorkspaceServer("")
	require.NoError(t, err)

	for _, version := range []string{"first", "second"} {
		writeFixture(t, "input.txt", version)
		text, failed := toolCall(t, s, "takumi_test_subscriptions", nil)
		require.False(t, failed, text)
		require.Equal(t, "tested\n", text)
		text, failed = toolCall(t, s, "takumi_test_subscriptions", nil)
		require.False(t, failed, text)
		require.Contains(t, text, "Cached")
	}
}
