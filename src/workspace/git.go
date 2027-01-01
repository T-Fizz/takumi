package workspace

import (
	"errors"
	"fmt"
	"os/exec"
	"path/filepath"
	"strings"
)

// ChangedFiles returns files changed since the given git ref.
// Falls back to working tree diff if the ref comparison fails.
func ChangedFiles(wsRoot, since string) ([]string, error) {
	files, err := diffFiles(wsRoot, since)
	if err == nil || strings.HasPrefix(since, "-") {
		return files, err
	}
	return diffFiles(wsRoot, "")
}

// Use a NUL separator for paths containing whitespace or newlines. A move
// between packages changes both the old and new paths.
func diffFiles(root, since string) ([]string, error) {
	if strings.HasPrefix(since, "-") {
		return nil, errors.New("expected a Git ref, got an option")
	}
	args := []string{"diff", "--relative", "--no-renames", "--name-only", "-z"}
	if since != "" {
		args = append(args, since)
	}
	cmd := exec.Command("git", append(args, "--")...)
	cmd.Dir = root
	out, err := cmd.Output()
	if err != nil {
		return nil, fmt.Errorf("git diff against %q: %w", since, err)
	}
	if len(out) == 0 {
		return []string{}, nil
	}
	return strings.Split(strings.TrimSuffix(string(out), "\x00"), "\x00"), nil
}

// MapFilesToPackages determines which packages contain the given files.
// File paths may be relative to the workspace root or absolute.
func MapFilesToPackages(ws *Info, files []string) map[string]bool {
	affected := make(map[string]bool)
	for _, file := range files {
		absPath := file
		if !filepath.IsAbs(file) {
			absPath = filepath.Join(ws.Root, file)
		}
		for name, pkg := range ws.Packages {
			rel, err := filepath.Rel(pkg.Dir, absPath)
			if err != nil {
				continue
			}
			if filepath.IsLocal(rel) {
				affected[name] = true
			}
		}
	}
	return affected
}
