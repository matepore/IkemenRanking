package storage

import (
	"os"
	"path/filepath"
	"testing"
)

func TestEnsureResultsDirForExecutable(t *testing.T) {
	executable := filepath.Join(t.TempDir(), "bin", "ikemen-ranking.exe")
	want := filepath.Join(filepath.Dir(executable), "results")
	got, err := EnsureResultsDirForExecutable(executable)
	if err != nil {
		t.Fatalf("EnsureResultsDirForExecutable() error = %v", err)
	}
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	info, err := os.Stat(got)
	if err != nil {
		t.Fatalf("results directory was not created: %v", err)
	}
	if !info.IsDir() {
		t.Fatalf("%q is not a directory", got)
	}
}

func TestEnsureResultsDirForExecutableRejectsEmptyPath(t *testing.T) {
	if _, err := EnsureResultsDirForExecutable(""); err == nil {
		t.Fatal("expected an error for an empty executable path")
	}
}

func TestEnsureInstallationResultsDir(t *testing.T) {
	installation := t.TempDir()
	want := filepath.Join(installation, "results")
	got, err := EnsureInstallationResultsDir(installation)
	if err != nil {
		t.Fatalf("EnsureInstallationResultsDir() error = %v", err)
	}
	if got != want {
		t.Fatalf("got %q, want %q", got, want)
	}
	info, err := os.Stat(got)
	if err != nil || !info.IsDir() {
		t.Fatalf("results directory was not created: info=%v err=%v", info, err)
	}
}

func TestEnsureInstallationResultsDirRejectsInvalidPath(t *testing.T) {
	if _, err := EnsureInstallationResultsDir(""); err == nil {
		t.Fatal("expected an error for an empty installation path")
	}
	file := filepath.Join(t.TempDir(), "not-a-directory")
	if err := os.WriteFile(file, []byte("x"), 0o600); err != nil {
		t.Fatal(err)
	}
	if _, err := EnsureInstallationResultsDir(file); err == nil {
		t.Fatal("expected an error when installation path is a file")
	}
}

func TestEnsureTournamentFormatDir(t *testing.T) {
	root := t.TempDir()
	for _, format := range []string{"round-robin", "brackets"} {
		got, err := EnsureTournamentFormatDir(root, format)
		if err != nil {
			t.Fatalf("EnsureTournamentFormatDir(%q) error = %v", format, err)
		}
		want := filepath.Join(root, format)
		if got != want {
			t.Fatalf("format %q: got %q, want %q", format, got, want)
		}
		info, err := os.Stat(got)
		if err != nil || !info.IsDir() {
			t.Fatalf("format directory %q was not created: info=%v err=%v", format, info, err)
		}
	}
}

func TestEnsureTournamentFormatDirRejectsUnsupportedFormat(t *testing.T) {
	if _, err := EnsureTournamentFormatDir(t.TempDir(), "unknown"); err == nil {
		t.Fatal("expected an error for an unsupported tournament format")
	}
}

func TestEnsureTournamentFormatDirRejectsEmptyRoot(t *testing.T) {
	if _, err := EnsureTournamentFormatDir("", "round-robin"); err == nil {
		t.Fatal("expected an error for an empty results directory")
	}
}
