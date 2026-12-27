package cli

import (
	"os"
	"path/filepath"
	"strings"
)

func loadDotEnv() {
	// Look for .env in cwd and up to workspace root
	candidates := []string{".env"}
	if ws, _ := loadWorkspace(); ws != nil {
		candidates = append(candidates, filepath.Join(ws.Root, ".env"))
	}

	for _, path := range candidates {
		data, err := os.ReadFile(path)
		if err != nil {
			continue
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
					os.Setenv(k, v)
				}
			}
		}
		break // only load first found
	}
}
