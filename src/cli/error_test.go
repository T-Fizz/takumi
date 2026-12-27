package cli

import (
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/require"
)

func TestPhaseRejectsInvalidCacheFlag(t *testing.T) {
	root := t.TempDir()
	setupWorkspaceWithPackages(t, root)
	t.Chdir(root)
	cmd := &cobra.Command{}
	cmd.Flags().Bool("affected", false, "")
	cmd.Flags().String("no-cache", "yes", "")
	err := runPhaseCommand(cmd, nil, "build", nil)
	require.ErrorContains(t, err, "no-cache")
	require.NoDirExists(t, filepath.Join(root, ".takumi/runs"))
}

func TestMCPRejectsInvalidProfileFlag(t *testing.T) {
	cmd := &cobra.Command{}
	cmd.Flags().Bool("agent", false, "")
	require.ErrorContains(t, runMCPServe(cmd, nil), "agent")
}

func TestReviewDiffReportsGitErrors(t *testing.T) {
	root := t.TempDir()
	_, err := reviewDiff(root, "HEAD")
	require.ErrorContains(t, err, "git diff")
	setupGitWorkspace(t, root)
	_, err = reviewDiff(root, "missing-ref")
	require.ErrorContains(t, err, "missing-ref")

	require.NoError(t, os.WriteFile(filepath.Join(root, "new.txt"), []byte("staged\n"), 0644))
	require.NoError(t, exec.Command("git", "-C", root, "add", "new.txt").Run())
	diff, err := reviewDiff(root, "HEAD")
	require.NoError(t, err)
	require.Equal(t, 1, strings.Count(diff, "+staged"))
}

func TestReviewBeforeFirstCommit(t *testing.T) {
	root := t.TempDir()
	require.NoError(t, exec.Command("git", "-C", root, "init").Run())
	path := filepath.Join(root, "new.txt")
	require.NoError(t, os.WriteFile(path, []byte("staged\n"), 0644))
	require.NoError(t, exec.Command("git", "-C", root, "add", "new.txt").Run())
	require.NoError(t, os.WriteFile(path, []byte("unstaged\n"), 0644))
	diff, err := reviewDiff(root, "HEAD")
	require.NoError(t, err)
	require.Contains(t, diff, "+staged")
	require.Contains(t, diff, "+unstaged")
}
