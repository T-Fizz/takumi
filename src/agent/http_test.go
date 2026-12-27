package agent

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"
)

func TestRealHTTPPostJSON_ForwardsHeadersAndBody(t *testing.T) {
	var gotMethod, gotContentType, gotAuth string
	var gotBody map[string]any

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotMethod = r.Method
		gotContentType = r.Header.Get("Content-Type")
		gotAuth = r.Header.Get("Authorization")
		if err := json.NewDecoder(r.Body).Decode(&gotBody); err != nil {
			t.Errorf("decoding request: %v", err)
			w.WriteHeader(http.StatusBadRequest)
			return
		}
		w.WriteHeader(http.StatusOK)
		_, err := w.Write([]byte(`{"ok":true}`))
		assert.NoError(t, err)
	}))
	defer srv.Close()

	got, err := realHTTPPostJSON(srv.URL, map[string]string{
		"Authorization": "Bearer secret",
	}, map[string]any{"hello": "world"})

	require.NoError(t, err)
	assert.Equal(t, "POST", gotMethod)
	assert.Equal(t, "application/json", gotContentType)
	assert.Equal(t, "Bearer secret", gotAuth)
	assert.Equal(t, map[string]any{"hello": "world"}, gotBody)
	assert.JSONEq(t, `{"ok":true}`, string(got))
}

func TestRealHTTPPostJSON_NonOKStatus_ReturnsErrorWithBody(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusUnauthorized)
		_, err := w.Write([]byte(`{"error":"bad key"}`))
		assert.NoError(t, err)
	}))
	defer srv.Close()

	_, err := realHTTPPostJSON(srv.URL, nil, map[string]any{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "API error 401")
	assert.Contains(t, err.Error(), "bad key")
}

func TestRealHTTPPostJSON_UnreachableHost_ReturnsRequestError(t *testing.T) {
	// Port 1 should refuse connections on the loopback interface.
	_, err := realHTTPPostJSON("http://127.0.0.1:1/nope", nil, map[string]any{})
	require.Error(t, err)
	assert.Contains(t, err.Error(), "API request failed")
}

func TestRealHTTPPostJSON_UnmarshalableBody_ReturnsMarshalError(t *testing.T) {
	_, err := realHTTPPostJSON("http://example.com", nil, make(chan int))
	require.Error(t, err)
	assert.Contains(t, err.Error(), "marshaling request")
}

// withMockHTTP installs a fake httpPostJSON for the duration of the test and
// returns a captor that records the requests for assertion.
type httpCall struct {
	url     string
	headers map[string]string
	body    any
}

func withMockHTTP(t *testing.T, responses ...[]byte) *[]httpCall {
	t.Helper()
	calls := []httpCall{}
	idx := 0
	original := httpPostJSON
	httpPostJSON = func(url string, headers map[string]string, body any) ([]byte, error) {
		calls = append(calls, httpCall{url: url, headers: headers, body: body})
		if idx >= len(responses) {
			t.Fatalf("unexpected http call #%d to %s (only %d responses registered)", idx+1, url, len(responses))
		}
		resp := responses[idx]
		idx++
		return resp, nil
	}
	t.Cleanup(func() { httpPostJSON = original })
	return &calls
}
