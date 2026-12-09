package abs

import (
	"slices"
	"strings"
)

const containerNameChars = "abcdefghijklmnopqrstuvwxyz0123456789-"

var specialContainers = []string{"$root", "$web", "$logs"}

// isValidContainerName checks if name is a valid Azure container name.
// The SDK doesn't escape it in URLs, so we must reject names with `?`, `#`, `/`, etc.
func isValidContainerName(name string) bool {
	name = strings.TrimSpace(name)

	if slices.Contains(specialContainers, name) {
		return true
	}

	if len(name) < 3 || len(name) > 63 {
		return false
	}

	if strings.Trim(name, containerNameChars) != "" {
		return false
	}

	return !strings.HasPrefix(name, "-") &&
		!strings.HasSuffix(name, "-") &&
		!strings.Contains(name, "--")
}
