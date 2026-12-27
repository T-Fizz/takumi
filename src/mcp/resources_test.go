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
	require.NoError(t, os.WriteFile("takumi.yaml", []byte(resourceWorkspace), 0644))
	require.NoError(t, os.WriteFile("ROADMAP.md", []byte("first"), 0644))
	s, err := NewWorkspaceServer("")
	require.NoError(t, err)
	const uri = "takumi://workspace/roadmap"
	listed := rpc(t, s, "resources/list", map[string]any{})
	items := listed["result"].(map[string]any)["resources"].([]any)
	require.Len(t, items, 1)
	require.Equal(t, uri, items[0].(map[string]any)["uri"])
	read := func(uri string) map[string]any { return rpc(t, s, "resources/read", map[string]any{"uri": uri}) }
	for _, content := range []string{"one\n", "two\n"} {
		require.NoError(t, os.WriteFile("ROADMAP.md", []byte(content), 0644))
		r := read(uri)
		require.Nil(t, r["error"])
		item := r["result"].(map[string]any)["contents"].([]any)[0].(map[string]any)
		require.Equal(t, content, item["text"])
		require.Equal(t, "text/markdown", item["mimeType"])
	}
	require.NotNil(t, read("file:///etc/hosts")["error"])
	require.NoError(t, os.Remove("ROADMAP.md"))
	require.NotNil(t, read(uri)["error"])
	outside := filepath.Join(t.TempDir(), "external")
	require.NoError(t, os.WriteFile(outside, []byte("private"), 0644))
	if err := os.Symlink(outside, "ROADMAP.md"); err == nil {
		require.NotNil(t, read(uri)["error"])
	}
}

func TestResourceRejectsInvalidFiles(t *testing.T) {
	setupWorkspace(t)
	require.NoError(t, os.WriteFile("oversize", make([]byte, resourceLimit+1), 0644))
	require.NoError(t, os.WriteFile("binary", []byte{0xff}, 0644))
	for _, path := range []string{"../file", "/etc/hosts", "missing", "oversize", "binary", "my-pkg"} {
		require.NoError(t, os.WriteFile("takumi.yaml", []byte(strings.Replace(resourceWorkspace, "ROADMAP.md", path, 1)), 0644))
		_, err := NewWorkspaceServer("")
		require.ErrorContains(t, err, "workspace.mcp.resources.roadmap")
	}
}
