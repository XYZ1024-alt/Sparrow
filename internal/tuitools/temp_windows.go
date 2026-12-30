package tuitools

import "github.com/XYZ1024-alt/Sparrow/internal/appdir"

// mkdirTemp makes the bridge's folder, the user's alone wherever their
// temporary folder is.
func mkdirTemp(pattern string) (string, error) { return appdir.MkdirTemp("", pattern) }
