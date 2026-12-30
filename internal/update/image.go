package update

import "strings"

// ImageRepo is the Docker image repository for container update hints.
// Empty by default so builds do not point at upstream magpie's image.
var ImageRepo = ""

// Image returns the version-pinned Docker image tag when ImageRepo is set.
func Image(version string) string {
	if ImageRepo == "" {
		return ""
	}
	return ImageRepo + ":" + strings.TrimPrefix(version, "v")
}
