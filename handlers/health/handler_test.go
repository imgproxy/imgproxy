package health_test

import (
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/assert"
	"github.com/stretchr/testify/require"

	"github.com/imgproxy/imgproxy/v4/handlers/health"
	"github.com/imgproxy/imgproxy/v4/httpheaders"
	"github.com/imgproxy/imgproxy/v4/server/responsewriter"
	"github.com/imgproxy/imgproxy/v4/workers"
)

func TestHealthHandler(t *testing.T) {
	// Create responsewriter.Factory
	rwConf := responsewriter.NewDefaultConfig()
	rwf, err := responsewriter.NewFactory(&rwConf)
	require.NoError(t, err)

	// Create a ResponseRecorder to record the response
	rr := httptest.NewRecorder()

	// Create a new health handler
	wks, err := workers.New(&workers.Config{WorkersNumber: 1})
	require.NoError(t, err)

	h := health.New(wks, time.Second)

	// Call the handler function directly (no need for actual HTTP request)
	h.Execute("test-req-id", rwf.NewWriter(rr), nil)

	// Check that we get a valid response (either 200 or 500 depending on vips state)
	assert.True(t, rr.Code == http.StatusOK || rr.Code == http.StatusInternalServerError)

	// Check headers are set correctly
	assert.Equal(t, "text/plain", rr.Header().Get(httpheaders.ContentType))
	assert.Equal(t, "no-cache", rr.Header().Get(httpheaders.CacheControl))

	// Verify response format and content
	body := rr.Body.String()
	assert.NotEmpty(t, body)

	assert.Equal(t, "imgproxy is running", body)
}

func TestHealthHandlerWorkersStalled(t *testing.T) {
	rwConf := responsewriter.NewDefaultConfig()
	rwf, err := responsewriter.NewFactory(&rwConf)
	require.NoError(t, err)

	wks, err := workers.New(&workers.Config{WorkersNumber: 1})
	require.NoError(t, err)

	release, err := wks.Acquire(t.Context())
	require.NoError(t, err)
	defer release()

	time.Sleep(time.Millisecond)

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/health", nil)

	health.New(wks, time.Nanosecond).Execute("test-req-id", rwf.NewWriter(rr), req)

	assert.Equal(t, http.StatusInternalServerError, rr.Code)
	assert.Equal(t, "Error", rr.Body.String())
}

func TestHealthHandlerStallCheckDisabled(t *testing.T) {
	rwConf := responsewriter.NewDefaultConfig()
	rwf, err := responsewriter.NewFactory(&rwConf)
	require.NoError(t, err)

	wks, err := workers.New(&workers.Config{WorkersNumber: 1})
	require.NoError(t, err)

	release, err := wks.Acquire(t.Context())
	require.NoError(t, err)
	defer release()

	time.Sleep(time.Millisecond)

	rr := httptest.NewRecorder()
	req := httptest.NewRequest(http.MethodGet, "/health", nil)

	health.New(wks, 0).Execute("test-req-id", rwf.NewWriter(rr), req)

	assert.Equal(t, http.StatusOK, rr.Code)
}
