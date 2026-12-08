package tournament

import (
	"context"
	"fmt"

	"github.com/matepore/IkemenRanking/internal/ikemen"
)

// RunBracket executes unresolved bracket matches in round order. The callback is
// invoked after each result, allowing callers to persist the bracket immediately.
func RunBracket(ctx context.Context, bracket *Bracket, config Config, runMatch MatchRunner, onProgress func(roundIndex, matchIndex int, bracket Bracket)) error {
	if bracket == nil { return fmt.Errorf("bracket is required") }
	if runMatch == nil { return fmt.Errorf("match runner is required") }
	if len(bracket.Rounds) == 0 { return fmt.Errorf("bracket has no rounds") }
	if config.AILevel < 1 || config.RoundsToWin < 1 { return fmt.Errorf("AI level and rounds to win must be greater than zero") }
	if err := ikemen.ValidateGameSpeed(config.GameSpeedMode, config.GameSpeed); err != nil { return err }
	for ri := range bracket.Rounds {
		for mi := range bracket.Rounds[ri].Matches {
			match := bracket.Rounds[ri].Matches[mi]
			if match.Completed { continue }
			if match.Player1 == "" && match.Player2 == "" { continue }
			if match.Player1 == "" || match.Player2 == "" {
				return fmt.Errorf("bracket round %d match %d has only one participant but is not marked as a bye", ri+1, mi+1)
			}
			if err := ctx.Err(); err != nil { return err }
			result, err := runMatch(ctx, ikemen.MatchConfig{
				InstallationDir: config.InstallationDir, ExecutablePath: config.ExecutablePath,
				Player1: match.Player1, Player2: match.Player2, AILevel: config.AILevel,
				RoundsToWin: config.RoundsToWin, Stage: config.Stage, GameSpeed: config.GameSpeed,
				GameSpeedMode: config.GameSpeedMode, RetryOnCrash: config.RetryOnCrash,
			})
			if err != nil { return fmt.Errorf("bracket round %d match %d (%s vs %s): %w", ri+1, mi+1, match.Player1, match.Player2, err) }
			winner := result.Winner
			if winner != match.Player1 && winner != match.Player2 {
				return fmt.Errorf("match returned invalid winner %q for %s vs %s", winner, match.Player1, match.Player2)
			}
			if err := bracket.ResolveMatch(ri, mi, winner); err != nil { return err }
			if onProgress != nil { onProgress(ri, mi, *bracket) }
		}
	}
	return nil
}
