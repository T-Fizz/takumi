package mcp

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

const runtimeManifest = `package: {name: lib, version: 1.0.0}
phases:
  build:
    commands: ['echo built']
runtime:
  setup:
    - mkdir -p "{{env_dir}}"
    - echo ready > "{{env_dir}}/marker"
`

func TestEnvironmentLifecycle(t *testing.T) {
	setupWorkspaceWithDeps(t)
	writeFixture(t, "lib/takumi-pkg.yaml", runtimeManifest)
	require.NoError(t, os.Mkdir("unrelated", 0755))
	writeFixture(t, "unrelated/takumi-pkg.yaml", `package: {name: unrelated, version: 1.0.0}
phases:
  build: {commands: ['echo other']}
`)
	s, err := NewWorkspaceServer("")
	require.NoError(t, err)
	call := func(tool string, args map[string]any) string {
		t.Helper()
		msg, failed := toolCall(t, s, tool, args)
		require.False(t, failed, msg)
		return msg
	}
	preview := map[string]any{"package": "lib"}
	apply := map[string]any{"package": "lib", "confirm": true}
	require.Contains(t, call("takumi_status", nil), "runtime: setup available")
	call("takumi_build", nil)
	require.Contains(t, call("takumi_env_setup", preview), "mkdir -p")
	require.NoDirExists(t, ".takumi/envs")
	require.Contains(t, call("takumi_build", nil), "3 cached")
	require.Contains(t, call("takumi_env_setup", apply), "Completed 2")
	require.FileExists(t, ".takumi/envs/lib/marker")
	require.Contains(t, call("takumi_status", nil), "runtime: directory present")
	checkRebuild := func() {
		t.Helper()
		msg := call("takumi_build", nil)
		require.Contains(t, msg, "2 passed, 1 cached")
		require.Contains(t, msg, "unrelated: cached")
	}
	checkRebuild()
	require.NoError(t, os.Mkdir(".takumi/envs/api", 0755))
	require.Contains(t, call("takumi_env_clean", preview), filepath.Join("envs", "lib"))
	require.FileExists(t, ".takumi/envs/lib/marker")
	require.Contains(t, call("takumi_build", nil), "3 cached")
	require.Contains(t, call("takumi_env_clean", apply), "Removed")
	require.NoDirExists(t, ".takumi/envs/lib")
	require.DirExists(t, ".takumi/envs/api")
	require.FileExists(t, "lib/takumi-pkg.yaml")
	checkRebuild()
	require.Contains(t, call("takumi_env_clean", apply), "No environment")
	require.Contains(t, call("takumi_build", nil), "3 cached")
}

func TestEnvironmentRejectsUnsafeRequests(t *testing.T) {
	setupWorkspaceWithDeps(t)
	writeFixture(t, "lib/takumi-pkg.yaml", runtimeManifest)
	s := NewServer()
	for _, tool := range []string{"takumi_env_setup", "takumi_env_clean"} {
		for _, args := range []map[string]any{
			nil, {"package": false}, {"package": ""}, {"package": "lib,api"}, {"package": "../lib"}, {"package": "unknown"},
			{"package": "lib", "confirm": "true"}, {"package": "lib", "confirm": nil},
			{"package": "lib", "confirm": true, "command": "touch unexpected"},
		} {
			msg, failed := toolCall(t, s, tool, args)
			require.True(t, failed, "%s %v: %s", tool, args, msg)
		}
	}
	require.NoDirExists(t, ".takumi/envs")
	require.NoFileExists(t, "unexpected")
	msg, failed := toolCall(t, s, "takumi_env_setup", map[string]any{"package": "api", "confirm": true})
	require.True(t, failed, msg)
	require.Contains(t, msg, "runtime.setup")
	writeFixture(t, "lib/takumi-pkg.yaml", runtimeManifest+"    - touch unexpected\n")
	for _, tool := range []string{"takumi_env_setup", "takumi_env_clean"} {
		msg, failed := toolCall(t, s, tool, map[string]any{"package": "lib", "confirm": true})
		require.True(t, failed, msg)
		require.Contains(t, msg, "manifest changed")
	}
	require.NoDirExists(t, ".takumi/envs")
}

func TestSetupStopsAtFailureAndDropsOldCache(t *testing.T) {
	setupWorkspaceWithDeps(t)
	writeFixture(t, "lib/takumi-pkg.yaml", runtimeManifest+`    - echo private-output >&2 && exit 7
    - touch should-not-run
`)
	s := NewServer()
	msg, failed := toolCall(t, s, "takumi_build", nil)
	require.False(t, failed, msg)
	msg, failed = toolCall(t, s, "takumi_env_setup", map[string]any{"package": "lib", "confirm": true})
	require.True(t, failed, msg)
	require.Contains(t, msg, "command 3")
	require.Contains(t, msg, "exit status 7")
	require.NotContains(t, msg, "private-output")
	require.NoFileExists(t, "lib/should-not-run")
	require.NoFileExists(t, ".takumi/cache/lib.build.json")
	require.NoFileExists(t, ".takumi/cache/api.build.json")
}

func TestEnvironmentRefusesRedirectedDirectories(t *testing.T) {
	for _, path := range []string{".takumi/envs", ".takumi/envs/lib", ".takumi/cache"} {
		t.Run(path, func(t *testing.T) {
			setupWorkspaceWithDeps(t)
			writeFixture(t, "lib/takumi-pkg.yaml", runtimeManifest)
			s := NewServer()
			outside := t.TempDir()
			require.NoError(t, os.MkdirAll(filepath.Dir(path), 0755))
			require.NoError(t, os.Symlink(outside, path))
			if path == ".takumi/cache" {
				require.NoError(t, os.MkdirAll(".takumi/envs/lib", 0755))
			}
			for _, tool := range []string{"takumi_env_setup", "takumi_env_clean"} {
				msg, failed := toolCall(t, s, tool, map[string]any{"package": "lib", "confirm": true})
				require.True(t, failed, msg)
			}
			files, err := os.ReadDir(outside)
			require.NoError(t, err)
			require.Empty(t, files)
		})
	}
}
