package cli

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tfitz/takumi/src/executor"
	"github.com/tfitz/takumi/src/workspace"
)

func TestDryRunMatchesTargetedBuild(t *testing.T) {
	root := t.TempDir()
	setupWorkspaceWithPackages(t, root)
	ws, err := workspace.Load(root)
	require.NoError(t, err)
	opts := executor.RunOptions{Phase: "build", Packages: []string{"svc-b"}, Quiet: true}
	check := func(wantHit bool) {
		t.Helper()
		preview := captureStdout(t, func() {
			require.NoError(t, printDryRun(ws, opts))
		})
		require.NotContains(t, preview, "svc-a")
		if wantHit {
			require.Contains(t, preview, "cached")
		} else {
			require.Contains(t, preview, "will run")
		}
		results, err := executor.Run(ws, opts)
		require.NoError(t, err)
		require.Len(t, results, 1)
		require.Equal(t, wantHit, results[0].CacheHit)
	}
	check(false)
	check(true)
	require.NoError(t, os.WriteFile(filepath.Join(root, "svc-a/input"), []byte("changed"), 0644))
	check(false)
	check(true)

	opts.NoCache = true
	check(false)
	opts.NoCache = false
	check(true)

	opts.Arguments = []string{"--fresh"}
	check(false)
	check(true)
}
