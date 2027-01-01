package cli

import (
	"bytes"
	"os"
	"os/exec"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"
)

func TestJSONReports(t *testing.T) {
	dir := t.TempDir()
	setupGitWorkspace(t, dir)
	t.Chdir(dir)
	var out bytes.Buffer
	cmd := &cobra.Command{}
	cmd.SetOut(&out)
	cmd.Flags().Bool("json", true, "")
	cmd.Flags().String("since", "HEAD", "")
	require.NoError(t, runGraph(cmd, nil))
	require.JSONEq(t, `{"levels":[["svc-a"],["svc-b"]],"dependencies":{"svc-a":[],"svc-b":["svc-a"]}}`, out.String())

	check := func(want string) {
		t.Helper()
		out.Reset()
		require.NoError(t, runAffected(cmd, nil))
		require.JSONEq(t, want, out.String())
	}
	check(`{"since":"HEAD","changed_files":0,"direct":[],"downstream":[]}`)
	path := "svc-a/file with space.go"
	require.NoError(t, os.WriteFile(path, []byte("new"), 0644))
	require.NoError(t, exec.Command("git", "add", path).Run())
	check(`{"since":"HEAD","changed_files":1,"direct":["svc-a"],"downstream":["svc-b"]}`)
	require.NoError(t, exec.Command("git", "mv", path, "svc-b/moved.go").Run())
	require.NoError(t, os.WriteFile("svc-a/takumi-pkg.yaml", []byte("package: {name: svc-a, version: 2.0.0}\n"), 0644))
	check(`{"since":"HEAD","changed_files":2,"direct":["svc-a","svc-b"],"downstream":[]}`)
	out.Reset()
	require.NoError(t, cmd.Flags().Set("since", "missing-ref"))
	require.ErrorContains(t, runAffected(cmd, nil), "missing-ref")
	require.Empty(t, out.String())
}
