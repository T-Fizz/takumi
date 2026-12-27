package cli

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/tfitz/takumi/src/workspace"
)

func loadDotEnv() error {
	// Look for .env in cwd and up to workspace root
	candidates := []string{".env"}
	cwd, err := os.Getwd()
	if err != nil {
		return fmt.Errorf("finding .env: %w", err)
	}
	if root := workspace.Detect(cwd); root != "" && root != cwd {
		candidates = append(candidates, filepath.Join(root, ".env"))
	}

	for _, path := range candidates {
		data, err := os.ReadFile(path)
		if os.IsNotExist(err) {
			continue
		}
		if err != nil {
			return fmt.Errorf("reading .env: %w", err)
		}
		for _, line := range strings.Split(string(data), "\n") {
			line = strings.TrimSpace(line)
			if line == "" || strings.HasPrefix(line, "#") {
				continue
			}
			if k, v, ok := strings.Cut(line, "="); ok {
				k = strings.TrimSpace(k)
				v = strings.TrimSpace(v)
				if os.Getenv(k) == "" { // don't override existing env
					if err := os.Setenv(k, v); err != nil {
						return fmt.Errorf("setting environment variable %q: %w", k, err)
					}
				}
			}
		}
		break // only load first found
	}
	return nil
}
