package workspace

import (
	"maps"
	"slices"

	"github.com/tfitz/takumi/src/graph"
)

// Graph uses the same dependency edges for reporting and execution.
func (ws *Info) Graph() *graph.Graph {
	g := graph.New()
	for name, pkg := range ws.Packages {
		g.AddNode(name, pkg.Config.Dependencies)
	}
	return g
}

type Impact struct {
	Since        string   `json:"since"`
	ChangedFiles int      `json:"changed_files"`
	Direct       []string `json:"direct"`
	Downstream   []string `json:"downstream"`
}

func (ws *Info) Affected(since string) (Impact, error) {
	files, err := diffFiles(ws.Root, since)
	if err != nil {
		return Impact{}, err
	}
	direct := MapFilesToPackages(ws, files)
	g := ws.Graph()
	downstream := make(map[string]bool)
	for name := range direct {
		for _, consumer := range g.TransitiveDependents(name) {
			if !direct[consumer] {
				downstream[consumer] = true
			}
		}
	}
	return Impact{
		Since:        since,
		ChangedFiles: len(files),
		Direct:       sortedNames(direct),
		Downstream:   sortedNames(downstream),
	}, nil
}

// Keep empty lists as [] in JSON so callers can iterate without a null check.
func sortedNames(set map[string]bool) []string {
	names := slices.AppendSeq(make([]string, 0, len(set)), maps.Keys(set))
	slices.Sort(names)
	return names
}

type GraphReport struct {
	Levels       [][]string          `json:"levels"`
	Dependencies map[string][]string `json:"dependencies"`
}

// DependencyGraph lists declared dependencies, including unresolved names.
// Only packages present in the workspace participate in build order.
func (ws *Info) DependencyGraph() (GraphReport, error) {
	g := ws.Graph()
	levels, err := g.Sort()
	if err != nil {
		return GraphReport{}, err
	}
	report := GraphReport{Levels: make([][]string, len(levels)), Dependencies: make(map[string][]string)}
	for i, level := range levels {
		slices.Sort(level.Packages)
		report.Levels[i] = level.Packages
		for _, name := range level.Packages {
			deps := append([]string{}, g.DepsOf(name)...)
			slices.Sort(deps)
			report.Dependencies[name] = deps
		}
	}
	return report, nil
}
