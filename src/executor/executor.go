// Package executor runs build phases for packages in dependency order,
// with support for parallel execution within dependency levels.
package executor

import (
	"bytes"
	"encoding/json"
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
	"github.com/tfitz/takumi/src/graph"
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
	Diagnostic    string
	CacheHit      bool // true if this result was served from cache
}

// RunOptions controls execution behavior.
type RunOptions struct {
	Phase       string   // phase to run (build, test, or custom)
	Packages    []string // specific packages (nil = all)
	Arguments   []string // opaque arguments appended to each main phase command
	RunID       string   // optional caller-supplied run ID
	Stage       string   // optional pipeline stage name
	Parallel    bool     // run levels in parallel
	NoCache     bool     // skip cache lookup and force execution
	Quiet       bool     // suppress terminal output (log files still written)
	Verbose     bool     // stream complete output instead of the bounded default
	SkipSummary bool     // pipeline orchestration writes one aggregate summary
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
	if !opts.SkipSummary {
		defer func() {
			summary := NewPhaseRunSummary(opts, results, runErr, started, time.Now())
			if err := WriteRunSummary(ws.Root, summary); err != nil && runErr == nil {
				runErr = fmt.Errorf("writing run summary: %w", err)
			}
		}()
	}

	// Build graph
	g := graph.New()
	for name, pkg := range ws.Packages {
		g.AddNode(name, pkg.Config.Dependencies)
	}

	levels, err := g.Sort()
	if err != nil {
		return nil, err
	}

	// Filter to requested packages if specified
	targetSet := make(map[string]bool)
	if len(opts.Packages) > 0 {
		for _, p := range opts.Packages {
			targetSet[p] = true
		}
	}

	store := cache.NewStore(ws.Root)
	cacheKeys := make(map[string]string) // pkgName → cache key (populated per level)

	var allResults []Result

	for _, level := range levels {
		// Filter packages in this level
		var levelPkgs []string
		for _, name := range level.Packages {
			if len(targetSet) > 0 && !targetSet[name] {
				continue
			}
			if _, exists := ws.Packages[name]; !exists {
				continue
			}
			levelPkgs = append(levelPkgs, name)
		}

		if len(levelPkgs) == 0 {
			continue
		}

		if opts.Parallel && len(levelPkgs) > 1 {
			results := runParallelCached(ws, levelPkgs, opts, store, cacheKeys)
			allResults = append(allResults, results...)
		} else {
			for _, name := range levelPkgs {
				result := runCached(ws, name, opts, store, cacheKeys)
				allResults = append(allResults, result)
			}
		}

		// Check for failures — stop if any package in this level failed
		for _, r := range allResults {
			if r.Error != nil || r.ExitCode != 0 {
				return allResults, fmt.Errorf("phase %q failed for package %q", opts.Phase, r.Package)
			}
		}
	}

	return allResults, nil
}

// runCached checks the cache before running a phase. On cache hit the phase
// is skipped; on miss the phase runs and a successful result is cached.
func runCached(ws *workspace.Info, pkgName string, opts RunOptions, store *cache.Store, cacheKeys map[string]string) Result {
	pkg := ws.Packages[pkgName]

	// Skip cache for packages that don't define this phase
	if pkg.Config.Phases[opts.Phase] == nil {
		return runPhase(ws, pkgName, opts)
	}

	// Build dependency keys from earlier levels (already populated)
	depKeys := make(map[string]string)
	for _, dep := range pkg.Config.Dependencies {
		if key, ok := cacheKeys[dep]; ok {
			depKeys[dep] = key
		}
	}

	configPath := filepath.Join(pkg.Dir, workspace.PackageFile)
	key, fileCount, err := cache.ComputeKey(pkg.Dir, configPath, opts.Phase, depKeys, ws.Config.Workspace.Ignore, opts.Arguments)
	if err != nil {
		// Can't compute key — run without caching
		return runPhase(ws, pkgName, opts)
	}
	cacheKeys[pkgName] = key

	// Check cache
	if !opts.NoCache {
		if entry := store.Lookup(pkgName, opts.Phase); entry != nil && entry.Key == key {
			return Result{
				Package:  pkgName,
				Phase:    opts.Phase,
				Stage:    opts.Stage,
				RunID:    opts.RunID,
				CacheHit: true,
			}
		}
	}

	// Cache miss — run the phase
	result := runPhase(ws, pkgName, opts)

	// On success, write cache entry
	if result.Error == nil && result.ExitCode == 0 {
		store.Write(&cache.Entry{
			Key:        key,
			Package:    pkgName,
			Phase:      opts.Phase,
			Timestamp:  time.Now().Format(time.RFC3339),
			DurationMs: result.Duration.Milliseconds(),
			FileCount:  fileCount,
		})
	}

	return result
}

// runParallelCached runs cache-aware execution for a set of packages concurrently.
// All packages in a level read from cacheKeys (populated by earlier levels)
// and their own keys are merged back after all goroutines complete.
func runParallelCached(ws *workspace.Info, packages []string, opts RunOptions, store *cache.Store, cacheKeys map[string]string) []Result {
	type resultWithKey struct {
		result Result
		key    string
	}
	entries := make([]resultWithKey, len(packages))
	var wg sync.WaitGroup

	// Snapshot cacheKeys for safe concurrent reads (earlier levels only)
	snapshot := make(map[string]string, len(cacheKeys))
	for k, v := range cacheKeys {
		snapshot[k] = v
	}

	for i, name := range packages {
		wg.Add(1)
		go func(idx int, pkgName string) {
			defer wg.Done()
			// Use a local copy that won't write to shared map
			localKeys := make(map[string]string, len(snapshot))
			for k, v := range snapshot {
				localKeys[k] = v
			}
			entries[idx] = resultWithKey{
				result: runCachedLocal(ws, pkgName, opts, store, localKeys),
				key:    localKeys[pkgName],
			}
		}(i, name)
	}
	wg.Wait()

	// Merge keys back into shared map
	results := make([]Result, len(packages))
	for i, e := range entries {
		results[i] = e.result
		if e.key != "" {
			cacheKeys[packages[i]] = e.key
		}
	}
	return results
}

// runCachedLocal is the same as runCached but writes to a local key map
// instead of the shared one, making it safe for concurrent use.
func runCachedLocal(ws *workspace.Info, pkgName string, opts RunOptions, store *cache.Store, localKeys map[string]string) Result {
	pkg := ws.Packages[pkgName]

	if pkg.Config.Phases[opts.Phase] == nil {
		return runPhase(ws, pkgName, opts)
	}

	depKeys := make(map[string]string)
	for _, dep := range pkg.Config.Dependencies {
		if key, ok := localKeys[dep]; ok {
			depKeys[dep] = key
		}
	}

	configPath := filepath.Join(pkg.Dir, workspace.PackageFile)
	key, fileCount, err := cache.ComputeKey(pkg.Dir, configPath, opts.Phase, depKeys, ws.Config.Workspace.Ignore, opts.Arguments)
	if err != nil {
		return runPhase(ws, pkgName, opts)
	}
	localKeys[pkgName] = key

	if !opts.NoCache {
		if entry := store.Lookup(pkgName, opts.Phase); entry != nil && entry.Key == key {
			return Result{
				Package:  pkgName,
				Phase:    opts.Phase,
				Stage:    opts.Stage,
				RunID:    opts.RunID,
				CacheHit: true,
			}
		}
	}

	result := runPhase(ws, pkgName, opts)

	if result.Error == nil && result.ExitCode == 0 {
		store.Write(&cache.Entry{
			Key:        key,
			Package:    pkgName,
			Phase:      opts.Phase,
			Timestamp:  time.Now().Format(time.RFC3339),
			DurationMs: result.Duration.Milliseconds(),
			FileCount:  fileCount,
		})
	}

	return result
}

// runPhase executes all commands for a single phase of a single package.
func runPhase(ws *workspace.Info, pkgName string, opts RunOptions) Result {
	pkg := ws.Packages[pkgName]
	phase := opts.Phase
	start := time.Now()

	result := Result{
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
	os.MkdirAll(logDir, 0755)
	logPath := filepath.Join(logDir, fmt.Sprintf("%s.%s.log", pkgName, phase))
	logFile, err := os.Create(logPath)
	if err != nil {
		result.Error = fmt.Errorf("creating log file: %w", err)
		result.Duration = time.Since(start)
		return result
	}
	defer logFile.Close()
	result.LogFile = logPath
	_ = updateLatestLog(logRoot, logPath, pkgName, phase)

	// Write header to log
	fmt.Fprintf(logFile, "# takumi %s %s\n", phase, pkgName)
	fmt.Fprintf(logFile, "# started: %s\n", start.Format(time.RFC3339))
	fmt.Fprintf(logFile, "# run: %s\n", opts.RunID)
	fmt.Fprintf(logFile, "# cwd: %s\n\n", pkg.Dir)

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

	var tail tailBuffer
	tail.limit = failureExcerptLimit
	budget := &outputBudget{remaining: defaultTerminalOutputLimit, notice: "output truncated; full log: " + logPath}

	runCommand := func(cmdStr string, passArguments bool) error {
		fmt.Fprintf(logFile, "$ %s\n", formatLoggedCommand(cmdStr, passArguments, opts.Arguments))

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

		// Tee stdout/stderr to both log file and prefixed terminal output
		prefix := ui.Muted.Render(fmt.Sprintf("[%s] ", pkgName))
		termOut := io.Writer(os.Stdout)
		termErr := io.Writer(os.Stderr)
		if opts.Quiet {
			termOut = io.Discard
			termErr = io.Discard
		}
		stdout := io.Writer(&prefixWriter{prefix: prefix, w: termOut})
		stderr := io.Writer(&prefixWriter{prefix: prefix, w: termErr})
		if !opts.Verbose && !opts.Quiet {
			stdout = &budgetWriter{budget: budget, w: stdout}
			stderr = &budgetWriter{budget: budget, w: stderr}
		}
		cmd.Stdout = io.MultiWriter(logFile, &tail, stdout)
		cmd.Stderr = io.MultiWriter(logFile, &tail, stderr)

		if err := cmd.Run(); err != nil {
			result.ExitCode = -1
			if cmd.ProcessState != nil {
				result.ExitCode = cmd.ProcessState.ExitCode()
			}
			result.Error = err
			result.Duration = time.Since(start)
			result.OutputExcerpt = strings.TrimSpace(tail.String())
			result.Diagnostic = diagnoseFailure(result.OutputExcerpt)

			fmt.Fprintf(logFile, "\n# exit code: %d\n", result.ExitCode)
			fmt.Fprintf(logFile, "# duration: %s\n", result.Duration)
			return err
		}
		fmt.Fprintln(logFile)
		return nil
	}

	// Run commands: pre → commands → post. Opaque passthrough arguments
	// are intentionally applied only to the main commands.
	for _, cmdStr := range phaseConfig.Pre {
		if err := runCommand(cmdStr, false); err != nil {
			return result
		}
	}
	for _, cmdStr := range phaseConfig.Commands {
		if err := runCommand(cmdStr, true); err != nil {
			return result
		}
	}
	for _, cmdStr := range phaseConfig.Post {
		if err := runCommand(cmdStr, false); err != nil {
			return result
		}
	}

	result.Duration = time.Since(start)
	fmt.Fprintf(logFile, "# exit code: 0\n")
	fmt.Fprintf(logFile, "# duration: %s\n", result.Duration)
	return result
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

// RecordMetrics appends results to .takumi/metrics.json.
func RecordMetrics(wsRoot string, results []Result) error {
	metricsPath := filepath.Join(wsRoot, workspace.MarkerDir, "metrics.json")

	var metrics MetricsFile
	if data, err := os.ReadFile(metricsPath); err == nil {
		if err := json.Unmarshal(data, &metrics); err != nil {
			metrics = MetricsFile{} // reset on corrupt data
		}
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
