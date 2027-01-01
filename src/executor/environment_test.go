package executor

import (
	"io"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/require"
	"github.com/tfitz/takumi/src/config"
)

func TestEnvironmentInvalidatesTransitiveCache(t *testing.T) {
	ws := cacheWorkspace(t)
	core := ws.Packages["core"]
	core.Config.Runtime = &config.Runtime{Setup: []string{`mkdir -p '{{env_dir}}'`}}
	savePackage(t, core)
	opts := RunOptions{Phase: "build", Packages: []string{"core", "lib", "app", "other"}}
	checkCache(t, ws.Root, opts)
	checkCache(t, ws.Root, opts, opts.Packages...)
	env, err := InspectEnvironment(ws, "core")
	require.NoError(t, err)
	require.NoError(t, env.Setup(t.Context(), io.Discard, io.Discard))
	require.DirExists(t, env.Dir)
	checkCache(t, ws.Root, opts, "other")
	env, err = InspectEnvironment(ws, "core")
	require.NoError(t, err)
	require.NoError(t, env.Clean())
	require.NoDirExists(t, env.Dir)
	checkCache(t, ws.Root, opts, "other")
}

func TestCleanupRejectsReplacedDirectory(t *testing.T) {
	ws := cacheWorkspace(t)
	path := filepath.Join(ws.Root, ".takumi", "envs", "core")
	require.NoError(t, os.MkdirAll(path, 0755))
	env, err := InspectEnvironment(ws, "core")
	require.NoError(t, err)
	require.NoError(t, os.Rename(path, path+".saved"))
	require.NoError(t, os.Mkdir(path, 0755))
	require.ErrorContains(t, env.Clean(), "changed since inspection")
	require.DirExists(t, path)
	require.DirExists(t, path+".saved")
}

func TestEnvironmentRejectsUnsafeManifestNames(t *testing.T) {
	ws := cacheWorkspace(t)
	for _, name := range []string{"", ".", "..", "../core", `..\core`, "a/b", "*"} {
		ws.Packages[name] = ws.Packages["core"]
		_, err := InspectEnvironment(ws, name)
		require.ErrorContains(t, err, "unsafe environment name")
	}
}
