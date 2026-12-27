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
	t.Run("symlink outside workspace", func(t *testing.T) {
		if err := os.Symlink(outside, "ROADMAP.md"); err != nil {
			t.Skipf("cannot create symlink: %v", err)
		}
		response := read(uri)
		require.NotNil(t, response["error"])
		require.Nil(t, response["result"])
	})
}

func TestResourceRejectsInvalidFiles(t *testing.T) {
	setupWorkspace(t)
	require.NoError(t, os.WriteFile("binary", []byte{0xff}, 0644))
	require.NoError(t, os.WriteFile("nul", []byte("before\x00after"), 0644))
	for _, path := range []string{"../file", "/etc/hosts", "missing", "binary", "nul", "my-pkg"} {
		require.NoError(t, os.WriteFile("takumi.yaml", []byte(strings.Replace(resourceWorkspace, "ROADMAP.md", path, 1)), 0644))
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
	require.NoError(t, os.WriteFile("takumi.yaml", []byte(cfg), 0644))
	const oneMiB = 1 << 20
	body := strings.Repeat("a", oneMiB)
	require.NoError(t, os.WriteFile("notes.txt", []byte(body), 0644))
	s, err := NewWorkspaceServer("")
	require.NoError(t, err)
	params := map[string]any{"uri": "takumi://workspace/roadmap"}
	r := rpc(t, s, "resources/read", params)
	require.Nil(t, r["error"])
	item := r["result"].(map[string]any)["contents"].([]any)[0].(map[string]any)
	require.Equal(t, "text/plain", item["mimeType"])
	require.Equal(t, body, item["text"])

	// A file may grow after registration. Check both a live read and startup.
	require.NoError(t, os.WriteFile("notes.txt", []byte(body+"b"), 0644))
	r = rpc(t, s, "resources/read", params)
	require.NotNil(t, r["error"])
	require.Nil(t, r["result"])
	_, err = NewWorkspaceServer("")
	require.ErrorContains(t, err, "exceeds 1 MiB")
}
