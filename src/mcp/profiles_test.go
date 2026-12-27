package mcp

import (
	"os"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const profileConfig = resourceWorkspace + `    agents:
      reader:
        tools: [takumi_status, takumi_roadmap]
        resources: [roadmap]
      runner:
        tools: [takumi_test_subscriptions]
`

func TestProfileEnforcesToolsAndResources(t *testing.T) {
	setupWorkspace(t)
	require.NoError(t, os.WriteFile("takumi.yaml", []byte(profileConfig), 0644))
	require.NoError(t, os.WriteFile("ROADMAP.md", []byte("read me"), 0644))
	require.NoError(t, os.WriteFile("takumi-pkg.yaml", []byte(customPackage), 0644))
	for _, profile := range []string{"", "unknown"} {
		_, err := NewWorkspaceServer(profile)
		require.Error(t, err)
	}
	require.Empty(t, NewServer().ListTools())
	reader, err := NewWorkspaceServer("reader")
	require.NoError(t, err)
	runner, err := NewWorkspaceServer("runner")
	require.NoError(t, err)
	require.Len(t, reader.ListTools(), 2)
	require.Len(t, runner.ListTools(), 1)
	require.NotNil(t, reader.GetTool("takumi_status"))
	text, failed := toolCall(t, reader, "takumi_roadmap", nil)
	require.False(t, failed)
	require.Contains(t, text, "ROADMAP.md")
	for _, name := range []string{"takumi_test", "takumi_build", "takumi_test_subscriptions"} {
		r := rpc(t, reader, "tools/call", map[string]any{"name": name, "arguments": map[string]any{"agent": "runner"}})
		require.NotNil(t, r["error"], name)
	}
	args := map[string]any{"uri": "takumi://workspace/roadmap"}
	require.NotNil(t, rpc(t, runner, "resources/read", args)["error"])
	require.Nil(t, rpc(t, reader, "resources/read", args)["error"])
	text, failed = toolCall(t, runner, "takumi_test_subscriptions", nil)
	require.False(t, failed)
	require.Contains(t, text, "tested")
}

func TestProfileValidation(t *testing.T) {
	setupWorkspace(t)
	require.NoError(t, os.WriteFile("ROADMAP.md", []byte("read me"), 0644))
	require.NoError(t, os.WriteFile("takumi-pkg.yaml", []byte(customPackage), 0644))
	for _, pair := range [][2]string{{"takumi_status", "takumi_typo"}, {"takumi_status", "takumi_roadmap"}, {"[roadmap]", "[missing]"}, {"reader:", "bad name:"}} {
		cfg := strings.Replace(profileConfig, pair[0], pair[1], 1)
		require.NoError(t, os.WriteFile("takumi.yaml", []byte(cfg), 0644))
		_, err := NewWorkspaceServer("runner")
		require.ErrorContains(t, err, "workspace.mcp.agents")
	}
}

func TestProfileParseErrorDoesNotGrantValidation(t *testing.T) {
	setupWorkspace(t)
	cfg := profileConfig + "      auditor:\n        tools: [takumi_validate, takumi_build]\n"
	require.NoError(t, os.WriteFile("takumi.yaml", []byte(cfg), 0644))
	require.NoError(t, os.WriteFile("ROADMAP.md", []byte("priorities"), 0644))
	require.NoError(t, os.WriteFile("takumi-pkg.yaml", []byte(customPackage), 0644))
	require.NoError(t, os.WriteFile("my-pkg/takumi-pkg.yaml", []byte("package: ["), 0644))

	reader, err := NewWorkspaceServer("reader")
	require.NoError(t, err)
	require.Empty(t, reader.ListTools())
	require.NotNil(t, rpc(t, reader, "tools/call", map[string]any{"name": "takumi_validate"})["error"])

	auditor, err := NewWorkspaceServer("auditor")
	require.NoError(t, err)
	require.Len(t, auditor.ListTools(), 1)
	text, failed := toolCall(t, auditor, "takumi_validate", nil)
	require.True(t, failed)
	require.Contains(t, text, "parse error")
	require.Contains(t, text, "my-pkg")
}
