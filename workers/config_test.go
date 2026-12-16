package workers_test

import (
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/imgproxy/imgproxy/v4/workers"
)

func TestStallTimeoutParsedInLambda(t *testing.T) {
	t.Setenv("AWS_LAMBDA_FUNCTION_NAME", "imgproxy")
	t.Setenv("IMGPROXY_WORKERS_STALL_TIMEOUT", "30")

	cfg, err := workers.LoadConfigFromEnv(nil)

	require.NoError(t, err)
	require.Equal(t, 1, cfg.WorkersNumber)
	require.Equal(t, 30*time.Second, cfg.StallTimeout)
}

func TestStallTimeoutDefault(t *testing.T) {
	require.Equal(t, 5*time.Minute, workers.NewDefaultConfig().StallTimeout)
}
