package mcp

import (
	"context"
	"encoding/json"
	"os"
	"testing"

	gomcp "github.com/mark3labs/mcp-go/mcp"
	"github.com/mark3labs/mcp-go/server"
	"github.com/stretchr/testify/require"
)

func writeFixture(t *testing.T, path, contents string) {
	t.Helper()
	require.NoError(t, os.WriteFile(path, []byte(contents), 0644))
}

// Decode the fields Takumi sends over stdio. A protocol error (e.g. an
// unknown tool) is distinct from a command that ran and returned isError.
type rpcResponse struct {
	Error  *gomcp.JSONRPCErrorDetails
	Result *struct {
		StructuredContent json.RawMessage
		Tools             []gomcp.Tool
		Resources         []gomcp.Resource
		Content           []gomcp.TextContent
		Contents          []gomcp.TextResourceContents
		IsError           bool
	}
}

func rpc(t *testing.T, s *server.MCPServer, method string, params map[string]any) rpcResponse {
	t.Helper()
	request, err := json.Marshal(map[string]any{
		"jsonrpc": "2.0",
		"id":      1,
		"method":  method,
		"params":  params,
	})
	require.NoError(t, err)
	reply, err := json.Marshal(s.HandleMessage(context.Background(), request))
	require.NoError(t, err)
	var response rpcResponse
	require.NoError(t, json.Unmarshal(reply, &response))
	if response.Error == nil {
		require.NotNil(t, response.Result, "missing result for %s", method)
	} else {
		require.Nil(t, response.Result, "unexpected result for failed %s", method)
	}
	return response
}

func toolCall(t *testing.T, s *server.MCPServer, name string, args map[string]any) (string, bool) {
	t.Helper()
	reply := rpc(t, s, "tools/call", map[string]any{"name": name, "arguments": args})
	require.Nil(t, reply.Error)
	require.Len(t, reply.Result.Content, 1)
	return reply.Result.Content[0].Text, reply.Result.IsError
}
