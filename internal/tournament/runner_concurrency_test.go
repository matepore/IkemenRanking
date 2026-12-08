package tournament

import (
	"context"
	"sync/atomic"
	"testing"
	"time"

	"github.com/matepore/IkemenRanking/internal/ikemen"
)

func TestRunUsesConfiguredParallelWorkers(t *testing.T) {
	config := Config{
		Participants: []string{"A", "B", "C", "D", "E"},
		AILevel: 8, RoundsToWin: 2, Stage: "Random",
		GameSpeed: 4, GameSpeedMode: ikemen.GameSpeedModeSteps,
		ConcurrentMatches: 3,
	}
	var active atomic.Int32
	var maxActive atomic.Int32
	var calls atomic.Int32
	records, err := Run(context.Background(), config, func(_ context.Context, match ikemen.MatchConfig) (ikemen.MatchResult, error) {
		current := active.Add(1)
		for {
			old := maxActive.Load()
			if current <= old || maxActive.CompareAndSwap(old, current) { break }
		}
		calls.Add(1)
		time.Sleep(15 * time.Millisecond)
		active.Add(-1)
		return ikemen.MatchResult{Winner: match.Player1, Player1Wins: 2}, nil
	}, nil)
	if err != nil { t.Fatalf("Run() error = %v", err) }
	if len(records) != 10 || calls.Load() != 10 { t.Fatalf("records=%d calls=%d, want 10", len(records), calls.Load()) }
	if maxActive.Load() < 2 || maxActive.Load() > 3 {
		t.Fatalf("maximum concurrent matches = %d, want between 2 and 3", maxActive.Load())
	}
}

func TestRunDefaultsToSequentialWhenConcurrentMatchesIsZero(t *testing.T) {
	config := Config{Participants: []string{"A", "B", "C"}, AILevel: 8, RoundsToWin: 2}
	var active atomic.Int32
	var maxActive atomic.Int32
	_, err := Run(context.Background(), config, func(_ context.Context, match ikemen.MatchConfig) (ikemen.MatchResult, error) {
		current := active.Add(1)
		if current > maxActive.Load() { maxActive.Store(current) }
		time.Sleep(5 * time.Millisecond)
		active.Add(-1)
		return ikemen.MatchResult{Winner: match.Player1}, nil
	}, nil)
	if err != nil { t.Fatal(err) }
	if maxActive.Load() != 1 { t.Fatalf("maximum concurrency = %d, want 1", maxActive.Load()) }
}
