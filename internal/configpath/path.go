// Package configpath shares the explicit config selector with config loading
// and VCS discovery, which must select a backend before config can be loaded.
package configpath

import (
	"os"
	"path/filepath"
)

const EnvVar = "TREEHOUSE_CONFIG"

// Flag is bound to the CLI's persistent --config flag. It is set before any
// repository discovery; an empty value leaves environment/default selection.
var Flag string

// Selected returns only an explicit selector. Empty preserves legacy loading.
func Selected() string {
	if Flag != "" {
		return Flag
	}
	return os.Getenv(EnvVar)
}

// ChildEnv preserves selection when a hook or subshell changes directories.
// Callers append these overrides to the inherited environment.
func ChildEnv() []string {
	path := Selected()
	if path == "" {
		return nil
	}
	abs, err := filepath.Abs(path)
	if err == nil {
		path = abs
	}
	return []string{EnvVar + "=" + path}
}
