package tournament

import (
	"fmt"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
)

var installationRuns = struct {
	sync.Mutex
	active map[string]struct{}
}{active: make(map[string]struct{})}

// AcquireInstallationRun reserves an Ikemen GO installation for one active
// tournament in this application process. Different installations may run
// concurrently; the same installation cannot be used by two windows at once.
// The returned release function is safe to call more than once.
func AcquireInstallationRun(installationDir string) (func(), error) {
	if strings.TrimSpace(installationDir) == "" {
		return nil, fmt.Errorf("Ikemen GO installation directory is required")
	}
	key, err := filepath.Abs(installationDir)
	if err != nil {
		return nil, fmt.Errorf("could not resolve Ikemen GO installation directory: %w", err)
	}
	key = filepath.Clean(key)
	if runtime.GOOS == "windows" {
		key = strings.ToLower(key)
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
	if strings.TrimSpace(installationDir) == "" {
		return false
	}
	key, err := filepath.Abs(installationDir)
	if err != nil {
		return false
	}
	key = filepath.Clean(key)
	if runtime.GOOS == "windows" {
		key = strings.ToLower(key)
	}
	installationRuns.Lock()
	defer installationRuns.Unlock()
	_, exists := installationRuns.active[key]
	return exists
}

// EnsureInstallationExists validates the directory before reserving it.
func EnsureInstallationExists(installationDir string) error {
	info, err := os.Stat(installationDir)
	if err != nil {
		return fmt.Errorf("could not access Ikemen GO installation: %w", err)
	}
	if !info.IsDir() {
		return fmt.Errorf("Ikemen GO installation path is not a directory")
	}
	return nil
}
