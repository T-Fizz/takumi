package executor

import (
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/tfitz/takumi/src/cache"
	"github.com/tfitz/takumi/src/workspace"
)

// Environment describes one package's runtime. Inspecting it never creates files.
type Environment struct {
	ws       *workspace.Info
	name     string
	Dir      string
	target   os.FileInfo
	Commands []string
}

func InspectEnvironment(ws *workspace.Info, name string) (*Environment, error) {
	pkg := ws.Packages[name]
	if pkg == nil {
		return nil, fmt.Errorf("unknown package %q", name)
	}
	if !filepath.IsLocal(name) || name == "." || strings.ContainsAny(name, "*?[]/\\:\x00") {
		return nil, fmt.Errorf("unsafe environment name %q", name)
	}
	env := &Environment{ws: ws, name: name, Dir: filepath.Join(ws.Root, workspace.MarkerDir, "envs", name)}
	if runtime := pkg.Config.Runtime; runtime != nil {
		env.Commands = runtime.Setup
	}
	dir := ws.Root
	for _, part := range []string{workspace.MarkerDir, "envs", name} {
		dir = filepath.Join(dir, part)
		info, err := os.Lstat(dir)
		if errors.Is(err, os.ErrNotExist) {
			return env, nil
		}
		if err != nil {
			return nil, err
		}
		if !info.IsDir() {
			return nil, fmt.Errorf("expected a directory, refusing file or symlink at %s", dir)
		}
		if dir == env.Dir {
			env.target = info
		}
	}
	return env, nil
}

// Exists reports whether the directory was present during inspection.
func (e *Environment) Exists() bool { return e.target != nil }

// Accept a single-quoted placeholder as well as the documented double quotes.
var setupPaths = strings.NewReplacer(
	"'{{env_dir}}'", `"${TAKUMI_ENV_DIR}"`,
	"{{env_dir}}", "${TAKUMI_ENV_DIR}",
)

// Setup runs only the manifest's commands. Pass the directory as data, so
// shell syntax in a checkout path cannot become part of a command.
func (e *Environment) Setup(ctx context.Context, stdout, stderr io.Writer) error {
	if len(e.Commands) == 0 {
		return fmt.Errorf("%s has no runtime.setup commands", e.name)
	}
	if err := e.invalidateCache(); err != nil {
		return err
	}
	for i, command := range e.Commands {
		script := setupPaths.Replace(command)
		cmd := exec.CommandContext(ctx, "sh", "-c", script)
		cmd.Dir = e.ws.Packages[e.name].Dir
		cmd.Env = append(cmd.Environ(), "TAKUMI_ENV_DIR="+e.Dir)
		cmd.Stdout, cmd.Stderr = stdout, stderr
		if err := cmd.Run(); err != nil {
			return fmt.Errorf("env setup for %s failed at command %d: %w", e.name, i+1, err)
		}
	}
	return nil
}

// Clean removes only the selected package directory. Root.RemoveAll does
// not follow links inside the environment.
func (e *Environment) Clean() (err error) {
	if !e.Exists() {
		return nil
	}
	root, err := os.OpenRoot(filepath.Dir(e.Dir))
	if err != nil {
		return err
	}
	defer func() { err = errors.Join(err, root.Close()) }()
	target, err := root.Lstat(e.name)
	if err != nil {
		return err
	}
	if !os.SameFile(e.target, target) {
		return fmt.Errorf("environment at %s changed since inspection", e.Dir)
	}
	if err := e.invalidateCache(); err != nil {
		return err
	}
	return root.RemoveAll(e.name)
}

// Runtime files live outside the source hash. Drop affected entries before
// starting, since even a failed install can leave a changed environment.
func (e *Environment) invalidateCache() error {
	store := cache.NewStore(e.ws.Root)
	names := append([]string{e.name}, e.ws.Graph().TransitiveDependents(e.name)...)
	for _, name := range names {
		for phase := range e.ws.Packages[name].Config.Phases {
			if err := store.Invalidate(name, phase); err != nil {
				return fmt.Errorf("invalidating cache for %s %s: %w", name, phase, err)
			}
		}
	}
	return nil
}
