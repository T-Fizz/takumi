// Package executor runs build phases for packages in dependency order,
// with support for parallel execution within dependency levels.
package executor

import (
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/tfitz/takumi/src/cache"
	"github.com/tfitz/takumi/src/ui"
	"github.com/tfitz/takumi/src/workspace"
)

// Result captures the outcome of running a phase for a package.
type Result struct {
	Package       string
	Phase         string
	Stage         string
	RunID         string
	ExitCode      int
	Duration      time.Duration
	Error         error
	LogFile       string
	OutputExcerpt string
	Output        string `json:"-"` // bounded command output for callers that request capture
	Diagnostic    string
	CacheHit      bool // true if this result was served from cache
}

// RunOptions controls execution behavior.
type RunOptions struct {
	Phase         string   // phase to run (build, test, or custom)
	Packages      []string // specific packages (nil = all)
	Arguments     []string // opaque arguments appended to each main phase command
	RunID         string   // optional caller-supplied run ID
	Stage         string   // optional pipeline stage name
	Parallel      bool     // run levels in parallel
	NoCache       bool     // bypass cache reads, writes and hashing
	Quiet         bool     // suppress terminal output (log files still written)
	CaptureOutput bool     // collect stdout and stderr without writing to the terminal
	Verbose       bool     // stream complete output instead of the bounded default
	SkipSummary   bool     // pipeline orchestration writes one aggregate summary
}

const (
	defaultTerminalOutputLimit = 64 * 1024
	failureExcerptLimit        = 2 * 1024
)

var runSequence atomic.Uint64

// Run executes a phase across workspace packages in dependency order.
// When caching is enabled (the default), packages with unchanged source
// files, config, and dependencies are skipped automatically.
func Run(ws *workspace.Info, opts RunOptions) (results []Result, runErr error) {
	started := time.Now()
	if opts.RunID == "" {
		opts.RunID = NewRunID()
	}
	if opts.RunID == "." || opts.RunID == ".." || filepath.Base(opts.RunID) != opts.RunID {
		return nil, fmt.Errorf("invalid run ID %q", opts.RunID)
	}
	if opts.Stage != "" && (opts.Stage == "." || opts.Stage == ".." || filepath.Base(opts.Stage) != opts.Stage) {
		return nil, fmt.Errorf("invalid stage name %q", opts.Stage)
	}
	defer func() {
		recordExecutedPhases(ws.Root, results)
		if opts.SkipSummary {
			return
		}
		summary := NewPhaseRunSummary(opts, results, runErr, started, time.Now())
		if err := WriteRunSummary(ws.Root, summary); err != nil {
			runErr = errors.Join(runErr, fmt.Errorf("writing run summary: %w", err))
		}
	}()

	plan, err := PlanPhase(ws, opts)
	if err != nil {
		return nil, err
	}

	var allResults []Result
	for _, level := range plan.Levels {
		results := runLevel(ws, level.Packages, opts, plan)
		allResults = append(allResults, results...)

		// Check for failures — stop if any package in this level failed
		for _, r := range results {
			if r.Error != nil {
				return allResults, fmt.Errorf("phase %q failed for package %q: %w", opts.Phase, r.Package, r.Error)
			}
			if r.ExitCode != 0 {
				return allResults, fmt.Errorf("phase %q failed for package %q", opts.Phase, r.Package)
			}
		}
	}

	return allResults, nil
}

// runLevel preserves package order even when workers finish out of order.
func runLevel(ws *workspace.Info, packages []string, opts RunOptions, plan *PhasePlan) []Result {
	results := make([]Result, len(packages))
	var wg sync.WaitGroup
	for i, name := range packages {
		run := func() {
			results[i] = runCached(ws, name, opts, plan)
		}
		if opts.Parallel && len(packages) > 1 {
			wg.Go(run)
		} else {
			run()
		}
	}
	wg.Wait()
	return results
}

func runCached(ws *workspace.Info, name string, opts RunOptions, plan *PhasePlan) Result {
	if ws.Packages[name].Config.Phases[opts.Phase] == nil {
		return runPhase(ws, name, opts)
	}
	status := plan.Lookup(name)
	if status.Err != nil {
		ui.Log.Warn("Running without cache", "package", name, "phase", opts.Phase, "error", status.Err)
	}
	if status.Hit {
		return Result{
			Package:  name,
			Phase:    opts.Phase,
			Stage:    opts.Stage,
			RunID:    opts.RunID,
			CacheHit: true,
		}
	}

	result := runPhase(ws, name, opts)
	if status.Key != "" && result.Error == nil && result.ExitCode == 0 {
		entry := &cache.Entry{
			Key:        status.Key,
			Package:    name,
			Phase:      opts.Phase,
			Timestamp:  time.Now().Format(time.RFC3339),
			DurationMs: result.Duration.Milliseconds(),
			FileCount:  status.FileCount,
		}
		if err := plan.store.Write(entry); err != nil {
			ui.Log.Warn("Could not cache successful phase", "package", name, "phase", opts.Phase, "error", err)
		}
	}
	return result
}

// runPhase executes all commands for a single phase of a single package.
func runPhase(ws *workspace.Info, pkgName string, opts RunOptions) (result Result) {
	pkg := ws.Packages[pkgName]
	phase := opts.Phase
	start := time.Now()

	result = Result{
		Package: pkgName,
		Phase:   phase,
		Stage:   opts.Stage,
		RunID:   opts.RunID,
	}

	phaseConfig := pkg.Config.Phases[phase]
	if phaseConfig == nil {
		// No phase defined — skip silently
		result.Duration = time.Since(start)
		return result
	}

	// Prepare log file
	logRoot := filepath.Join(ws.Root, workspace.MarkerDir, "logs")
	logDir := filepath.Join(logRoot, opts.RunID)
	if opts.Stage != "" {
		logDir = filepath.Join(logDir, opts.Stage)
	}
	if err := os.MkdirAll(logDir, 0755); err != nil {
		result.Error = fmt.Errorf("creating log file directory: %w", err)
		result.Duration = time.Since(start)
		return result
	}
	logPath := filepath.Join(logDir, fmt.Sprintf("%s.%s.log", pkgName, phase))
	logFile, err := os.Create(logPath)
	if err != nil {
		result.Error = fmt.Errorf("creating log file: %w", err)
		result.Duration = time.Since(start)
		return result
	}
	defer func() {
		if err := logFile.Close(); err != nil {
			result.Error = errors.Join(result.Error, fmt.Errorf("closing phase log: %w", err))
		}
	}()
	result.LogFile = logPath
	if err := updateLatestLog(logRoot, logPath, pkgName, phase); err != nil {
		ui.Log.Warn("Could not update latest log link", "log", logPath, "error", err)
	}

	if _, err := fmt.Fprintf(logFile, "# takumi %s %s\n# started: %s\n# run: %s\n# cwd: %s\n\n",
		phase, pkgName, start.Format(time.RFC3339), opts.RunID, pkg.Dir); err != nil {
		result.Error = fmt.Errorf("writing phase log header: %w", err)
		result.Duration = time.Since(start)
		return result
	}

	// Build env vars
	env := os.Environ()
	if pkg.Config.Runtime != nil {
		envDir := filepath.Join(ws.Root, workspace.MarkerDir, "envs", pkgName)
		for k, v := range pkg.Config.Runtime.Env {
			// Substitute {{env_dir}}
			v = strings.ReplaceAll(v, "{{env_dir}}", envDir)
			env = append(env, k+"="+v)
		}
	}

	tail := &tailBuffer{limit: failureExcerptLimit}
	var captured bytes.Buffer
	stdout, stderr := phaseWriters(opts, pkgName, logFile, tail, &captured)

	runCommand := func(cmdStr string, passArguments bool) error {
		if _, err := fmt.Fprintf(logFile, "$ %s\n", formatLoggedCommand(cmdStr, passArguments, opts.Arguments)); err != nil {
			return fmt.Errorf("logging phase command: %w", err)
		}

		script := cmdStr
		shellArgs := []string{"-c", script}
		if passArguments && len(opts.Arguments) > 0 {
			// Pass arguments through positional parameters rather than interpolating
			// them into the shell program. This keeps arbitrary values opaque.
			script += ` "$@"`
			shellArgs = []string{"-c", script, "takumi-phase"}
			shellArgs = append(shellArgs, opts.Arguments...)
		}

		cmd := exec.Command("sh", shellArgs...)
		cmd.Dir = pkg.Dir
		cmd.Env = env

		cmd.Stdout = stdout
		cmd.Stderr = stderr

		if err := cmd.Run(); err != nil {
			result.ExitCode = -1
			if cmd.ProcessState != nil {
				result.ExitCode = cmd.ProcessState.ExitCode()
			}
			result.OutputExcerpt = strings.TrimSpace(tail.String())
			result.Diagnostic = diagnoseFailure(result.OutputExcerpt)
			return err
		}
		if _, err := fmt.Fprintln(logFile); err != nil {
			return fmt.Errorf("writing phase log: %w", err)
		}
		return nil
	}

	// Only the main commands receive passthrough arguments.
	runGroup := func(commands []string, passArguments bool) error {
		for _, command := range commands {
			if err := runCommand(command, passArguments); err != nil {
				return err
			}
		}
		return nil
	}
	result.Error = runGroup(phaseConfig.Pre, false)
	if result.Error == nil {
		result.Error = runGroup(phaseConfig.Commands, true)
	}
	if result.Error == nil {
		result.Error = runGroup(phaseConfig.Post, false)
	}

	result.Output = captured.String()
	result.Duration = time.Since(start)
	if _, err := fmt.Fprintf(logFile, "\n# exit code: %d\n# duration: %s\n", result.ExitCode, result.Duration); err != nil {
		result.Error = errors.Join(result.Error, fmt.Errorf("writing phase log footer: %w", err))
	}
	return result
}

// phaseWriters keeps the full log and failure excerpt in every mode. The
// output limit applies to the whole phase, including pre and post commands.
func phaseWriters(opts RunOptions, pkg string, log *os.File, tail *tailBuffer, captured *bytes.Buffer) (io.Writer, io.Writer) {
	budget := &outputBudget{
		remaining: defaultTerminalOutputLimit,
		notice:    "output truncated; full log: " + log.Name(),
	}
	if opts.CaptureOutput {
		combined := io.MultiWriter(log, tail, &budgetWriter{budget: budget, w: captured})
		return combined, combined
	}
	if opts.Quiet {
		combined := io.MultiWriter(log, tail)
		return combined, combined
	}

	prefix := ui.Muted.Render(fmt.Sprintf("[%s] ", pkg))
	terminal := func(out io.Writer) io.Writer {
		var stream io.Writer = &prefixWriter{prefix: prefix, w: out}
		if !opts.Verbose {
			stream = &budgetWriter{budget: budget, w: stream}
		}
		return io.MultiWriter(log, tail, stream)
	}
	return terminal(os.Stdout), terminal(os.Stderr)
}

// NewRunID creates a process-unique, time-sortable run identifier.
func NewRunID() string {
	return fmt.Sprintf("%s-%d-%06d",
		time.Now().UTC().Format("20060102T150405.000000000Z"),
		os.Getpid(), runSequence.Add(1))
}

func updateLatestLog(logRoot, logPath, pkgName, phase string) error {
	latest := filepath.Join(logRoot, fmt.Sprintf("%s.%s.log", pkgName, phase))
	if err := os.Remove(latest); err != nil && !os.IsNotExist(err) {
		return err
	}
	rel, err := filepath.Rel(logRoot, logPath)
	if err == nil {
		if err := os.Symlink(rel, latest); err == nil {
			return nil
		}
	}
	return os.Link(logPath, latest)
}

func formatLoggedCommand(command string, passArguments bool, arguments []string) string {
	if !passArguments || len(arguments) == 0 {
		return command
	}
	var b strings.Builder
	b.WriteString(command)
	b.WriteString(" --")
	for _, arg := range arguments {
		fmt.Fprintf(&b, " %q", arg)
	}
	return b.String()
}

func diagnoseFailure(excerpt string) string {
	text := strings.ToLower(excerpt)
	switch {
	case strings.Contains(text, "operation not permitted"), strings.Contains(text, "permission denied"), strings.Contains(text, "eperm"), strings.Contains(text, "eacces"):
		return "The execution environment may be blocking an operation required by this command; retry under an appropriate execution policy."
	case strings.Contains(text, "network is unreachable"), strings.Contains(text, "could not resolve host"), strings.Contains(text, "temporary failure in name resolution"):
		return "A network dependency appears unavailable in the current execution environment."
	default:
		return ""
	}
}

type tailBuffer struct {
	mu    sync.Mutex
	buf   []byte
	limit int
}

func (b *tailBuffer) Write(p []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.buf = append(b.buf, p...)
	if len(b.buf) > b.limit {
		b.buf = append([]byte(nil), b.buf[len(b.buf)-b.limit:]...)
	}
	return len(p), nil
}

func (b *tailBuffer) String() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return string(bytes.Clone(b.buf))
}

type outputBudget struct {
	mu        sync.Mutex
	remaining int
	notified  bool
	notice    string
}

type budgetWriter struct {
	budget *outputBudget
	w      io.Writer
}

func (w *budgetWriter) Write(p []byte) (int, error) {
	w.budget.mu.Lock()
	defer w.budget.mu.Unlock()

	originalLen := len(p)
	written := 0
	if w.budget.remaining > 0 {
		n := len(p)
		if n > w.budget.remaining {
			n = w.budget.remaining
		}
		if _, err := w.w.Write(p[:n]); err != nil {
			return 0, err
		}
		written = n
		w.budget.remaining -= n
	}
	if written < originalLen && !w.budget.notified {
		w.budget.notified = true
		if _, err := fmt.Fprintf(w.w, "\n... %s\n", w.budget.notice); err != nil {
			return 0, err
		}
	}
	return originalLen, nil
}

// prefixWriter prepends a prefix to each line written.
type prefixWriter struct {
	prefix string
	w      io.Writer
	atBOL  bool // at beginning of line
}

func (pw *prefixWriter) Write(p []byte) (n int, err error) {
	for _, b := range p {
		if pw.atBOL || !pw.atBOL && b != '\n' {
			if pw.atBOL {
				_, err = fmt.Fprint(pw.w, pw.prefix)
				if err != nil {
					return n, err
				}
			}
			pw.atBOL = false
		}
		_, err = pw.w.Write([]byte{b})
		if err != nil {
			return n, err
		}
		n++
		if b == '\n' {
			pw.atBOL = true
		}
	}
	return n, nil
}

// MetricsEntry is a single build telemetry record.
type MetricsEntry struct {
	Timestamp  string `json:"timestamp"`
	RunID      string `json:"run_id,omitempty"`
	Stage      string `json:"stage,omitempty"`
	Phase      string `json:"phase"`
	Package    string `json:"package"`
	DurationMs int64  `json:"duration_ms"`
	ExitCode   int    `json:"exit_code"`
}

// MetricsFile is the top-level .takumi/metrics.json structure.
type MetricsFile struct {
	Runs []MetricsEntry `json:"runs"`
}

// Metrics are optional. Report a storage failure without changing the command
// outcome, especially for side effects that cannot safely be retried.
func recordExecutedPhases(root string, results []Result) {
	var executed []Result
	for _, result := range results {
		if !result.CacheHit && result.LogFile != "" {
			executed = append(executed, result)
		}
	}
	if len(executed) == 0 {
		return
	}
	if err := RecordMetrics(root, executed); err != nil {
		ui.Log.Warn("Could not record phase metrics", "phase", executed[0].Phase, "error", err)
	}
}

// RecordMetrics appends results to .takumi/metrics.json.
func RecordMetrics(wsRoot string, results []Result) error {
	metricsPath := filepath.Join(wsRoot, workspace.MarkerDir, "metrics.json")

	var metrics MetricsFile
	if data, err := os.ReadFile(metricsPath); err == nil {
		if err := json.Unmarshal(data, &metrics); err != nil {
			ui.Log.Warn("Resetting invalid metrics file", "path", metricsPath, "error", err)
			metrics = MetricsFile{}
		}
	} else if !os.IsNotExist(err) {
		return fmt.Errorf("reading metrics: %w", err)
	}

	for _, r := range results {
		metrics.Runs = append(metrics.Runs, MetricsEntry{
			Timestamp:  time.Now().Format(time.RFC3339),
			RunID:      r.RunID,
			Stage:      r.Stage,
			Phase:      r.Phase,
			Package:    r.Package,
			DurationMs: r.Duration.Milliseconds(),
			ExitCode:   r.ExitCode,
		})
	}

	data, err := json.MarshalIndent(metrics, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(metricsPath, data, 0644)
}
