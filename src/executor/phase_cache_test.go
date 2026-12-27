package executor

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
)

func TestPhaseCachePolicy(t *testing.T) {
	for _, mode := range []string{"sequential", "parallel"} {
		t.Run(mode, func(t *testing.T) {
			ws := cacheWorkspace(t)
			core := ws.Packages["core"]
			core.Config.Phases["build"].Cache = new(false)
			savePackage(t, core)

			opts := RunOptions{
				Phase:    "build",
				Parallel: mode == "parallel",
				Packages: []string{"core", "lib", "app", "other"},
			}
			checkCache(t, ws.Root, opts)
			checkCache(t, ws.Root, opts, "other")

			// The disabled phase also prevents reuse when only app is selected.
			opts.Packages = []string{"app", "other"}
			checkCache(t, ws.Root, opts, "other")
			checkCache(t, ws.Root, opts, "other")
			entries, err := os.ReadDir(filepath.Join(ws.Root, ".takumi", "cache"))
			require.NoError(t, err)
			require.Len(t, entries, 1)
			require.Equal(t, "other.build.json", entries[0].Name())
		})
	}
}

func TestNoCacheIsOneRunOnly(t *testing.T) {
	ws := cacheWorkspace(t)
	app := ws.Packages["app"]
	app.Config.Phases["build"].Cache = new(true)
	savePackage(t, app)
	normal := RunOptions{Phase: "build", Packages: []string{"app"}}
	fresh := normal
	fresh.NoCache = true
	entry := filepath.Join(ws.Root, ".takumi/cache/app.build.json")

	checkCache(t, ws.Root, fresh)
	require.NoFileExists(t, entry)
	checkCache(t, ws.Root, normal)
	checkCache(t, ws.Root, normal, "app")
	before, err := os.ReadFile(entry)
	require.NoError(t, err)

	checkCache(t, ws.Root, fresh)
	after, err := os.ReadFile(entry)
	require.NoError(t, err)
	require.Equal(t, before, after)
	checkCache(t, ws.Root, normal, "app")

	// A forced run after a change must not prime the next ordinary build.
	require.NoError(t, os.WriteFile(filepath.Join(app.Dir, "main.go"), []byte("v2"), 0644))
	checkCache(t, ws.Root, fresh)
	checkCache(t, ws.Root, normal)
	checkCache(t, ws.Root, normal, "app")
}

func TestBypassSkipsHashingAndLookup(t *testing.T) {
	for _, reason := range []string{"flag", "manifest"} {
		t.Run(reason, func(t *testing.T) {
			ws := cacheWorkspace(t)
			opts := RunOptions{Phase: "build", NoCache: reason == "flag"}
			if reason == "manifest" {
				ws.Packages["app"].Config.Phases["build"].Cache = new(false)
			}
			plan, err := PlanPhase(ws, opts)
			require.NoError(t, err)
			plan.keys["lib"] = func() CacheStatus {
				t.Fatal("disabled phase tried to hash a dependency")
				return CacheStatus{}
			}
			plan.store = nil // any lookup would panic
			status := plan.Lookup("app")
			require.False(t, status.Hit)
			require.Empty(t, status.Key)
			require.Zero(t, status.FileCount)
		})
	}
}

func TestFailedPhaseIsNeverCached(t *testing.T) {
	ws := cacheWorkspace(t)
	app := ws.Packages["app"]
	app.Config.Phases["build"].Commands = []string{"exit 7"}
	savePackage(t, app)
	opts := RunOptions{Phase: "build", Packages: []string{"app"}, Quiet: true}
	for range 2 {
		results, err := Run(ws, opts)
		require.Error(t, err)
		require.Len(t, results, 1)
		require.False(t, results[0].CacheHit)
		require.Equal(t, 7, results[0].ExitCode)
	}
	require.NoFileExists(t, filepath.Join(ws.Root, ".takumi/cache/app.build.json"))
}

func TestCacheErrorIdentifiesTransitiveInput(t *testing.T) {
	ws := cacheWorkspace(t)
	require.NoError(t, os.Remove(filepath.Join(ws.Root, "core/takumi-pkg.yaml")))
	plan, err := PlanPhase(ws, RunOptions{Phase: "build"})
	require.NoError(t, err)

	status := plan.Lookup("app")
	require.ErrorIs(t, status.Err, os.ErrNotExist)
	require.Contains(t, status.Reason, "lib")
	require.Contains(t, status.Reason, "core")
	require.Empty(t, status.Key)
	require.False(t, status.Hit)
}

func TestRunPreservesCommandAndSummaryFailures(t *testing.T) {
	ws := cacheWorkspace(t)
	ws.Packages["app"].Config.Phases["build"].Commands = []string{"exit 7"}
	require.NoError(t, os.WriteFile(filepath.Join(ws.Root, ".takumi/runs"), []byte("blocked"), 0644))
	results, err := Run(ws, RunOptions{Phase: "build", Packages: []string{"app"}, NoCache: true})
	require.ErrorContains(t, err, "writing run summary")
	require.ErrorContains(t, err, "exit status 7")
	require.Len(t, results, 1)
	require.ErrorIs(t, err, results[0].Error)
	require.Equal(t, 7, results[0].ExitCode)
}
