package abs_test

import (
	"strings"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/imgproxy/imgproxy/v4/storage/abs"
)

func TestIsValidContainerName(t *testing.T) {
	tests := []struct {
		name  string
		valid bool
	}{
		{"test-container", true},
		{"abc", true},
		{"a1-b2", true},
		{strings.Repeat("a", 63), true},
		{"$root", true},
		{"$web", true},
		{"$logs", true},
		{"", false},
		{"ab", false},
		{strings.Repeat("a", 64), false},
		{"denied?", false},
		{"denied#", false},
		{"denied/", false},
		{"denied%3F", false},
		{"a/../b", false},
		{"..", false},
		{"Denied", false},
		{"-abc", false},
		{"abc-", false},
		{"a--b", false},
		{"a.b", false},
		{"$other", false},
	}

	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			require.Equal(t, tt.valid, abs.IsValidContainerName(tt.name))
		})
	}
}

func TestConfigValidateContainerNames(t *testing.T) {
	c := abs.NewDefaultConfig()
	c.Name = "account"
	c.DeniedBuckets = []string{"denied?"}
	require.Error(t, c.Validate())

	c.DeniedBuckets = []string{"denied"}
	c.AllowedBuckets = []string{"bad name"}
	require.Error(t, c.Validate())

	c.AllowedBuckets = []string{"allowed"}
	require.NoError(t, c.Validate())
}
