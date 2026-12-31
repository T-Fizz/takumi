package mcp

import (
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPhaseToolsRejectInvalidArgumentsBeforeExecution(t *testing.T) {
	setupWorkspace(t)
	writeFixture(t, "my-pkg/takumi-pkg.yaml", `package:
  name: my-pkg
  version: 1.0.0
phases:
  build:
    commands: ["echo build >> ../executed"]
  test:
    commands: ["echo test >> ../executed"]
`)
	s := NewServer()
	for _, tool := range []string{"takumi_build", "takumi_test"} {
		for _, tc := range []struct {
			name string
			args map[string]any
			want string
		}{
			{"array", map[string]any{"packages": []string{"my-pkg"}}, "packages"},
			{"null", map[string]any{"packages": nil}, "packages"},
			{"empty", map[string]any{"packages": ""}, "packages"},
			{"blank", map[string]any{"packages": " , "}, "packages"},
			{"unknown", map[string]any{"packages": "missing"}, "missing"},
			{"partial", map[string]any{"packages": "my-pkg, missing"}, "missing"},
			{"typo", map[string]any{"package": "my-pkg"}, "package"},
			{"unsupported ref", map[string]any{"since": "main"}, "since"},
			{"affected", map[string]any{"affected": "false"}, "affected"},
			{"cache", map[string]any{"no_cache": 1}, "no_cache"},
		} {
			t.Run(tool+"/"+tc.name, func(t *testing.T) {
				message, failed := toolCall(t, s, tool, tc.args)
				require.True(t, failed, message)
				require.Contains(t, message, tc.want)
				require.NoFileExists(t, "executed")
				require.NoDirExists(t, ".takumi/runs")
			})
		}
	}
}

func TestPhaseToolsKeepExplicitScope(t *testing.T) {
	setupWorkspaceWithDeps(t)
	s := NewServer()
	args := map[string]any{"packages": " lib ", "affected": false}
	for _, tc := range []struct{ noCache, cached bool }{
		{false, false}, // Cold build.
		{false, true},  // Reuse the first result.
		{true, false},  // Bypass a warm cache.
	} {
		args["no_cache"] = tc.noCache
		message, failed := toolCall(t, s, "takumi_build", args)
		require.False(t, failed, message)
		require.Contains(t, message, "lib:")
		require.NotContains(t, message, "api:")
		if tc.cached {
			require.Contains(t, message, "lib: cached")
		} else {
			require.NotContains(t, message, "lib: cached")
		}
	}
}

func TestAffectedOverridesExplicitPackages(t *testing.T) {
	setupGitWorkspace(t)
	message, failed := toolCall(t, NewServer(), "takumi_build", map[string]any{
		"packages": "lib",
		"affected": true,
	})
	require.False(t, failed, message)
	require.Contains(t, message, "No affected packages")
	require.NoDirExists(t, ".takumi/runs")
}
