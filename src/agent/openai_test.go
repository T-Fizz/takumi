package agent

import (
	"context"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func newOpenAIForTest() *openaiProvider {
	return &openaiProvider{
		config:   &ProviderConfig{Name: "openai", APIKey: "k", Model: "gpt-test"},
		agentCfg: &Config{MaxTokens: 1024, SystemPrompt: "you are a bot"},
	}
}

func TestOpenAIChat_ParsesTextResponse(t *testing.T) {
	withMockHTTP(t, []byte(`{
		"choices": [{
			"message": {"content": "All done."},
			"finish_reason": "stop"
		}]
	}`))

	resp, err := newOpenAIForTest().chat(context.Background(), nil)
	require.NoError(t, err)
	assert.Equal(t, "All done.", resp.text)
	assert.True(t, resp.done, "no tool calls means done")
	assert.Empty(t, resp.toolCalls)
}

func TestOpenAIChat_ParsesToolCalls(t *testing.T) {
	withMockHTTP(t, []byte(`{
		"choices": [{
			"message": {
				"content": null,
				"tool_calls": [{
					"id": "call_42",
					"function": {"name": "read_file", "arguments": "{\"path\":\"/tmp/x\"}"}
				}]
			},
			"finish_reason": "tool_calls"
		}]
	}`))

	resp, err := newOpenAIForTest().chat(context.Background(), nil)
	require.NoError(t, err)
	assert.False(t, resp.done, "tool calls present must not mark done")
	require.Len(t, resp.toolCalls, 1)
	assert.Equal(t, "call_42", resp.toolCalls[0].id)
	assert.Equal(t, "read_file", resp.toolCalls[0].name)
	assert.Equal(t, map[string]any{"path": "/tmp/x"}, resp.toolCalls[0].input)
}

func TestOpenAIChat_APIError_SurfacesMessage(t *testing.T) {
	withMockHTTP(t, []byte(`{"error": {"message": "rate limit exceeded"}}`))

	_, err := newOpenAIForTest().chat(context.Background(), nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "rate limit exceeded")
}

func TestOpenAIChat_NoChoices_ReturnsError(t *testing.T) {
	withMockHTTP(t, []byte(`{"choices": []}`))

	_, err := newOpenAIForTest().chat(context.Background(), nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "no choices")
}

func TestOpenAIChat_MalformedJSON_ReturnsParseError(t *testing.T) {
	withMockHTTP(t, []byte(`not json`))

	_, err := newOpenAIForTest().chat(context.Background(), nil)
	require.Error(t, err)
	assert.Contains(t, err.Error(), "parsing response")
}

func TestOpenAIChat_SendsBearerTokenAndModel(t *testing.T) {
	calls := withMockHTTP(t, []byte(`{
		"choices": [{"message": {"content": "x"}, "finish_reason": "stop"}]
	}`))

	_, err := newOpenAIForTest().chat(context.Background(), nil)
	require.NoError(t, err)

	require.Len(t, *calls, 1)
	assert.Equal(t, "Bearer k", (*calls)[0].headers["Authorization"])
	assert.Equal(t, "https://api.openai.com/v1/chat/completions", (*calls)[0].url)
	body := (*calls)[0].body.(map[string]any)
	assert.Equal(t, "gpt-test", body["model"])
}

func TestOpenAIChat_AssistantMessageRoundtrip(t *testing.T) {
	withMockHTTP(t, []byte(`{
		"choices": [{
			"message": {
				"content": "thinking...",
				"tool_calls": [{
					"id": "c1",
					"function": {"name": "noop", "arguments": "{}"}
				}]
			},
			"finish_reason": "tool_calls"
		}]
	}`))

	resp, err := newOpenAIForTest().chat(context.Background(), nil)
	require.NoError(t, err)
	msg := resp.assistantMessage.(map[string]any)
	assert.Equal(t, "assistant", msg["role"])
	assert.Equal(t, "thinking...", msg["content"])
	assert.NotNil(t, msg["tool_calls"], "tool_calls must be carried in assistant message for history")
}

func TestOpenAIChatRejectsInvalidToolArguments(t *testing.T) {
	for _, arguments := range []string{"{", "null", "[]"} {
		t.Run(arguments, func(t *testing.T) {
			withMockHTTP(t, []byte(`{"choices":[{"message":{"tool_calls":[{
				"function":{"name":"read_file","arguments":"`+arguments+`"}
			}]}}]}`))
			response, err := newOpenAIForTest().chat(context.Background(), nil)
			require.ErrorContains(t, err, "read_file")
			require.Nil(t, response)
		})
	}
}
