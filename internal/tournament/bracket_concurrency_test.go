package tournament

import (
	"context"
	"math/rand"
	"sync/atomic"
	"testing"
	"time"

	"github.com/matepore/IkemenRanking/internal/ikemen"
)

func TestRunBracketExecutesIndependentMatchesConcurrently(t *testing.T) {
	bracket, err := GenerateBracketWithRand([]string{"A","B","C","D","E","F","G","H"}, rand.New(rand.NewSource(19)))
	if err != nil { t.Fatal(err) }
	config := Config{
		AILevel: 8, RoundsToWin: 2, Stage: "Random",
		GameSpeed: 4, GameSpeedMode: ikemen.GameSpeedModeSteps,
		ConcurrentMatches: 2,
	}
	var active atomic.Int32
	var maxActive atomic.Int32
	var calls atomic.Int32
	var progress atomic.Int32
	err = RunBracket(context.Background(), &bracket, config, func(_ context.Context, match ikemen.MatchConfig) (ikemen.MatchResult, error) {
		current := active.Add(1)
		for {
			old := maxActive.Load()
			if current <= old || maxActive.CompareAndSwap(old, current) { break }
		}
		calls.Add(1)
		time.Sleep(15 * time.Millisecond)
		active.Add(-1)
		return ikemen.MatchResult{Winner: match.Player1, Player1Wins: 2}, nil
	}, func(_, _ int, result ikemen.MatchResult, _ Bracket) {
		if result.Winner == "" { t.Error("progress callback received an empty winner") }
		progress.Add(1)
	})
	if err != nil { t.Fatalf("RunBracket() error = %v", err) }
	if calls.Load() != 7 || progress.Load() != 7 {
		t.Fatalf("calls=%d progress=%d, want 7 each", calls.Load(), progress.Load())
	}
	if maxActive.Load() < 2 || maxActive.Load() > 2 {
		t.Fatalf("maximum concurrent bracket matches = %d, want exactly 2", maxActive.Load())
	}
	for roundIndex, round := range bracket.Rounds {
		for _, match := range round.Matches {
			if !match.Completed { t.Fatalf("round %d contains unresolved match: %#v", roundIndex+1, match) }
		}
	}
}
