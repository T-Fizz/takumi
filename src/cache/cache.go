// Package cache hashes workspace and package inputs and stores successful phase keys.
package cache

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"sort"
	"strings"

	"github.com/tfitz/takumi/src/ui"
)

// TakumiVersion is set once by the CLI at startup from the release version.
var TakumiVersion = "dev"

// WorkspaceKey covers inputs shared by all packages, including packages in
// subdirectories. Only the default version file may be absent.
func WorkspaceKey(root, versionFile string) (string, error) {
	h := sha256.New()
	fmt.Fprintf(h, "takumi:%s:%s:%s\n", TakumiVersion, runtime.GOOS, runtime.GOARCH)
	cfg, err := hashFile(filepath.Join(root, "takumi.yaml"))
	if err != nil {
		return "", fmt.Errorf("hashing workspace manifest: %w", err)
	}
	fmt.Fprintf(h, "workspace:%s\n", cfg)

	optional := versionFile == ""
	if optional {
		versionFile = "takumi-versions.yaml"
	}
	pins, err := hashFile(filepath.Join(root, versionFile))
	if err != nil && (!optional || !os.IsNotExist(err)) {
		return "", fmt.Errorf("hashing version set: %w", err)
	}
	fmt.Fprintf(h, "versions:%s\n", pins)
	return hex.EncodeToString(h.Sum(nil)), nil
}

// Entry records the cache state for one (package, phase) pair.
type Entry struct {
	Key        string `json:"key"`
	Package    string `json:"package"`
	Phase      string `json:"phase"`
	Timestamp  string `json:"timestamp"`
	DurationMs int64  `json:"duration_ms"`
	FileCount  int    `json:"file_count"`
}

// Store manages the .takumi/cache/ directory.
type Store struct {
	Dir string
}

// NewStore creates a cache store at wsRoot/.takumi/cache/.
func NewStore(wsRoot string) *Store {
	return &Store{Dir: filepath.Join(wsRoot, ".takumi", "cache")}
}

// Lookup reads the stored cache entry for (pkg, phase).
// Returns nil on miss, corrupt data, or any read error.
func (s *Store) Lookup(pkg, phase string) *Entry {
	path := s.entryPath(pkg, phase)
	data, err := os.ReadFile(path)
	if err != nil {
		if !os.IsNotExist(err) {
			ui.Log.Warn("Could not read cache entry", "error", err)
		}
		return nil
	}
	var entry Entry
	if err := json.Unmarshal(data, &entry); err != nil {
		ui.Log.Warn("Ignoring invalid cache entry", "path", path, "error", err)
		return nil
	}
	return &entry
}

// Write persists a cache entry after a successful phase run.
func (s *Store) Write(entry *Entry) error {
	if err := os.MkdirAll(s.Dir, 0755); err != nil {
		return err
	}
	data, err := json.MarshalIndent(entry, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.entryPath(entry.Package, entry.Phase), data, 0644)
}

// Clean removes all cached entries.
func (s *Store) Clean() error {
	return os.RemoveAll(s.Dir)
}

func (s *Store) entryPath(pkg, phase string) string {
	return filepath.Join(s.Dir, fmt.Sprintf("%s.%s.json", pkg, phase))
}

// ComputeKey computes the cache key for a (package, phase) pair.
// depKeys maps dependency package names to their cache keys for this phase.
// ignore is the workspace ignore list used to skip directories during hashing.
// When commandArgs is provided, the opaque arguments are included in the key
// in order, so parameterized phase runs cannot reuse an incompatible result.
// Returns the hex-encoded SHA-256 key and the number of files hashed.
func ComputeKey(pkgDir, configPath, phase string, depKeys map[string]string, ignore []string, commandArgs ...[]string) (string, int, error) {
	h := sha256.New()

	// Commands execute in the package directory and can use its path.
	fmt.Fprintf(h, "directory:%q\nphase:%q\n", pkgDir, phase)

	// Config file hash
	cfgHash, err := hashFile(configPath)
	if err != nil {
		return "", 0, fmt.Errorf("hashing config: %w", err)
	}
	fmt.Fprintf(h, "config:%s\n", cfgHash)

	// Source files in deterministic traversal order
	fileCount, err := hashDirectory(h, pkgDir, ignore)
	if err != nil {
		return "", 0, fmt.Errorf("hashing sources: %w", err)
	}

	// Sort dependency names to make the key independent of map iteration.
	depNames := make([]string, 0, len(depKeys))
	for name := range depKeys {
		depNames = append(depNames, name)
	}
	sort.Strings(depNames)
	for _, name := range depNames {
		fmt.Fprintf(h, "dep:%q:%s\n", name, depKeys[name])
	}

	// Length-prefix each argument so different
	// argument boundaries cannot produce the same byte stream.
	if len(commandArgs) > 0 {
		for _, arg := range commandArgs[0] {
			fmt.Fprintf(h, "arg:%d:%s\n", len(arg), arg)
		}
	}

	return hex.EncodeToString(h.Sum(nil)), fileCount, nil
}

func hashFile(path string) (string, error) {
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("%s is not a regular file", path)
	}
	f, err := os.Open(path)
	if err != nil {
		return "", err
	}
	h := sha256.New()
	fmt.Fprintf(h, "mode:%o\n", info.Mode().Perm())
	_, readErr := io.Copy(h, f)
	if err := errors.Join(readErr, f.Close()); err != nil {
		return "", fmt.Errorf("hashing %s: %w", path, err)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// Walk visits siblings in lexical order. Never reuse a partial digest when
// a source cannot be read. The executor can still run the phase uncached.
func hashDirectory(w io.Writer, pkgDir string, ignore []string) (int, error) {
	count := 0
	err := filepath.Walk(pkgDir, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if info.IsDir() {
			name := info.Name()
			if name == ".takumi" || name == ".git" {
				return filepath.SkipDir
			}
			for _, pattern := range ignore {
				if name == strings.TrimSuffix(pattern, "/") {
					return filepath.SkipDir
				}
			}
			return nil
		}

		rel, err := filepath.Rel(pkgDir, path)
		if err != nil {
			return err
		}
		if info.Mode()&os.ModeSymlink != 0 {
			target, err := os.Readlink(path)
			if err != nil {
				return err
			}
			if _, err := fmt.Fprintf(w, "link:%q:%q\n", rel, target); err != nil {
				return err
			}
		}
		digest, err := hashFile(path)
		if err != nil {
			return err
		}
		if _, err := fmt.Fprintf(w, "file:%q:%s\n", rel, digest); err != nil {
			return err
		}
		count++
		return nil
	})
	return count, err
}

// Invalidate removes one phase result without following a redirected cache directory.
func (s *Store) Invalidate(pkg, phase string) error {
	if strings.ContainsAny(pkg+phase, "/\\\x00") {
		return fmt.Errorf("invalid cache path for %q, %q", pkg, phase)
	}
	info, err := os.Lstat(s.Dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if !info.IsDir() {
		return fmt.Errorf("expected cache directory at %s", s.Dir)
	}
	err = os.Remove(s.entryPath(pkg, phase))
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	return err
}
