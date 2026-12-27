package cli

import (
	"bytes"
	"os"
	"testing"

	"github.com/spf13/cobra"
	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestImplementedCommands(t *testing.T) {
	dir := t.TempDir()
	setupWorkspace(t, dir)
	chdirClean(t, dir)

	tests := []struct {
		name    string
		args    []string
		want    string
		wantErr bool
	}{
		{"build clean", []string{"build", "clean"}, "Cleaned", false},
		{"sync", []string{"sync"}, "No tracked sources", false},
		{"docs generate", []string{"docs", "generate"}, "Generating Documentation", false},
		{"docs hook remove no git", []string{"docs", "hook", "remove"}, "No pre-commit hook", false},
		{"docs hook install no git", []string{"docs", "hook", "install"}, "", true},
		{"validate", []string{"validate"}, "All configs valid", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			out := captureStdout(t, func() {
				rootCmd.SetArgs(tt.args)
				err := rootCmd.Execute()
				if tt.wantErr {
					assert.Error(t, err)
				} else {
					assert.NoError(t, err)
				}
			})
			if tt.want != "" {
				assert.Contains(t, out, tt.want)
			}
		})
	}
}

func TestPhaseFlags(t *testing.T) {
	registerPhaseCmd("sample-phase")
	custom, _, err := rootCmd.Find([]string{"sample-phase"})
	require.NoError(t, err)
	require.Equal(t, "sample-phase", custom.Name())
	t.Cleanup(func() { rootCmd.RemoveCommand(custom) })
	assert.Contains(t, custom.Long, "takumi-pkg.yaml")

	for _, cmd := range []*cobra.Command{buildCmd, testCmd, runCmd, custom} {
		t.Run(cmd.Name(), func(t *testing.T) {
			for _, name := range []string{"affected", "no-cache", "dry-run", "verbose"} {
				flag := cmd.Flags().Lookup(name)
				require.NotNil(t, flag, "--%s", name)
				assert.Equal(t, "bool", flag.Value.Type(), "--%s", name)
				assert.Equal(t, "false", flag.DefValue, "--%s", name)
			}
		})
	}
}

func TestCheckoutCmd_Flags(t *testing.T) {
	branch := checkoutCmd.Flags().Lookup("branch")
	require.NotNil(t, branch)
	assert.Equal(t, "", branch.DefValue)

	path := checkoutCmd.Flags().Lookup("path")
	require.NotNil(t, path)
	assert.Equal(t, "", path.DefValue)
}

func TestRemoveCmd_Flags(t *testing.T) {
	f := removeCmd.Flags().Lookup("delete")
	require.NotNil(t, f)
	assert.Equal(t, "false", f.DefValue)
}

func TestAffectedCmd_Flags(t *testing.T) {
	f := affectedCmd.Flags().Lookup("since")
	require.NotNil(t, f)
	assert.Equal(t, "", f.DefValue)
	assert.Equal(t, "string", f.Value.Type())
}

func TestVersionSetCmd_Alias(t *testing.T) {
	assert.Contains(t, versionSetCmd.Aliases, "vs")
}

func TestCommandTree_SubcommandsRegistered(t *testing.T) {
	rootSubs := commandNames(rootCmd.Commands())
	for _, name := range []string{"init", "build", "test", "run", "checkout", "remove",
		"sync", "env", "graph", "status", "affected", "version-set", "docs", "validate", "review"} {
		assert.Contains(t, rootSubs, name, "root should have %q subcommand", name)
	}

	buildSubs := commandNames(buildCmd.Commands())
	for _, name := range []string{"clean"} {
		assert.Contains(t, buildSubs, name, "build should have %q subcommand", name)
	}

	envSubs := commandNames(envCmd.Commands())
	for _, name := range []string{"setup", "clean", "list"} {
		assert.Contains(t, envSubs, name, "env should have %q subcommand", name)
	}

	docsSubs := commandNames(docsCmd.Commands())
	for _, name := range []string{"generate", "check", "hook"} {
		assert.Contains(t, docsSubs, name, "docs should have %q subcommand", name)
	}

	hookSubs := commandNames(docsHookCmd.Commands())
	for _, name := range []string{"install", "remove"} {
		assert.Contains(t, hookSubs, name, "docs hook should have %q subcommand", name)
	}
}

func commandNames(cmds []*cobra.Command) []string {
	names := make([]string, len(cmds))
	for i, c := range cmds {
		names[i] = c.Name()
	}
	return names
}

// captureStdout redirects os.Stdout during fn and returns what was written.
func captureStdout(t *testing.T, fn func()) string {
	t.Helper()

	old := os.Stdout
	r, w, err := os.Pipe()
	require.NoError(t, err)

	os.Stdout = w
	fn()
	w.Close()
	os.Stdout = old

	var buf bytes.Buffer
	_, err = buf.ReadFrom(r)
	require.NoError(t, err)
	return buf.String()
}
