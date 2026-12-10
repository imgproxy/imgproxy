package workers

import (
	"errors"
	"log/slog"
	"runtime"
	"time"

	"github.com/imgproxy/imgproxy/v4/ensure"
	"github.com/imgproxy/imgproxy/v4/env"
)

var (
	IMGPROXY_REQUESTS_QUEUE_SIZE   = env.Int("IMGPROXY_REQUESTS_QUEUE_SIZE")
	IMGPROXY_WORKERS               = env.Int("IMGPROXY_WORKERS")
	IMGPROXY_WORKERS_STALL_TIMEOUT = env.Duration("IMGPROXY_WORKERS_STALL_TIMEOUT")

	AWS_LAMBDA_FUNCTION_NAME       = env.String("AWS_LAMBDA_FUNCTION_NAME")
)

// Config represents [Workers] config
type Config struct {
	RequestsQueueSize int // Maximum request queue size
	WorkersNumber     int // Number of allowed workers

	// StallTimeout is how long all workers can stay busy without any of them
	// being released before the health check fails. A worker is held until its
	// response is fully written so the value should exceed the slowest request
	// plus the response write timeout. Zero disables the check.
	StallTimeout time.Duration
}

// NewDefaultConfig creates a new configuration with defaults
func NewDefaultConfig() Config {
	return Config{
		RequestsQueueSize: 0,
		WorkersNumber:     runtime.GOMAXPROCS(0) * 2,
		StallTimeout:      0,
	}
}

// LoadConfigFromEnv loads config from environment variables
func LoadConfigFromEnv(c *Config) (*Config, error) {
	c = ensure.Ensure(c, NewDefaultConfig)

	err := IMGPROXY_WORKERS_STALL_TIMEOUT.Parse(&c.StallTimeout)

	// AWS Lambda environment detected: no queues and single worker
	if fnName, _ := AWS_LAMBDA_FUNCTION_NAME.GetEnv(); len(fnName) > 0 {
		c.WorkersNumber = 1
		c.RequestsQueueSize = 0

		slog.Info("AWS Lambda environment detected, setting workers to 1")

		return c, err
	}

	err = errors.Join(
		err,
		IMGPROXY_REQUESTS_QUEUE_SIZE.Parse(&c.RequestsQueueSize),
		IMGPROXY_WORKERS.Parse(&c.WorkersNumber),
	)

	return c, err
}

// Validate checks configuration values
func (c *Config) Validate() error {
	if c.RequestsQueueSize < 0 {
		return IMGPROXY_REQUESTS_QUEUE_SIZE.ErrorNegative()
	}

	if c.WorkersNumber <= 0 {
		return IMGPROXY_WORKERS.ErrorZeroOrNegative()
	}

	if c.StallTimeout < 0 {
		return IMGPROXY_WORKERS_STALL_TIMEOUT.ErrorNegative()
	}

	return nil
}
