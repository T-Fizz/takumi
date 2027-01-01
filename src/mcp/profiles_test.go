package mcp

import (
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
	writeFixture(t, "takumi.yaml", profileConfig)
	writeFixture(t, "ROADMAP.md", "read me")
	writeFixture(t, "takumi-pkg.yaml", customPackage)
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
	for _, name := range []string{"takumi_test", "takumi_build", "takumi_test_subscriptions", "takumi_env_setup", "takumi_env_clean"} {
		r := rpc(t, reader, "tools/call", map[string]any{"name": name, "arguments": map[string]any{"agent": "runner"}})
		require.NotNil(t, r.Error, name)
	}
	args := map[string]any{"uri": "takumi://workspace/roadmap"}
	require.NotNil(t, rpc(t, runner, "resources/read", args).Error)
	require.Nil(t, rpc(t, reader, "resources/read", args).Error)
	text, failed = toolCall(t, runner, "takumi_test_subscriptions", nil)
	require.False(t, failed)
	require.Contains(t, text, "tested")
}

func TestProfileValidation(t *testing.T) {
	setupWorkspace(t)
	writeFixture(t, "ROADMAP.md", "read me")
	writeFixture(t, "takumi-pkg.yaml", customPackage)
	tests := []struct{ name, original, replacement, want string }{
		{"unknown tool", "takumi_status", "takumi_typo", "unknown entry"},
		{"duplicate tool", "takumi_status", "takumi_roadmap", "duplicate entry"},
		{"unknown resource", "[roadmap]", "[missing]", "unknown entry"},
		{"invalid name", "reader:", "bad name:", "valid name"},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			cfg := strings.Replace(profileConfig, test.original, test.replacement, 1)
			writeFixture(t, "takumi.yaml", cfg)
			_, err := NewWorkspaceServer("runner")
			require.ErrorContains(t, err, "workspace.mcp.agents")
			require.ErrorContains(t, err, test.want)
		})
	}
}

func TestProfileParseErrorDoesNotGrantValidation(t *testing.T) {
	setupWorkspace(t)
	cfg := profileConfig + "      auditor:\n        tools: [takumi_validate, takumi_build]\n"
	writeFixture(t, "takumi.yaml", cfg)
	writeFixture(t, "ROADMAP.md", "priorities")
	writeFixture(t, "takumi-pkg.yaml", customPackage)
	writeFixture(t, "my-pkg/takumi-pkg.yaml", "package: [")

	reader, err := NewWorkspaceServer("reader")
	require.NoError(t, err)
	require.Empty(t, reader.ListTools())
	require.NotNil(t, rpc(t, reader, "tools/call", map[string]any{"name": "takumi_validate"}).Error)

	auditor, err := NewWorkspaceServer("auditor")
	require.NoError(t, err)
	require.Len(t, auditor.ListTools(), 1)
	text, failed := toolCall(t, auditor, "takumi_validate", nil)
	require.True(t, failed)
	require.Contains(t, text, "parse error")
	require.Contains(t, text, "my-pkg")
}
