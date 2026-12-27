package executor

import (
	"fmt"
	"path/filepath"
	"sync"

	"github.com/tfitz/takumi/src/cache"
	"github.com/tfitz/takumi/src/graph"
	"github.com/tfitz/takumi/src/workspace"
)

// PhasePlan is shared by execution and dry runs. Its keys are valid for one run.
type PhasePlan struct {
	Levels []graph.Level
	store  *cache.Store
	phase  string
	keys   map[string]func() CacheStatus
}

// PlanPhase checks the graph for cycles before following dependency edges.
// Selecting a subset limits execution, but every dependency remains an input.
func PlanPhase(ws *workspace.Info, opts RunOptions) (*PhasePlan, error) {
	g := graph.New()
	for name, pkg := range ws.Packages {
		g.AddNode(name, pkg.Config.Dependencies)
	}
	levels, err := g.Sort()
	if err != nil {
		return nil, err
	}

	plan := &PhasePlan{
		store: cache.NewStore(ws.Root),
		phase: opts.Phase,
		keys:  make(map[string]func() CacheStatus),
	}
	selected := make(map[string]bool)
	for _, name := range opts.Packages {
		selected[name] = true
	}

	// Defer hashing until a cacheable package needs it. Parallel consumers
	// of the same dependency share one computation, even in a diamond graph.
	sharedKey := sync.OnceValues(func() (string, error) {
		return cache.WorkspaceKey(ws.Root, ws.Config.Workspace.VersionSet.File)
	})
	for _, level := range levels {
		var packages []string
		for _, name := range level.Packages {
			plan.keys[name] = sync.OnceValue(func() CacheStatus {
				return plan.packageKey(ws, name, opts, sharedKey)
			})
			if len(selected) == 0 || selected[name] {
				packages = append(packages, name)
			}
		}
		if len(packages) > 0 {
			plan.Levels = append(plan.Levels, graph.Level{Index: level.Index, Packages: packages})
		}
	}
	return plan, nil
}

func (p *PhasePlan) packageKey(ws *workspace.Info, name string, opts RunOptions, sharedKey func() (string, error)) CacheStatus {
	pkg := ws.Packages[name]
	phase := pkg.Config.Phases[opts.Phase]
	if opts.NoCache || (phase != nil && phase.Cache != nil && !*phase.Cache) {
		return CacheStatus{Reason: "cache disabled"}
	}

	// A dependency without this phase still contributes its source files.
	// A dependency that disables caching makes its consumers uncacheable.
	deps := make(map[string]string)
	for _, dep := range pkg.Config.Dependencies {
		getKey := p.keys[dep]
		if getKey == nil {
			return CacheStatus{Err: fmt.Errorf("missing dependency %q", dep)}
		}
		input := getKey()
		if input.Err != nil {
			return CacheStatus{Err: fmt.Errorf("dependency %q: %w", dep, input.Err)}
		}
		if input.Key == "" {
			return CacheStatus{Reason: fmt.Sprintf("cache disabled for dependency %q", dep)}
		}
		deps[dep] = input.Key
	}

	workspaceKey, err := sharedKey()
	if err != nil {
		return CacheStatus{Err: err}
	}
	path := filepath.Join(pkg.Dir, workspace.PackageFile)
	key, count, err := cache.ComputeKey(pkg.Dir, path, opts.Phase, deps, ws.Config.Workspace.Ignore, opts.Arguments)
	if err != nil {
		return CacheStatus{Err: err}
	}
	return CacheStatus{Key: workspaceKey + ":" + key, FileCount: count}
}

// CacheStatus explains a hit or why the phase needs to run.
type CacheStatus struct {
	Key       string
	FileCount int
	Hit       bool
	Reason    string
	Err       error
}

// Lookup only checks the store when all inputs have a key.
func (p *PhasePlan) Lookup(name string) CacheStatus {
	getKey := p.keys[name]
	if getKey == nil {
		return CacheStatus{Reason: fmt.Sprintf("unknown package %q", name)}
	}
	status := getKey()
	if status.Err != nil {
		status.Reason = "cache unavailable: " + status.Err.Error()
	}
	if status.Key == "" {
		return status
	}

	entry := p.store.Lookup(name, p.phase)
	switch {
	case entry == nil:
		status.Reason = "no cache entry"
	case entry.Key != status.Key:
		status.Reason = "content changed"
	default:
		status.Hit = true
	}
	return status
}
