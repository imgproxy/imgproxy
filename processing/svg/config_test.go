package svg_test

import (
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/imgproxy/imgproxy/v4/processing/svg"
)

func TestLoadConfigFromEnvLists(t *testing.T) {
	t.Setenv("IMGPROXY_SANITIZE_SVG_ALLOWED_TAGS", "+foo, -circle ,bar")
	t.Setenv("IMGPROXY_SANITIZE_SVG_ALLOWED_ATTRS", "-fill,+data-x")

	c, err := svg.LoadConfigFromEnv(nil)
	require.NoError(t, err)

	require.Equal(t, []string{"+foo", "-circle", "bar"}, c.AllowedTags)
	require.Equal(t, []string{"-fill", "+data-x"}, c.AllowedAttrs)
	require.NoError(t, c.Validate())
}

func TestConfigValidateSignWithoutName(t *testing.T) {
	c := svg.NewDefaultConfig()
	c.AllowedTags = []string{"+"}
	require.Error(t, c.Validate())

	c = svg.NewDefaultConfig()
	c.AllowedAttrs = []string{"-fill", "-"}
	require.Error(t, c.Validate())
}

func TestConfigValidateDeniedTag(t *testing.T) {
	c := svg.NewDefaultConfig()
	c.AllowedTags = []string{"+script"}
	require.NoError(t, c.Validate())
}
