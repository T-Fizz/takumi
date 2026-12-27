package executor

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"github.com/tfitz/takumi/src/workspace"
)

const RunSummarySchemaVersion = 1

// RunSummary is the durable, machine-readable record for a phase or pipeline
// invocation. New fields may be added compatibly; schema_version changes only
// for incompatible representation changes.
type RunSummary struct {
	SchemaVersion int             `json:"schema_version"`
	RunID         string          `json:"run_id"`
	Kind          string          `json:"kind"`
	Pipeline      string          `json:"pipeline,omitempty"`
	Phase         string          `json:"phase,omitempty"`
	Arguments     []string        `json:"arguments,omitempty"`
	StartedAt     string          `json:"started_at"`
	FinishedAt    string          `json:"finished_at"`
	Status        string          `json:"status"`
	Error         string          `json:"error,omitempty"`
	Stages        []StageSummary  `json:"stages,omitempty"`
	Results       []ResultSummary `json:"results,omitempty"`
}

// StageSummary records one pipeline stage and its phase results.
type StageSummary struct {
	Name         string          `json:"name"`
	Phase        string          `json:"phase"`
	Packages     []string        `json:"packages,omitempty"`
	Arguments    []string        `json:"arguments,omitempty"`
	Needs        []string        `json:"needs,omitempty"`
	Confirmation string          `json:"confirmation,omitempty"`
	Cache        bool            `json:"cache"`
	StartedAt    string          `json:"started_at,omitempty"`
	FinishedAt   string          `json:"finished_at,omitempty"`
	Status       string          `json:"status"`
	Error        string          `json:"error,omitempty"`
	Results      []ResultSummary `json:"results,omitempty"`
}

// ResultSummary is the stable JSON representation of an executor Result.
type ResultSummary struct {
	Package    string `json:"package"`
	Phase      string `json:"phase"`
	Stage      string `json:"stage,omitempty"`
	Status     string `json:"status"`
	ExitCode   int    `json:"exit_code"`
	DurationMs int64  `json:"duration_ms"`
	CacheHit   bool   `json:"cache_hit"`
	LogFile    string `json:"log_file,omitempty"`
	Diagnostic string `json:"diagnostic,omitempty"`
}

// NewPhaseRunSummary builds a summary for a direct phase invocation.
func NewPhaseRunSummary(opts RunOptions, results []Result, runErr error, started, finished time.Time) RunSummary {
	summary := RunSummary{
		SchemaVersion: RunSummarySchemaVersion,
		RunID:         opts.RunID,
		Kind:          "phase",
		Phase:         opts.Phase,
		Arguments:     opts.Arguments,
		StartedAt:     started.UTC().Format(time.RFC3339Nano),
		FinishedAt:    finished.UTC().Format(time.RFC3339Nano),
		Status:        "passed",
		Results:       SummarizeResults(results),
	}
	if runErr != nil {
		summary.Status = "failed"
		summary.Error = runErr.Error()
	}
	return summary
}

// SummarizeResults converts internal executor results into the public schema.
func SummarizeResults(results []Result) []ResultSummary {
	summaries := make([]ResultSummary, 0, len(results))
	for _, result := range results {
		status := "passed"
		switch {
		case result.CacheHit:
			status = "cached"
		case result.Error != nil || result.ExitCode != 0:
			status = "failed"
		case result.LogFile == "":
			status = "skipped"
		}
		summaries = append(summaries, ResultSummary{
			Package:    result.Package,
			Phase:      result.Phase,
			Stage:      result.Stage,
			Status:     status,
			ExitCode:   result.ExitCode,
			DurationMs: result.Duration.Milliseconds(),
			CacheHit:   result.CacheHit,
			LogFile:    result.LogFile,
			Diagnostic: result.Diagnostic,
		})
	}
	return summaries
}

// SummaryPath returns the durable path for a run summary.
func SummaryPath(wsRoot, runID string) string {
	return filepath.Join(wsRoot, workspace.MarkerDir, "runs", runID, "summary.json")
}

// WriteRunSummary atomically persists a run summary.
func WriteRunSummary(wsRoot string, summary RunSummary) (err error) {
	path := SummaryPath(wsRoot, summary.RunID)
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0755); err != nil {
		return fmt.Errorf("creating run summary directory: %w", err)
	}
	data, err := json.MarshalIndent(summary, "", "  ")
	if err != nil {
		return fmt.Errorf("marshaling run summary: %w", err)
	}
	data = append(data, '\n')
	tmp, err := os.CreateTemp(dir, ".summary-*.tmp")
	if err != nil {
		return fmt.Errorf("creating temporary run summary: %w", err)
	}
	tmpPath := tmp.Name()
	defer func() {
		if err != nil {
			if removeErr := os.Remove(tmpPath); removeErr != nil && !os.IsNotExist(removeErr) {
				err = errors.Join(err, fmt.Errorf("cleaning up temporary summary: %w", removeErr))
			}
		}
	}()
	_, writeErr := tmp.Write(data)
	if err := errors.Join(writeErr, tmp.Close()); err != nil {
		return fmt.Errorf("writing run summary: %w", err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("publishing run summary: %w", err)
	}
	return nil
}

// ReadRunSummary loads a previously persisted run summary.
func ReadRunSummary(wsRoot, runID string) (RunSummary, error) {
	var summary RunSummary
	data, err := os.ReadFile(SummaryPath(wsRoot, runID))
	if err != nil {
		return summary, err
	}
	if err := json.Unmarshal(data, &summary); err != nil {
		return summary, err
	}
	return summary, nil
}
