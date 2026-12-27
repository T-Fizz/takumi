package mcp

import (
	"bytes"
	"context"
	"errors"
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

const resourceLimit = 1 << 20 // 1 MiB

// ReadResource resolves a declared name, never a client-supplied file path.
// Reopen under the workspace root on every request, including after symlink changes.
func ReadResource(ws *workspace.Info, name string) (text string, err error) {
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
	defer func() {
		if closeErr := root.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("closing resource root: %w", closeErr))
		}
	}()
	// Check before opening so a named pipe cannot block the server.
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
	defer func() {
		if closeErr := f.Close(); closeErr != nil {
			err = errors.Join(err, fmt.Errorf("closing resource: %w", closeErr))
		}
	}()
	opened, err := f.Stat()
	if err != nil {
		return "", err
	}
	if !os.SameFile(info, opened) {
		return "", fmt.Errorf("%s changed while opening, retry the read", res.Path)
	}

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
		if !mcpName.MatchString(name) || strings.TrimSpace(res.Description) == "" {
			return nil, fmt.Errorf("workspace.mcp.resources.%s requires a valid name and description", name)
		}
		if _, err := ReadResource(ws, name); err != nil {
			return nil, fmt.Errorf("workspace.mcp.resources.%s: %w", name, err)
		}
		uri := "takumi://workspace/" + name
		mimeType := "text/plain"
		if strings.EqualFold(filepath.Ext(res.Path), ".md") {
			mimeType = "text/markdown"
		}
		resource := gomcp.NewResource(uri, name,
			gomcp.WithResourceDescription(strings.TrimSpace(res.Description)),
			gomcp.WithMIMEType(mimeType),
		)
		result = append(result, server.ServerResource{
			Resource: resource,
			Handler:  resourceHandler(ws, resource),
		})
	}
	return result, nil
}

func resourceHandler(ws *workspace.Info, resource gomcp.Resource) server.ResourceHandlerFunc {
	return func(_ context.Context, req gomcp.ReadResourceRequest) ([]gomcp.ResourceContents, error) {
		if req.Params.URI != resource.URI {
			return nil, fmt.Errorf("unexpected resource URI")
		}
		text, err := ReadResource(ws, resource.Name)
		if err != nil {
			return nil, err
		}
		content := gomcp.TextResourceContents{
			URI:      resource.URI,
			MIMEType: resource.MIMEType,
			Text:     text,
		}
		return []gomcp.ResourceContents{content}, nil
	}
}
