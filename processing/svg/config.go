package svg

import (
	"errors"

	"github.com/imgproxy/imgproxy/v4/ensure"
	"github.com/imgproxy/imgproxy/v4/env"
)

var (
	IMGPROXY_SANITIZE_SVG               = env.Bool("IMGPROXY_SANITIZE_SVG")
	IMGPROXY_SANITIZE_SVG_ALLOWED_TAGS  = env.StringSlice("IMGPROXY_SANITIZE_SVG_ALLOWED_TAGS")
	IMGPROXY_SANITIZE_SVG_ALLOWED_ATTRS = env.StringSlice("IMGPROXY_SANITIZE_SVG_ALLOWED_ATTRS")
)

// Config holds SVG-specific configuration
type Config struct {
	Sanitize bool // Sanitize SVG content for security

	// AllowedTags and AllowedAttrs adjust the default allowlists of SVG elements and
	// unprefixed attributes. Each entry is "+name" (add), "-name" (remove) or
	// "name" (replace the defaults with the bare entries). See applyListOverrides.
	AllowedTags  []string
	AllowedAttrs []string
}

// NewDefaultConfig creates a new Config instance with default values
func NewDefaultConfig() Config {
	return Config{
		Sanitize: true, // By default, sanitize SVG for security
	}
}

// LoadConfigFromEnv loads configuration from environment variables
func LoadConfigFromEnv(c *Config) (*Config, error) {
	c = ensure.Ensure(c, NewDefaultConfig)

	err := errors.Join(
		IMGPROXY_SANITIZE_SVG.Parse(&c.Sanitize),
		IMGPROXY_SANITIZE_SVG_ALLOWED_TAGS.Parse(&c.AllowedTags),
		IMGPROXY_SANITIZE_SVG_ALLOWED_ATTRS.Parse(&c.AllowedAttrs),
	)

	return c, err
}

// Validate checks if the configuration is valid
func (c *Config) Validate() error {
	tagsErr := validateListOverrides(c.AllowedTags)
	if tagsErr != nil {
		tagsErr = IMGPROXY_SANITIZE_SVG_ALLOWED_TAGS.Errorf("%w", tagsErr)
	}

	attrsErr := validateListOverrides(c.AllowedAttrs)
	if attrsErr != nil {
		attrsErr = IMGPROXY_SANITIZE_SVG_ALLOWED_ATTRS.Errorf("%w", attrsErr)
	}

	return errors.Join(tagsErr, attrsErr)
}
