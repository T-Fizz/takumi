package mcp

import (
	"context"
	"encoding/json"
	"os"
	"strings"
	"testing"

	"github.com/mark3labs/mcp-go/server"
	"github.com/stretchr/testify/require"
)

func rpc(t *testing.T, s *server.MCPServer, method string, params map[string]any) map[string]any {
	t.Helper()
	req, err := json.Marshal(map[string]any{"jsonrpc": "2.0", "id": 1, "method": method, "params": params})
	require.NoError(t, err)
	reply, err := json.Marshal(s.HandleMessage(context.Background(), req))
	require.NoError(t, err)
	var response map[string]any
	require.NoError(t, json.Unmarshal(reply, &response))
	return response
}

func toolCall(t *testing.T, s *server.MCPServer, name string, args map[string]any) (string, bool) {
	t.Helper()
	r := rpc(t, s, "tools/call", map[string]any{"name": name, "arguments": args})
	require.Nil(t, r["error"])
	result := r["result"].(map[string]any)
	text := result["content"].([]any)[0].(map[string]any)["text"].(string)
	return text, result["isError"] == true
}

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
	require.NoError(t, os.WriteFile("my-pkg/takumi-pkg.yaml", []byte(`package: {name: other, version: 1.0.0}
phases:
  roadmap:
    commands: ['touch unexpected']
`), 0644))
	require.NoError(t, os.WriteFile("takumi-pkg.yaml", []byte(customPackage), 0644))
	s, err := NewWorkspaceServer("")
	require.NoError(t, err)
	require.Len(t, s.ListTools(), 9)
	require.Nil(t, s.GetTool("takumi_deploy"))
	listing := rpc(t, s, "tools/list", map[string]any{})
	require.Nil(t, listing["error"])
	require.Equal(t, true, toolByName(t, listing, "takumi_roadmap")["annotations"].(map[string]any)["readOnlyHint"])
	require.Equal(t, false, toolByName(t, listing, "takumi_test_subscriptions")["annotations"].(map[string]any)["readOnlyHint"])
	for range 2 {
		text, failed := toolCall(t, s, "takumi_roadmap", nil)
		require.False(t, failed)
		require.Equal(t, "docs/ROADMAP.md\n", text)
	}
	for _, args := range []map[string]any{{"packages": "my-pkg"}, {"phase": "deploy"}, {"no_cache": "yes"}} {
		_, failed := toolCall(t, s, "takumi_roadmap", args)
		require.True(t, failed)
	}
	text, failed := toolCall(t, s, "takumi_test_subscriptions", nil)
	require.False(t, failed)
	require.Contains(t, text, "tested")
	text, failed = toolCall(t, s, "takumi_test_subscriptions", nil)
	require.False(t, failed)
	require.Contains(t, text, "Cached")
	text, failed = toolCall(t, s, "takumi_test_subscriptions", map[string]any{"no_cache": true})
	require.False(t, failed)
	require.Equal(t, "tested\n", text)
	text, failed = toolCall(t, s, "takumi_broken", nil)
	require.True(t, failed)
	require.Contains(t, text, "exit 7")
	require.Contains(t, text, "missing-invoice")
	require.NoFileExists(t, "deployed")
	require.NoFileExists(t, "my-pkg/unexpected")
}

func TestCustomToolWithoutOutputRunsEveryTime(t *testing.T) {
	setupWorkspace(t)
	// Keep the execution count outside hashed inputs so the first invocation
	// cannot invalidate its own cache entry.
	cfg := strings.Replace(customPackage, "echo docs/ROADMAP.md", "echo ran >> .takumi/invocations", 1)
	require.NoError(t, os.WriteFile("takumi-pkg.yaml", []byte(cfg), 0644))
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
	require.NoError(t, os.WriteFile("takumi-pkg.yaml", []byte(cfg), 0644))
	s, err := NewWorkspaceServer("")
	require.NoError(t, err)
	text, failed := toolCall(t, s, "takumi_roadmap", nil)
	require.False(t, failed)
	require.Contains(t, text, "output truncated")
	require.Less(t, len(text), 67000)
}

func toolByName(t *testing.T, listing map[string]any, name string) map[string]any {
	t.Helper()
	for _, item := range listing["result"].(map[string]any)["tools"].([]any) {
		if tool := item.(map[string]any); tool["name"] == name {
			return tool
		}
	}
	t.Fatalf("missing %s", name)
	return nil
}

func TestInvalidMCPTool(t *testing.T) {
	setupWorkspace(t)
	for _, name := range []string{"bad name", "status", "test_subscriptions", strings.Repeat("x", 58)} {
		require.NoError(t, os.WriteFile("takumi-pkg.yaml", []byte(strings.Replace(customPackage, "name: roadmap", "name: "+name, 1)), 0644))
		_, err := NewWorkspaceServer("")
		require.Error(t, err)
	}
}

func TestValidateMCPCrossPackageCollision(t *testing.T) {
	setupWorkspace(t)
	require.NoError(t, os.WriteFile("takumi-pkg.yaml", []byte(customPackage), 0644))
	s, err := NewWorkspaceServer("")
	require.NoError(t, err)
	other := strings.Replace(customPackage, "name: docs", "name: other", 1)
	require.NoError(t, os.WriteFile("my-pkg/takumi-pkg.yaml", []byte(other), 0644))
	text, failed := toolCall(t, s, "takumi_validate", nil)
	require.True(t, failed)
	require.Contains(t, text, "conflicts")
	_, err = NewWorkspaceServer("")
	require.ErrorContains(t, err, "conflicts")
	require.NoError(t, os.WriteFile("my-pkg/takumi-pkg.yaml", []byte(customPackage), 0644))
	s, err = NewWorkspaceServer("")
	require.NoError(t, err)
	require.Len(t, s.ListTools(), 1)
	text, failed = toolCall(t, s, "takumi_validate", nil)
	require.True(t, failed)
	require.Contains(t, text, "duplicate package")
}
