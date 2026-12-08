package tournament

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"

	"github.com/matepore/IkemenRanking/internal/ikemen"
)

type bracketMatchResult struct {
	matchIndex int
	match BracketMatch
	result ikemen.MatchResult
	err error
}

// RunBracket executes independent matches in each round concurrently, while
// preserving round dependencies: the next round starts only after every
// required match in the current round has been resolved and persisted.
func RunBracket(ctx context.Context, bracket *Bracket, config Config, runMatch MatchRunner, onProgress func(roundIndex, matchIndex int, result ikemen.MatchResult, bracket Bracket)) error {
	if bracket == nil { return fmt.Errorf("bracket is required") }
	if runMatch == nil { return fmt.Errorf("match runner is required") }
	if len(bracket.Rounds) == 0 { return fmt.Errorf("bracket has no rounds") }
	if config.AILevel < 1 || config.RoundsToWin < 1 { return fmt.Errorf("AI level and rounds to win must be greater than zero") }
	if err := ikemen.ValidateGameSpeed(config.GameSpeedMode, config.GameSpeed); err != nil { return err }

	workers := config.ConcurrentMatches
	if workers < 1 { workers = 1 }
	if workers > 64 { workers = 64 }

	for roundIndex := range bracket.Rounds {
		if err := ctx.Err(); err != nil { return err }
		jobs := make([]bracketMatchResult, 0)
		for matchIndex, match := range bracket.Rounds[roundIndex].Matches {
			if match.Completed || (match.Player1 == "" && match.Player2 == "") { continue }
			if match.Player1 == "" || match.Player2 == "" {
				return fmt.Errorf("bracket round %d match %d has only one participant but is not marked as a bye", roundIndex+1, matchIndex+1)
			}
			jobs = append(jobs, bracketMatchResult{matchIndex: matchIndex, match: match})
		}
		for start := 0; start < len(jobs); start += workers {
			if err := ctx.Err(); err != nil { return err }
			end := start + workers
			if end > len(jobs) { end = len(jobs) }
			batch := jobs[start:end]
			results := make(chan bracketMatchResult, len(batch))
			var wg sync.WaitGroup
			for _, job := range batch {
				job := job
				wg.Add(1)
				go func() {
					defer wg.Done()
					result, err := runMatch(ctx, ikemen.MatchConfig{
						InstallationDir: config.InstallationDir, ExecutablePath: config.ExecutablePath,
						Player1: job.match.Player1, Player2: job.match.Player2, AILevel: config.AILevel,
						RoundsToWin: config.RoundsToWin, Stage: config.Stage, GameSpeed: config.GameSpeed,
						GameSpeedMode: config.GameSpeedMode, RetryOnCrash: config.RetryOnCrash,
					})
					job.result, job.err = result, err
					results <- job
				}()
			}
			wg.Wait()
			close(results)
			completed := make([]bracketMatchResult, 0, len(batch))
			for result := range results { completed = append(completed, result) }
			sort.Slice(completed, func(i, j int) bool { return completed[i].matchIndex < completed[j].matchIndex })

			var batchErr error
			for _, completedMatch := range completed {
				if completedMatch.err != nil {
					batchErr = errors.Join(batchErr, fmt.Errorf("bracket round %d match %d (%s vs %s): %w",
						roundIndex+1, completedMatch.matchIndex+1, completedMatch.match.Player1, completedMatch.match.Player2, completedMatch.err))
					continue
				}
				winner := completedMatch.result.Winner
				if winner != completedMatch.match.Player1 && winner != completedMatch.match.Player2 {
					batchErr = errors.Join(batchErr, fmt.Errorf("match returned invalid winner %q for %s vs %s",
						winner, completedMatch.match.Player1, completedMatch.match.Player2))
					continue
				}
				if err := bracket.ResolveMatch(roundIndex, completedMatch.matchIndex, winner); err != nil {
					batchErr = errors.Join(batchErr, err)
					continue
				}
				if onProgress != nil {
					onProgress(roundIndex, completedMatch.matchIndex, completedMatch.result, *bracket)
				}
			}
			if batchErr != nil { return batchErr }
			if err := ctx.Err(); err != nil { return err }
		}
	}
	return nil
}
