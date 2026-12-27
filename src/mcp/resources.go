package mcp

import (
	"bytes"
	"context"
	"fmt"
	"io"
	"io/fs"
	"maps"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"unicode/utf8"

	gomcp "github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/tfitz/takumi/src/workspace"
)

const resourceLimit = 1 << 20

// ReadResource resolves a declared name, never a client-supplied file path.
// Reopen under the workspace root on every request, including after symlink changes.
func ReadResource(ws *workspace.Info, name string) (string, error) {
	res, ok := ws.Config.Workspace.MCP.Resources[name]
	if !ok {
		return "", fmt.Errorf("unknown resource %q", name)
	}
	if !fs.ValidPath(res.Path) || res.Path == "." || strings.Contains(res.Path, "\\") || !filepath.IsLocal(res.Path) {
		return "", fmt.Errorf("expected a workspace-relative file path, got %q", res.Path)
	}
	root, err := os.OpenRoot(ws.Root)
	if err != nil {
		return "", err
	}
	defer root.Close()
	info, err := root.Stat(res.Path)
	if err != nil {
		return "", err
	}
	if !info.Mode().IsRegular() {
		return "", fmt.Errorf("%s is not a regular file", res.Path)
	}
	f, err := root.Open(res.Path)
	if err != nil {
		return "", err
	}
	defer f.Close()
	data, err := io.ReadAll(io.LimitReader(f, resourceLimit+1))
	if err != nil {
		return "", err
	}
	if len(data) > resourceLimit {
		return "", fmt.Errorf("%s exceeds 1 MiB", res.Path)
	}
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return "", fmt.Errorf("%s must contain UTF-8 text", res.Path)
	}
	return string(data), nil
}

func workspaceResources(ws *workspace.Info) ([]server.ServerResource, error) {
	resources := ws.Config.Workspace.MCP.Resources
	var result []server.ServerResource
	for _, name := range slices.Sorted(maps.Keys(resources)) {
		res := resources[name]
		if !toolSuffix.MatchString(name) || strings.TrimSpace(res.Description) == "" {
			return nil, fmt.Errorf("workspace.mcp.resources.%s requires a valid name and description", name)
		}
		if _, err := ReadResource(ws, name); err != nil {
			return nil, fmt.Errorf("workspace.mcp.resources.%s: %w", name, err)
		}
		uri := "takumi://workspace/" + name
		media := "text/plain"
		if strings.EqualFold(filepath.Ext(res.Path), ".md") {
			media = "text/markdown"
		}
		result = append(result, server.ServerResource{
			Resource: gomcp.NewResource(uri, name, gomcp.WithResourceDescription(res.Description), gomcp.WithMIMEType(media)),
			Handler: func(_ context.Context, req gomcp.ReadResourceRequest) ([]gomcp.ResourceContents, error) {
				if req.Params.URI != uri {
					return nil, fmt.Errorf("unexpected resource URI")
				}
				text, err := ReadResource(ws, name)
				if err != nil {
					return nil, err
				}
				return []gomcp.ResourceContents{gomcp.TextResourceContents{URI: uri, MIMEType: media, Text: text}}, nil
			},
		})
	}
	return result, nil
}
