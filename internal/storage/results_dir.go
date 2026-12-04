package storage

import (
	"fmt"
	"os"
	"path/filepath"
)

// EnsureResultsDir creates the results directory beside the application executable.
func EnsureResultsDir() (string, error) {
	executablePath, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("could not locate application executable: %w", err)
	}
	return EnsureResultsDirForExecutable(executablePath)
}

// EnsureResultsDirForExecutable is the path-injectable form used by tests.
func EnsureResultsDirForExecutable(executablePath string) (string, error) {
	if executablePath == "" {
		return "", fmt.Errorf("application executable path is empty")
	}
	dir := filepath.Join(filepath.Dir(executablePath), "results")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("could not create results directory: %w", err)
	}
	return dir, nil
}

// EnsureInstallationResultsDir creates the results directory inside an Ikemen GO installation.
func EnsureInstallationResultsDir(installationDir string) (string, error) {
	if installationDir == "" {
		return "", fmt.Errorf("Ikemen GO installation directory is empty")
	}
	info, err := os.Stat(installationDir)
	if err != nil {
		return "", fmt.Errorf("could not access Ikemen GO installation directory: %w", err)
	}
	if !info.IsDir() {
		return "", fmt.Errorf("Ikemen GO installation path is not a directory")
	}
	dir := filepath.Join(installationDir, "results")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("could not create Ikemen GO results directory: %w", err)
	}
	return dir, nil
}

 
// EnsureTournamentFormatDir creates a dedicated results directory for a supported format.
func EnsureTournamentFormatDir(resultsDir, format string) (string, error) {
	if resultsDir == "" {
		return "", fmt.Errorf("results directory is empty")
	}
	switch format {
	case "round-robin", "brackets":
	default:
		return "", fmt.Errorf("unsupported tournament format %q", format)
	}
	dir := filepath.Join(resultsDir, format)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return "", fmt.Errorf("could not create %s results directory: %w", format, err)
	}
	return dir, nil
}
