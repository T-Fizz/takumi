package cache

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestStore_WriteOverwritesCorruptedEntry(t *testing.T) {
	root := t.TempDir()
	s := NewStore(root)

	// Plant a corrupt entry file.
	require.NoError(t, os.MkdirAll(s.Dir, 0755))
	corruptPath := filepath.Join(s.Dir, "pkg.build.json")
	require.NoError(t, os.WriteFile(corruptPath, []byte("{not-json"), 0644))

	require.Nil(t, s.Lookup("pkg", "build"), "Lookup must return nil for corrupt JSON")

	fresh := &Entry{Key: "abc123", Package: "pkg", Phase: "build", FileCount: 3}
	require.NoError(t, s.Write(fresh))

	got := s.Lookup("pkg", "build")
	require.NotNil(t, got, "after Write the entry must be readable")
	assert.Equal(t, "abc123", got.Key)
	assert.Equal(t, 3, got.FileCount)
}

func TestStore_WriteCreatesDirIfMissing(t *testing.T) {
	root := t.TempDir()
	s := NewStore(root)
	// Note: NewStore does NOT create the dir.
	_, err := os.Stat(s.Dir)
	require.True(t, os.IsNotExist(err), "Store dir should not exist before first Write")

	require.NoError(t, s.Write(&Entry{Key: "k", Package: "p", Phase: "build"}))

	info, err := os.Stat(s.Dir)
	require.NoError(t, err)
	assert.True(t, info.IsDir())
}

func TestStore_Clean_RemovesAllEntriesAndDir(t *testing.T) {
	root := t.TempDir()
	s := NewStore(root)
	require.NoError(t, s.Write(&Entry{Key: "k1", Package: "a", Phase: "build"}))
	require.NoError(t, s.Write(&Entry{Key: "k2", Package: "b", Phase: "test"}))

	require.NoError(t, s.Clean())

	_, statErr := os.Stat(s.Dir)
	assert.True(t, os.IsNotExist(statErr), "cache dir must be gone after Clean")
	assert.Nil(t, s.Lookup("a", "build"))
	assert.Nil(t, s.Lookup("b", "test"))
}

func TestComputeKey_FollowsSymlinkedFile(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink semantics differ on Windows")
	}

	pkgDir, configPath := setupPkg(t)
	target := filepath.Join(pkgDir, "main.go")
	link := filepath.Join(pkgDir, "alias.go")
	require.NoError(t, os.Symlink(target, link))

	keyWithLink, fileCount, err := ComputeKey(pkgDir, configPath, "build", nil, nil)
	require.NoError(t, err)
	assert.GreaterOrEqual(t, fileCount, 3, "symlinked file should be counted")

	// Removing the link must change the key (proving the symlink contributes).
	require.NoError(t, os.Remove(link))
	keyWithoutLink, _, err := ComputeKey(pkgDir, configPath, "build", nil, nil)
	require.NoError(t, err)
	assert.NotEqual(t, keyWithLink, keyWithoutLink, "removing the symlink must change the cache key")
}

func TestComputeKeyRejectsDanglingSymlink(t *testing.T) {
	if runtime.GOOS == "windows" {
		t.Skip("symlink semantics differ on Windows")
	}

	pkgDir, configPath := setupPkg(t)
	require.NoError(t, os.Symlink(filepath.Join(pkgDir, "does-not-exist.go"), filepath.Join(pkgDir, "broken.go")))

	key, _, err := ComputeKey(pkgDir, configPath, "build", nil, nil)
	require.ErrorIs(t, err, os.ErrNotExist)
	require.Empty(t, key)
}
