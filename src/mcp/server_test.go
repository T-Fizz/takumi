package mcp

import (
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestNewServer(t *testing.T) {
	s := NewServer()
	require.NotNil(t, s)
}

func TestNewServer_HasTools(t *testing.T) {
	t.Chdir(t.TempDir())
	s := NewServer()
	require.NotNil(t, s)
	assert.Len(t, s.ListTools(), 8)
	_, err := NewWorkspaceServer("reader")
	require.Error(t, err)
}
