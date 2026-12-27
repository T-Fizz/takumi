package cache

import (
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func setupPkg(t *testing.T) (pkgDir, configPath string) {
	t.Helper()
	dir := t.TempDir()
	pkgDir = filepath.Join(dir, "my-pkg")
	require.NoError(t, os.MkdirAll(pkgDir, 0755))
	require.NoError(t, os.WriteFile(filepath.Join(pkgDir, "main.go"), []byte("package main\n"), 0644))
	require.NoError(t, os.WriteFile(filepath.Join(pkgDir, "util.go"), []byte("package main\nfunc util() {}\n"), 0644))
	configPath = filepath.Join(pkgDir, "takumi-pkg.yaml")
	require.NoError(t, os.WriteFile(configPath, []byte("package:\n  name: my-pkg\n  version: 0.1.0\n"), 0644))
	return pkgDir, configPath
}

func TestComputeKey_Deterministic(t *testing.T) {
	pkgDir, cfgPath := setupPkg(t)
	k1, n1, err := ComputeKey(pkgDir, cfgPath, "build", nil, nil)
	require.NoError(t, err)
	k2, n2, err := ComputeKey(pkgDir, cfgPath, "build", nil, nil)
	require.NoError(t, err)
	assert.Equal(t, k1, k2)
	assert.Equal(t, n1, n2)
	assert.Equal(t, 3, n1) // main.go, util.go, takumi-pkg.yaml
}

func TestComputeKey_CommandArgumentsAffectKey(t *testing.T) {
	pkgDir, cfgPath := setupPkg(t)

	base, _, err := ComputeKey(pkgDir, cfgPath, "test", nil, nil)
	require.NoError(t, err)
	first, _, err := ComputeKey(pkgDir, cfgPath, "test", nil, nil, []string{"--class", "unit"})
	require.NoError(t, err)
	firstAgain, _, err := ComputeKey(pkgDir, cfgPath, "test", nil, nil, []string{"--class", "unit"})
	require.NoError(t, err)
	second, _, err := ComputeKey(pkgDir, cfgPath, "test", nil, nil, []string{"--class", "integration"})
	require.NoError(t, err)

	assert.NotEqual(t, base, first)
	assert.Equal(t, first, firstAgain)
	assert.NotEqual(t, first, second)
}

func TestComputeKeyFileChanges(t *testing.T) {
	tests := []struct {
		name   string
		change func(path string) error
		count  int
	}{
		{"same length edit", func(path string) error { return os.WriteFile(path, []byte("package test\n"), 0644) }, 3},
		{"add", func(path string) error { return os.WriteFile(path+".new", []byte("source"), 0644) }, 4},
		{"remove", os.Remove, 2},
		{"rename", func(path string) error { return os.Rename(path, path+".new") }, 3},
		{"chmod", func(path string) error { return os.Chmod(path, 0755) }, 3},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			pkg, cfg := setupPkg(t)
			before, _, err := ComputeKey(pkg, cfg, "build", nil, nil)
			require.NoError(t, err)
			require.NoError(t, test.change(filepath.Join(pkg, "main.go")))
			after, count, err := ComputeKey(pkg, cfg, "build", nil, nil)
			require.NoError(t, err)
			require.NotEqual(t, before, after)
			require.Equal(t, test.count, count)
		})
	}
}

func TestComputeKey_ChangesOnConfigEdit(t *testing.T) {
	pkg, cfg := setupPkg(t)
	before, _, err := ComputeKey(pkg, cfg, "build", nil, nil)
	require.NoError(t, err)
	require.NoError(t, os.WriteFile(cfg, []byte("package: {name: my-pkg, version: 0.2.0}"), 0644))
	after, _, err := ComputeKey(pkg, cfg, "build", nil, nil)
	require.NoError(t, err)
	require.NotEqual(t, before, after)
}

func TestComputeKey_ChangesOnPhase(t *testing.T) {
	pkgDir, cfgPath := setupPkg(t)
	k1, _, err := ComputeKey(pkgDir, cfgPath, "build", nil, nil)
	require.NoError(t, err)
	k2, _, err := ComputeKey(pkgDir, cfgPath, "test", nil, nil)
	require.NoError(t, err)
	assert.NotEqual(t, k1, k2)
}

func TestComputeKey_ChangesOnDepKey(t *testing.T) {
	pkgDir, cfgPath := setupPkg(t)
	deps1 := map[string]string{"lib": "aaa"}
	deps2 := map[string]string{"lib": "bbb"}
	k1, _, err := ComputeKey(pkgDir, cfgPath, "build", deps1, nil)
	require.NoError(t, err)
	k2, _, err := ComputeKey(pkgDir, cfgPath, "build", deps2, nil)
	require.NoError(t, err)
	assert.NotEqual(t, k1, k2)
}

func TestComputeKey_IgnoresSkippedDirs(t *testing.T) {
	pkgDir, cfgPath := setupPkg(t)
	// Create a vendor/ directory with a file
	vendorDir := filepath.Join(pkgDir, "vendor")
	require.NoError(t, os.MkdirAll(vendorDir, 0755))
	require.NoError(t, os.WriteFile(filepath.Join(vendorDir, "dep.go"), []byte("package dep\n"), 0644))
	k1, n1, err := ComputeKey(pkgDir, cfgPath, "build", nil, []string{"vendor/"})
	require.NoError(t, err)
	// Key should not include vendor files
	k2, n2, err := ComputeKey(pkgDir, cfgPath, "build", nil, nil)
	require.NoError(t, err)
	assert.NotEqual(t, k1, k2, "ignoring vendor should produce different key")
	assert.Less(t, n1, n2, "ignored dir should reduce file count")
}

func TestComputeKey_IgnoresGitDir(t *testing.T) {
	pkgDir, cfgPath := setupPkg(t)
	gitDir := filepath.Join(pkgDir, ".git")
	require.NoError(t, os.MkdirAll(gitDir, 0755))
	require.NoError(t, os.WriteFile(filepath.Join(gitDir, "HEAD"), []byte("ref: refs/heads/main\n"), 0644))
	k1, _, err := ComputeKey(pkgDir, cfgPath, "build", nil, nil)
	require.NoError(t, err)
	// Remove .git and compare — should be the same since .git is always skipped
	require.NoError(t, os.RemoveAll(gitDir))
	k2, _, err := ComputeKey(pkgDir, cfgPath, "build", nil, nil)
	require.NoError(t, err)
	assert.Equal(t, k1, k2, ".git should be ignored")
}

func TestStore_LookupMiss(t *testing.T) {
	store := NewStore(t.TempDir())
	assert.Nil(t, store.Lookup("pkg", "build"))
}

func TestStore_WriteAndLookup(t *testing.T) {
	store := NewStore(t.TempDir())
	entry := &Entry{
		Key:        "abc123",
		Package:    "my-pkg",
		Phase:      "build",
		Timestamp:  "2026-01-01T00:00:00Z",
		DurationMs: 150,
		FileCount:  10,
	}
	require.NoError(t, store.Write(entry))
	got := store.Lookup("my-pkg", "build")
	require.NotNil(t, got)
	assert.Equal(t, "abc123", got.Key)
	assert.Equal(t, int64(150), got.DurationMs)
}

func TestStore_Clean(t *testing.T) {
	store := NewStore(t.TempDir())
	entry := &Entry{Key: "abc", Package: "p", Phase: "build"}
	require.NoError(t, store.Write(entry))
	assert.NotNil(t, store.Lookup("p", "build"))
	require.NoError(t, store.Clean())
	assert.Nil(t, store.Lookup("p", "build"))
}

func TestStore_CorruptData(t *testing.T) {
	store := NewStore(t.TempDir())
	require.NoError(t, os.MkdirAll(store.Dir, 0755))
	require.NoError(t, os.WriteFile(store.entryPath("pkg", "build"), []byte("not json"), 0644))
	assert.Nil(t, store.Lookup("pkg", "build"), "corrupt entry should return nil")
}

func TestComputeKey_EmptyDepKeys(t *testing.T) {
	pkgDir, cfgPath := setupPkg(t)
	k1, _, err := ComputeKey(pkgDir, cfgPath, "build", map[string]string{}, nil)
	require.NoError(t, err)
	k2, _, err := ComputeKey(pkgDir, cfgPath, "build", nil, nil)
	require.NoError(t, err)
	assert.Equal(t, k1, k2, "empty map and nil should produce same key")
}

func TestComputeKey_ConfigNotFound(t *testing.T) {
	pkgDir, _ := setupPkg(t)
	_, _, err := ComputeKey(pkgDir, "/nonexistent/config.yaml", "build", nil, nil)
	assert.Error(t, err)
	assert.Contains(t, err.Error(), "hashing config")
}

func TestComputeKey_MultipleDeps(t *testing.T) {
	pkgDir, cfgPath := setupPkg(t)
	deps := map[string]string{"a": "key1", "b": "key2", "c": "key3"}
	k, _, err := ComputeKey(pkgDir, cfgPath, "build", deps, nil)
	require.NoError(t, err)
	assert.NotEmpty(t, k)
	// Same deps in different map order should produce same key (sorted)
	deps2 := map[string]string{"c": "key3", "a": "key1", "b": "key2"}
	k2, _, err := ComputeKey(pkgDir, cfgPath, "build", deps2, nil)
	require.NoError(t, err)
	assert.Equal(t, k, k2, "key should be deterministic regardless of map order")
}

func TestStore_WriteCreatesDir(t *testing.T) {
	root := t.TempDir()
	store := NewStore(root)
	// Dir doesn't exist yet
	entry := &Entry{Key: "abc", Package: "p", Phase: "test"}
	require.NoError(t, store.Write(entry))
	// Should have created the dir
	assert.NotNil(t, store.Lookup("p", "test"))
}

func TestHashFile_Deterministic(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "test.txt")
	require.NoError(t, os.WriteFile(path, []byte("hello world"), 0644))
	h1, err := hashFile(path)
	require.NoError(t, err)
	h2, err := hashFile(path)
	require.NoError(t, err)
	assert.Equal(t, h1, h2)
	assert.Len(t, h1, 64) // SHA-256 hex = 64 chars
}

func TestHashFile_NotFound(t *testing.T) {
	_, err := hashFile("/nonexistent/file")
	assert.Error(t, err)
}

func TestStore_Write_MkdirFails(t *testing.T) {
	// Place a regular file where the cache directory would be created
	root := t.TempDir()
	blocker := filepath.Join(root, ".takumi")
	require.NoError(t, os.WriteFile(blocker, []byte("I am a file, not a dir"), 0644))

	store := NewStore(root)
	entry := &Entry{Key: "abc", Package: "p", Phase: "build"}
	err := store.Write(entry)
	assert.Error(t, err, "Write should fail when MkdirAll cannot create cache dir")
}

func TestComputeKeyRejectsIncompleteInputs(t *testing.T) {
	dir, cfg := setupPkg(t)
	key, _, err := ComputeKey(filepath.Join(dir, "missing"), cfg, "build", nil, nil)
	require.ErrorIs(t, err, os.ErrNotExist)
	require.Empty(t, key)

	for _, name := range []string{"file", "directory"} {
		t.Run(name, func(t *testing.T) {
			pkg, cfg := setupPkg(t)
			path := filepath.Join(pkg, name)
			if name == "file" {
				require.NoError(t, os.WriteFile(path, []byte("secret"), 0000))
			} else {
				require.NoError(t, os.Mkdir(path, 0000))
			}
			t.Cleanup(func() { require.NoError(t, os.Chmod(path, 0755)) })
			if f, err := os.Open(path); err == nil {
				require.NoError(t, f.Close())
				t.Skip("current user can read mode 0000")
			}
			key, _, err := ComputeKey(pkg, cfg, "build", nil, nil)
			require.ErrorIs(t, err, os.ErrPermission)
			require.Empty(t, key)
		})
	}
}

func TestHashFile_DirectoryFails(t *testing.T) {
	dir := t.TempDir()
	_, err := hashFile(dir)
	assert.Error(t, err, "hashFile on a directory should fail during io.Copy")
}

func TestHashDirectory_SkipsTakumiDir(t *testing.T) {
	dir := t.TempDir()
	require.NoError(t, os.WriteFile(filepath.Join(dir, "src.go"), []byte("package main"), 0644))
	takumiDir := filepath.Join(dir, ".takumi")
	require.NoError(t, os.MkdirAll(takumiDir, 0755))
	require.NoError(t, os.WriteFile(filepath.Join(takumiDir, "state.json"), []byte("{}"), 0644))

	var buf1 strings.Builder
	n1, err := hashDirectory(&buf1, dir, nil)
	require.NoError(t, err)

	// Remove .takumi and hash again — should be the same
	require.NoError(t, os.RemoveAll(takumiDir))
	var buf2 strings.Builder
	n2, err := hashDirectory(&buf2, dir, nil)
	require.NoError(t, err)

	assert.Equal(t, n1, n2, ".takumi dir should be skipped")
	assert.Equal(t, buf1.String(), buf2.String())
}

func TestWorkspaceKey(t *testing.T) {
	root := t.TempDir()
	_, err := WorkspaceKey(root, "")
	require.ErrorIs(t, err, os.ErrNotExist)
	key := func(versionFile string) string {
		t.Helper()
		digest, err := WorkspaceKey(root, versionFile)
		require.NoError(t, err)
		require.NotEmpty(t, digest)
		return digest
	}
	write := func(name, contents string) {
		t.Helper()
		require.NoError(t, os.WriteFile(filepath.Join(root, name), []byte(contents), 0644))
	}
	write("takumi.yaml", "workspace: {name: demo}")
	unpinned := key("")
	_, err = WorkspaceKey(root, "pins.yaml")
	require.ErrorIs(t, err, os.ErrNotExist)

	write("takumi-versions.yaml", "version-set: {packages: {core: 1.0.0}}")
	pinned := key("")
	require.NotEqual(t, unpinned, pinned)
	require.Equal(t, pinned, key("takumi-versions.yaml"))

	write("pins.yaml", "version-set: {packages: {core: 2.0.0}}")
	custom := key("pins.yaml")
	require.NotEqual(t, pinned, custom)
	require.Equal(t, pinned, key(""), "unselected pins do not affect the shared key")
}

func TestComputeKeyPreservesArgumentBoundaries(t *testing.T) {
	pkg, cfg := setupPkg(t)
	key := func(args ...string) string {
		t.Helper()
		digest, _, err := ComputeKey(pkg, cfg, "test", nil, nil, args)
		require.NoError(t, err)
		return digest
	}
	require.NotEqual(t, key("a b"), key("a", "b"))
	require.NotEqual(t, key("a", "b"), key("b", "a"))
	require.NotEqual(t, key(), key(""))
}

func TestHashDirectoryPropagatesWriteError(t *testing.T) {
	pkg, _ := setupPkg(t)
	reader, writer := io.Pipe()
	require.NoError(t, reader.Close())
	_, err := hashDirectory(writer, pkg, nil)
	require.ErrorIs(t, err, io.ErrClosedPipe)
	require.NoError(t, writer.Close())
}
