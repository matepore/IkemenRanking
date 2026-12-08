package tournament

import (
	"path/filepath"
	"sync"
	"testing"
)

func TestAcquireInstallationRunRejectsDuplicateAndAllowsDifferentInstallations(t *testing.T) {
	root := t.TempDir()
	first := filepath.Join(root, "first")
	second := filepath.Join(root, "second")
	release, err := AcquireInstallationRun(first)
	if err != nil { t.Fatal(err) }
	defer release()
	if !IsInstallationRunning(first) { t.Fatal("installation should be marked as running") }
	if _, err := AcquireInstallationRun(first); err == nil {
		t.Fatal("expected a second reservation for the same installation to fail")
	}
	releaseSecond, err := AcquireInstallationRun(second)
	if err != nil { t.Fatalf("different installation should be allowed: %v", err) }
	releaseSecond()
	if IsInstallationRunning(second) { t.Fatal("released installation should no longer be marked as running") }
}

func TestInstallationRunReleaseIsIdempotent(t *testing.T) {
	release, err := AcquireInstallationRun(filepath.Join(t.TempDir(), "game"))
	if err != nil { t.Fatal(err) }
	release()
	release()
	if _, err := AcquireInstallationRun(filepath.Join(t.TempDir(), "other")); err != nil { t.Fatal(err) }
}

func TestAcquireInstallationRunConcurrentSamePath(t *testing.T) {
	path := filepath.Join(t.TempDir(), "game")
	const workers = 24
	var wg sync.WaitGroup
	var mu sync.Mutex
	successes := 0
	releases := make([]func(), 0, workers)
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			release, err := AcquireInstallationRun(path)
			if err != nil { return }
			mu.Lock()
			successes++
			releases = append(releases, release)
			mu.Unlock()
		}()
	}
	wg.Wait()
	for _, release := range releases { release() }
	if successes != 1 { t.Fatalf("expected exactly one successful reservation, got %d", successes) }
}
