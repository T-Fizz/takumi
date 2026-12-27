package executor

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tfitz/takumi/src/cache"
	"github.com/tfitz/takumi/src/config"
	"github.com/tfitz/takumi/src/workspace"
)

// app -> lib -> core. The fourth package has no dependencies.
func cacheWorkspace(t *testing.T) *workspace.Info {
	t.Helper()
	packages := map[string]*config.PackageConfig{}
	for _, name := range []string{"app", "lib", "core", "other"} {
		cfg := config.DefaultPackageConfig(name)
		cfg.Phases["build"].Commands = []string{"echo " + name}
		packages[name] = cfg
	}
	packages["app"].Dependencies = []string{"lib"}
	packages["lib"].Dependencies = []string{"core"}
	return setupTestWorkspace(t, packages)
}

func savePackage(t *testing.T, pkg *workspace.DiscoveredPkg) {
	t.Helper()
	data, err := pkg.Config.Marshal()
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(filepath.Join(pkg.Dir, workspace.PackageFile), data, 0644))
}

// Reload manifests just as a new CLI invocation does. Verify actual command
// output as well as the cache flag so a silently skipped phase fails the test.
func checkCache(t *testing.T, root string, opts RunOptions, wantHits ...string) {
	t.Helper()
	ws, err := workspace.Load(root)
	require.NoError(t, err)
	require.Empty(t, ws.ParseErrors)
	opts.CaptureOutput = true
	results, err := Run(ws, opts)
	require.NoError(t, err)
	var hits, selected []string
	for _, result := range results {
		selected = append(selected, result.Package)
		if result.CacheHit {
			require.Empty(t, result.Output)
			hits = append(hits, result.Package)
		} else {
			require.Equal(t, result.Package+"\n", result.Output)
		}
	}
	require.ElementsMatch(t, opts.Packages, selected, "selected packages")
	require.ElementsMatch(t, wantHits, hits, "cache hits")
}

func TestCacheInvalidation(t *testing.T) {
	all := []string{"core", "lib", "app", "other"}
	tests := []struct {
		name, path, replacement string
		hits                    []string
	}{
		{"leaf source", "app/main.go", "changed", []string{"core", "lib", "other"}},
		{"direct source", "lib/main.go", "changed", []string{"core", "other"}},
		{"transitive source", "core/main.go", "changed", []string{"other"}},
		{"new lockfile", "core/go.sum", "example v2", []string{"other"}},
		{"workspace settings", "takumi.yaml", "workspace: {name: updated}", nil},
		{"workspace version pins", "takumi-versions.yaml", "version-set: {packages: {core: 2.0.0}}", nil},
		{"ignored input", "core/vendor/ignored.go", "ignored", all},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ws := cacheWorkspace(t)
			opts := RunOptions{Phase: "build", Packages: all, Parallel: true}
			checkCache(t, ws.Root, opts)
			checkCache(t, ws.Root, opts, all...)
			path := filepath.Join(ws.Root, test.path)
			require.NoError(t, os.MkdirAll(filepath.Dir(path), 0755))
			require.NoError(t, os.WriteFile(path, []byte(test.replacement), 0644))
			checkCache(t, ws.Root, opts, test.hits...)
			checkCache(t, ws.Root, opts, all...)
		})
	}
}

func TestTargetedCacheFollowsDependencyGraph(t *testing.T) {
	tests := []struct {
		name   string
		change func(*config.PackageConfig)
	}{
		{"remove edge", func(lib *config.PackageConfig) { lib.Dependencies = nil }},
		{"add edge", func(lib *config.PackageConfig) { lib.Dependencies = []string{"core", "other"} }},
		{"rewire edge", func(lib *config.PackageConfig) { lib.Dependencies = []string{"other"} }},
		{"upgrade version", func(lib *config.PackageConfig) { lib.Package.Version = "2.0.0" }},
		{"change command", func(lib *config.PackageConfig) { lib.Phases["build"].Commands = []string{"echo new"} }},
		{"change runtime", func(lib *config.PackageConfig) { lib.Runtime = &config.Runtime{Env: map[string]string{"MODE": "test"}} }},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			ws := cacheWorkspace(t)
			opts := RunOptions{Phase: "build", Packages: []string{"app", "other"}}
			checkCache(t, ws.Root, opts)
			checkCache(t, ws.Root, opts, "app", "other")

			lib := ws.Packages["lib"]
			test.change(lib.Config)
			savePackage(t, lib)

			checkCache(t, ws.Root, opts, "other")
			checkCache(t, ws.Root, opts, "app", "other")
			require.NoFileExists(t, filepath.Join(ws.Root, ".takumi/cache/lib.build.json"))
		})
	}
}

func TestTargetedCacheTracksSourceOnlyDependency(t *testing.T) {
	ws := cacheWorkspace(t)
	core := ws.Packages["core"]
	delete(core.Config.Phases, "build")
	savePackage(t, core)
	opts := RunOptions{Phase: "build", Packages: []string{"app", "other"}}
	checkCache(t, ws.Root, opts)
	checkCache(t, ws.Root, opts, "app", "other")
	require.NoError(t, os.Remove(filepath.Join(core.Dir, "main.go")))
	checkCache(t, ws.Root, opts, "other")
}

func TestSharedCacheInputs(t *testing.T) {
	original := cache.TakumiVersion
	t.Cleanup(func() { cache.TakumiVersion = original })
	cache.TakumiVersion = "1.0.0"
	ws := cacheWorkspace(t)
	opts := RunOptions{Phase: "build", Packages: []string{"app", "other"}}
	checkCache(t, ws.Root, opts)
	checkCache(t, ws.Root, opts, "app", "other")

	// A binary upgrade and a workspace config edit invalidate both branches.
	cache.TakumiVersion = "1.1.0"
	checkCache(t, ws.Root, opts)
	checkCache(t, ws.Root, opts, "app", "other")
	ws.Config.Workspace.VersionSet.File = "pins.yaml"
	require.NoError(t, config.SaveWorkspaceConfig(filepath.Join(ws.Root, workspace.WorkspaceFile), ws.Config))
	checkCache(t, ws.Root, opts)
	checkCache(t, ws.Root, opts) // missing declared pins cannot be cached
	for _, version := range []string{"1.0.0", "2.0.0"} {
		pins := "version-set: {packages: {core: " + version + "}}"
		require.NoError(t, os.WriteFile(filepath.Join(ws.Root, "pins.yaml"), []byte(pins), 0644))
		checkCache(t, ws.Root, opts)
		checkCache(t, ws.Root, opts, "app", "other")
	}
}

func TestTargetedCacheBypassesMissingDependency(t *testing.T) {
	ws := cacheWorkspace(t)
	opts := RunOptions{Phase: "build", Packages: []string{"app", "other"}}
	checkCache(t, ws.Root, opts)
	checkCache(t, ws.Root, opts, "app", "other")
	require.NoError(t, os.Remove(filepath.Join(ws.Packages["core"].Dir, workspace.PackageFile)))
	for range 2 {
		checkCache(t, ws.Root, opts, "other")
	}
}

func TestParallelCacheDiamond(t *testing.T) {
	ws := cacheWorkspace(t)
	// Both lib and other consume core, and app consumes both.
	for name, deps := range map[string][]string{"other": {"core"}, "app": {"lib", "other"}} {
		pkg := ws.Packages[name]
		pkg.Config.Dependencies = deps
		savePackage(t, pkg)
	}
	opts := RunOptions{Phase: "build", Parallel: true, Packages: []string{"app", "lib", "other"}}
	checkCache(t, ws.Root, opts)
	checkCache(t, ws.Root, opts, opts.Packages...)
	require.NoError(t, os.WriteFile(filepath.Join(ws.Root, "core/main.go"), []byte("v2"), 0644))
	checkCache(t, ws.Root, opts)
	checkCache(t, ws.Root, opts, opts.Packages...)
}

func TestCacheAgreesAcrossTargetSelections(t *testing.T) {
	ws := cacheWorkspace(t)
	all := RunOptions{Phase: "build", Parallel: true}
	app := RunOptions{Phase: "build", Packages: []string{"app"}}
	results, err := Run(ws, all)
	require.NoError(t, err)
	require.Len(t, results, 4)
	checkCache(t, ws.Root, app, "app")
	require.NoError(t, os.WriteFile(filepath.Join(ws.Root, "core/main.go"), []byte("v2"), 0644))
	checkCache(t, ws.Root, app)
	all.Packages = []string{"core", "lib", "app", "other"}
	checkCache(t, ws.Root, all, "app", "other")
}
