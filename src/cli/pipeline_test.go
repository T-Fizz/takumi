package cli

import (
	"encoding/json"
	"os"
	"path/filepath"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
	"github.com/tfitz/takumi/src/config"
	"github.com/tfitz/takumi/src/executor"
	"github.com/tfitz/takumi/src/workspace"
)

func TestExecutePipeline_RunsStagesInDependencyOrder(t *testing.T) {
	dir := realPath(t, t.TempDir())
	setupWorkspaceWithPackages(t, dir)
	chdirClean(t, dir)
	ws, err := loadWorkspace()
	require.NoError(t, err)
	pipeline := config.Pipeline{Stages: map[string]config.PipelineStage{
		"bundle": {Phase: "build", Packages: []string{"svc-b"}, Needs: []string{"verify"}},
		"verify": {Phase: "test", Packages: []string{"svc-a"}},
	}}
	order, err := config.PipelineOrder(pipeline)
	require.NoError(t, err)

	summary, err := executePipeline(ws, "release", pipeline, order, false, false, true)
	require.NoError(t, err)
	assert.Equal(t, "passed", summary.Status)
	require.Len(t, summary.Stages, 2)
	assert.Equal(t, "verify", summary.Stages[0].Name)
	assert.Equal(t, "bundle", summary.Stages[1].Name)
	assert.FileExists(t, executor.SummaryPath(ws.Root, summary.RunID))
	assert.Contains(t, summary.Stages[0].Results[0].LogFile, filepath.Join(summary.RunID, "verify"))
	assert.Contains(t, summary.Stages[1].Results[0].LogFile, filepath.Join(summary.RunID, "bundle"))
}

func TestExecutePipeline_ConfirmationStopsBeforeSideEffect(t *testing.T) {
	dir := realPath(t, t.TempDir())
	setupWorkspace(t, dir)
	pkgDir := filepath.Join(dir, "release-pkg")
	require.NoError(t, os.MkdirAll(pkgDir, 0755))
	marker := filepath.Join(dir, "submitted")
	pkg := `package:
  name: release-pkg
  version: 1.0.0
phases:
  verify:
    commands: ["echo verified"]
  submit:
    commands: ["touch ` + marker + `"]
`
	require.NoError(t, os.WriteFile(filepath.Join(pkgDir, workspace.PackageFile), []byte(pkg), 0644))
	chdirClean(t, dir)
	ws, err := loadWorkspace()
	require.NoError(t, err)
	pipeline := config.Pipeline{Stages: map[string]config.PipelineStage{
		"verify": {Phase: "verify", Packages: []string{"release-pkg"}},
		"submit": {Phase: "submit", Packages: []string{"release-pkg"}, Needs: []string{"verify"}, Confirmation: "required"},
	}}
	order, err := config.PipelineOrder(pipeline)
	require.NoError(t, err)

	summary, err := executePipeline(ws, "release", pipeline, order, false, false, true)
	require.Error(t, err)
	assert.Equal(t, "blocked", summary.Status)
	assert.Equal(t, "passed", summary.Stages[0].Status)
	assert.Equal(t, "blocked", summary.Stages[1].Status)
	assert.False(t, summary.Stages[1].Cache, "confirmed stages should default to uncached")
	assert.NoFileExists(t, marker)
}

func TestExecutePipeline_FailureStopsDependentStage(t *testing.T) {
	dir := realPath(t, t.TempDir())
	setupWorkspace(t, dir)
	pkgDir := filepath.Join(dir, "failure-pkg")
	require.NoError(t, os.MkdirAll(pkgDir, 0755))
	marker := filepath.Join(dir, "must-not-run")
	pkg := `package:
  name: failure-pkg
  version: 1.0.0
phases:
  verify:
    commands: ["exit 7"]
  submit:
    commands: ["touch ` + marker + `"]
`
	require.NoError(t, os.WriteFile(filepath.Join(pkgDir, workspace.PackageFile), []byte(pkg), 0644))
	chdirClean(t, dir)
	ws, err := loadWorkspace()
	require.NoError(t, err)
	pipeline := config.Pipeline{Stages: map[string]config.PipelineStage{
		"verify": {Phase: "verify", Packages: []string{"failure-pkg"}},
		"submit": {Phase: "submit", Packages: []string{"failure-pkg"}, Needs: []string{"verify"}},
	}}
	order, err := config.PipelineOrder(pipeline)
	require.NoError(t, err)

	summary, err := executePipeline(ws, "release", pipeline, order, true, false, true)
	require.Error(t, err)
	assert.Equal(t, "failed", summary.Status)
	assert.Equal(t, "failed", summary.Stages[0].Status)
	assert.Equal(t, "pending", summary.Stages[1].Status)
	assert.NoFileExists(t, marker)
}

func TestRunPipeline_JSONOutput(t *testing.T) {
	dir := realPath(t, t.TempDir())
	setupWorkspaceWithPackages(t, dir)
	wsPath := filepath.Join(dir, workspace.WorkspaceFile)
	wsYAML := `workspace:
  name: pipeline-json
  settings:
    parallel: true
  pipelines:
    verify:
      stages:
        unit:
          phase: test
          packages: [svc-a]
`
	require.NoError(t, os.WriteFile(wsPath, []byte(wsYAML), 0644))
	chdirClean(t, dir)
	for _, flag := range []string{"dry-run", "yes", "verbose"} {
		f := pipelineCmd.Flags().Lookup(flag)
		require.NoError(t, f.Value.Set("false"))
		f.Changed = false
	}
	outputFlag := pipelineCmd.Flags().Lookup("output")
	require.NoError(t, outputFlag.Value.Set("text"))
	outputFlag.Changed = false

	out := captureStdout(t, func() {
		rootCmd.SetArgs([]string{"pipeline", "verify", "--output", "json"})
		err := rootCmd.Execute()
		require.NoError(t, err)
	})
	var summary executor.RunSummary
	require.NoError(t, json.Unmarshal([]byte(out), &summary))
	assert.Equal(t, "pipeline", summary.Kind)
	assert.Equal(t, "verify", summary.Pipeline)
	assert.Equal(t, "passed", summary.Status)
}
