package mcp

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/stretchr/testify/require"
)

const resourceWorkspace = `workspace:
  name: project
  mcp:
    resources:
      roadmap:
        path: ROADMAP.md
        description: Current priorities
`

func TestResourceReadsLiveFile(t *testing.T) {
	setupWorkspace(t)
	writeFixture(t, "takumi.yaml", resourceWorkspace)
	writeFixture(t, "ROADMAP.md", "first")
	s, err := NewWorkspaceServer("")
	require.NoError(t, err)
	const uri = "takumi://workspace/roadmap"
	listed := rpc(t, s, "resources/list", map[string]any{})
	require.Nil(t, listed.Error)
	items := listed.Result.Resources
	require.Len(t, items, 1)
	require.Equal(t, uri, items[0].URI)
	read := func(uri string) rpcResponse { return rpc(t, s, "resources/read", map[string]any{"uri": uri}) }
	for _, content := range []string{"one\n", "two\n"} {
		writeFixture(t, "ROADMAP.md", content)
		r := read(uri)
		require.Nil(t, r.Error)
		require.Len(t, r.Result.Contents, 1)
		item := r.Result.Contents[0]
		require.Equal(t, content, item.Text)
		require.Equal(t, "text/markdown", item.MIMEType)
	}
	require.NotNil(t, read("file:///etc/hosts").Error)
	require.NoError(t, os.Remove("ROADMAP.md"))
	require.NotNil(t, read(uri).Error)
	outside := filepath.Join(t.TempDir(), "external")
	writeFixture(t, outside, "private")
	t.Run("symlink outside workspace", func(t *testing.T) {
		if err := os.Symlink(outside, "ROADMAP.md"); err != nil {
			t.Skipf("cannot create symlink: %v", err)
		}
		response := read(uri)
		require.NotNil(t, response.Error)
		require.Nil(t, response.Result)
	})
}

func TestResourceRejectsInvalidFiles(t *testing.T) {
	setupWorkspace(t)
	require.NoError(t, os.WriteFile("binary", []byte{0xff}, 0644))
	writeFixture(t, "nul", "before\x00after")
	for _, path := range []string{"../file", "/etc/hosts", "missing", "binary", "nul", "my-pkg"} {
		writeFixture(t, "takumi.yaml", strings.Replace(resourceWorkspace, "ROADMAP.md", path, 1))
		_, err := NewWorkspaceServer("")
		require.ErrorContains(t, err, "workspace.mcp.resources.roadmap")
		switch path {
		case "../file", "/etc/hosts":
			require.ErrorContains(t, err, "workspace-relative")
		case "binary", "nul":
			require.ErrorContains(t, err, "UTF-8")
		case "my-pkg":
			require.ErrorContains(t, err, "regular file")
		}
	}
}

func TestResourceTextSizeBoundary(t *testing.T) {
	setupWorkspace(t)
	cfg := strings.Replace(resourceWorkspace, "ROADMAP.md", "notes.txt", 1)
	writeFixture(t, "takumi.yaml", cfg)
	const oneMiB = 1 << 20
	body := strings.Repeat("a", oneMiB)
	writeFixture(t, "notes.txt", body)
	s, err := NewWorkspaceServer("")
	require.NoError(t, err)
	params := map[string]any{"uri": "takumi://workspace/roadmap"}
	r := rpc(t, s, "resources/read", params)
	require.Nil(t, r.Error)
	require.Len(t, r.Result.Contents, 1)
	item := r.Result.Contents[0]
	require.Equal(t, "text/plain", item.MIMEType)
	require.Equal(t, body, item.Text)

	// A file may grow after registration. Check both a live read and startup.
	writeFixture(t, "notes.txt", body+"b")
	r = rpc(t, s, "resources/read", params)
	require.NotNil(t, r.Error)
	require.Nil(t, r.Result)
	_, err = NewWorkspaceServer("")
	require.ErrorContains(t, err, "exceeds 1 MiB")
}
