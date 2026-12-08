package tournament

import (
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

var installationRuns = struct {
	sync.Mutex
	active map[string]struct{}
}{active: make(map[string]struct{})}

func installationRunKey(installationDir string) (string, error) {
	if strings.TrimSpace(installationDir) == "" {
		return "", fmt.Errorf("Ikemen GO installation directory is required")
	}
	key, err := filepath.Abs(installationDir)
	if err != nil {
		return "", fmt.Errorf("could not resolve Ikemen GO installation directory: %w", err)
	}
	key = filepath.Clean(key)
	// Resolve junctions/symlinks when possible so two paths to the same
	// installation cannot bypass the per-installation execution guard.
	if resolved, resolveErr := filepath.EvalSymlinks(key); resolveErr == nil {
		key = filepath.Clean(resolved)
	}
	if runtime.GOOS == "windows" {
		key = strings.ToLower(key)
	}
	return key, nil
}

// AcquireInstallationRun reserves an Ikemen GO installation for one active
// tournament in this application process. Different installations may run
// concurrently; the same installation cannot be used by two windows at once.
// The returned release function is safe to call more than once.
func AcquireInstallationRun(installationDir string) (func(), error) {
	key, err := installationRunKey(installationDir)
	if err != nil {
		return nil, err
	}
	installationRuns.Lock()
	if _, exists := installationRuns.active[key]; exists {
		installationRuns.Unlock()
		return nil, fmt.Errorf("a tournament is already running for this Ikemen GO installation")
	}
	installationRuns.active[key] = struct{}{}
	installationRuns.Unlock()

	var once sync.Once
	return func() {
		once.Do(func() {
			installationRuns.Lock()
			delete(installationRuns.active, key)
			installationRuns.Unlock()
		})
	}, nil
}

// IsInstallationRunning reports whether an installation is reserved by an
// active tournament in this process.
func IsInstallationRunning(installationDir string) bool {
	key, err := installationRunKey(installationDir)
	if err != nil {
		return false
	}
	installationRuns.Lock()
	defer installationRuns.Unlock()
	_, exists := installationRuns.active[key]
	return exists
}
