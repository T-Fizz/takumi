package executor

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tfitz/takumi/src/config"
)

func TestPhaseCachePolicy(t *testing.T) {
	for _, parallel := range []bool{false, true} {
		t.Run(map[bool]string{true: "parallel", false: "sequential"}[parallel], func(t *testing.T) {
			packages := map[string]*config.PackageConfig{}
			for _, name := range []string{"docs", "app", "other"} {
				packages[name] = config.DefaultPackageConfig(name)
			}
			packages["app"].Dependencies = []string{"docs"}
			packages["docs"].Phases["build"].Cache = new(false)
			packages["other"].Phases["build"].Cache = new(true)
			ws := setupTestWorkspace(t, packages)
			opts := RunOptions{Phase: "build", Parallel: parallel, Quiet: true}
			for i := range 2 {
				results, err := Run(ws, opts)
				require.NoError(t, err)
				require.Len(t, results, 3)
				for _, r := range results {
					require.Equal(t, i == 1 && r.Package == "other", r.CacheHit, r.Package)
				}
			}
			entries, err := os.ReadDir(filepath.Join(ws.Root, ".takumi", "cache"))
			require.NoError(t, err)
			require.Len(t, entries, 1)
			require.Equal(t, "other.build.json", entries[0].Name())
		})
	}
}

func TestNoCacheNeverWarmsCache(t *testing.T) {
	cfg := config.DefaultPackageConfig("app")
	cfg.Phases["test"].Cache = new(true)
	ws := setupTestWorkspace(t, map[string]*config.PackageConfig{"app": cfg})
	opts := RunOptions{Phase: "test", NoCache: true, Quiet: true}
	_, err := Run(ws, opts)
	require.NoError(t, err)
	require.NoDirExists(t, filepath.Join(ws.Root, ".takumi", "cache"))
	opts.NoCache = false
	for _, hit := range []bool{false, true} {
		result, err := Run(ws, opts)
		require.NoError(t, err)
		require.Equal(t, hit, result[0].CacheHit)
	}
	cfg.Phases["test"].Cache = new(false)
	key, n := PhaseCacheKey(ws, "app", opts, nil)
	require.Empty(t, key)
	require.Zero(t, n)
	results, err := Run(ws, opts)
	require.NoError(t, err)
	require.False(t, results[0].CacheHit)
}
