package tournament

import (
	"context"
	"errors"
	"fmt"
	"sort"
	"sync"
	"strings"

	"github.com/matepore/IkemenRanking/internal/ikemen"
)

type Config struct {
	InstallationDir string
	TournamentID    string
	ExecutablePath  string
	Participants    []string
	AILevel         int
	RoundsToWin     int
	Stage           string
	GameSpeed       int
	GameSpeedMode   ikemen.GameSpeedMode
	RetryOnCrash    bool
	ConcurrentMatches int
}

type MatchRecord struct {
	Index  int
	Match  Match
	Result ikemen.MatchResult
}

type MatchRunner func(context.Context, ikemen.MatchConfig) (ikemen.MatchResult, error)

type FightStore interface {
	ListFightsForParticipants(context.Context, []string) ([]MatchRecord, error)
	UpsertFight(context.Context, MatchRecord) error
}

// TournamentFightStore optionally scopes persisted results to one tournament.
type TournamentFightStore interface {
	ListTournamentFightsForParticipants(context.Context, string, []string) ([]MatchRecord, error)
	UpsertFightForTournament(context.Context, string, MatchRecord) error
}

type Progress struct {
	Completed int
	Total     int
	Played    int
	Skipped   int
	Match     Match
}

func Run(ctx context.Context, config Config, runMatch MatchRunner, onProgress func(Progress)) ([]MatchRecord, error) {
	return run(ctx, config, nil, true, runMatch, onProgress, nil, nil)
}

func RunPersistent(ctx context.Context, config Config, store FightStore, replay bool, runMatch MatchRunner, onProgress func(Progress)) ([]MatchRecord, error) {
	return RunPersistentWithControl(ctx, config, store, replay, runMatch, onProgress, nil, nil)
}

// RunPersistentWithControl executes pending fights, persists each successful
// result immediately, and optionally pauses safely between fights.
func RunPersistentWithControl(
	ctx context.Context,
	config Config,
	store FightStore,
	replay bool,
	runMatch MatchRunner,
	onProgress func(Progress),
	pause *PauseController,
	onPaused func(),
) ([]MatchRecord, error) {
	if store == nil {
		return nil, fmt.Errorf("fight store is required")
	}
	return run(ctx, config, store, replay, runMatch, onProgress, pause, onPaused)
}

func run(
	ctx context.Context,
	config Config,
	store FightStore,
	replay bool,
	runMatch MatchRunner,
	onProgress func(Progress),
	pause *PauseController,
	onPaused func(),
) ([]MatchRecord, error) {
	if runMatch == nil {
		return nil, fmt.Errorf("match runner is required")
	}
	matches, err := GenerateMatches(config.Participants)
	if err != nil {
		return nil, err
	}
	if config.AILevel < 1 {
		return nil, fmt.Errorf("AI level must be greater than 0")
	}
	if config.RoundsToWin < 1 {
		return nil, fmt.Errorf("rounds to win must be greater than 0")
	}
	if err := ikemen.ValidateGameSpeed(config.GameSpeedMode, config.GameSpeed); err != nil {
		return nil, err
	}

	saved := make(map[string]MatchRecord, len(matches))
	if store != nil {
		var existing []MatchRecord
		var err error
		if scoped, ok := store.(TournamentFightStore); ok && strings.TrimSpace(config.TournamentID) != "" {
			existing, err = scoped.ListTournamentFightsForParticipants(ctx, config.TournamentID, config.Participants)
		} else {
			existing, err = store.ListFightsForParticipants(ctx, config.Participants)
		}
		if err != nil {
			return nil, fmt.Errorf("could not load saved fight results: %w", err)
		}
		for _, record := range existing {
			key, err := matchupKey(record.Match.Player1, record.Match.Player2)
			if err != nil {
				return nil, fmt.Errorf("invalid saved fight: %w", err)
			}
			saved[key] = record
		}
	}

	if config.ConcurrentMatches > 1 {
		return runConcurrentBatches(ctx, config, store, replay, runMatch, onProgress, pause, onPaused, matches, saved)
	}

	processed, played, skipped := 0, 0, 0
	for index, match := range matches {
		if pause != nil {
			if err := pause.Wait(ctx, onPaused); err != nil {
				return collectRecords(matches, saved), err
			}
		}
		if err := ctx.Err(); err != nil {
			return collectRecords(matches, saved), err
		}
		key, _ := matchupKey(match.Player1, match.Player2)
		if existing, exists := saved[key]; exists && !replay {
			saved[key] = orientRecord(existing, match, index+1)
			processed++
			skipped++
			if onProgress != nil {
				onProgress(Progress{Completed: processed, Total: len(matches), Played: played, Skipped: skipped, Match: match})
			}
			continue
		}

		result, runErr := runMatch(ctx, ikemen.MatchConfig{
			InstallationDir: config.InstallationDir,
			ExecutablePath:  config.ExecutablePath,
			Player1:         match.Player1,
			Player2:         match.Player2,
			AILevel:         config.AILevel,
			RoundsToWin:     config.RoundsToWin,
			Stage:           config.Stage,
			GameSpeed:       config.GameSpeed,
			GameSpeedMode:   config.GameSpeedMode,
			RetryOnCrash:    config.RetryOnCrash,
		})
		if runErr != nil {
			return collectRecords(matches, saved), fmt.Errorf("fight %d of %d (%s vs %s) failed: %w",
				index+1, len(matches), match.Player1, match.Player2, runErr)
		}
		record := MatchRecord{Index: index + 1, Match: match, Result: result}
		if store != nil {
			var persistErr error
			if scoped, ok := store.(TournamentFightStore); ok && strings.TrimSpace(config.TournamentID) != "" {
				persistErr = scoped.UpsertFightForTournament(ctx, config.TournamentID, record)
			} else {
				persistErr = store.UpsertFight(ctx, record)
			}
			if persistErr != nil {
				err := persistErr
				return collectRecords(matches, saved), fmt.Errorf("could not persist fight %d of %d (%s vs %s): %w",
					index+1, len(matches), match.Player1, match.Player2, err)
			}
		}
		saved[key] = record
		processed++
		played++
		if onProgress != nil {
			onProgress(Progress{Completed: processed, Total: len(matches), Played: played, Skipped: skipped, Match: match})
		}
	}
	return collectRecords(matches, saved), nil
}

type concurrentMatchResult struct {
	index int
	match Match
	result ikemen.MatchResult
	err error
}

// runConcurrentBatches executes a bounded batch of independent fights in
// parallel, then persists and reports their results serially. This keeps the
// SQLite store and UI progress callback single-threaded while game processes
// run concurrently.
func runConcurrentBatches(
	ctx context.Context,
	config Config,
	store FightStore,
	replay bool,
	runMatch MatchRunner,
	onProgress func(Progress),
	pause *PauseController,
	onPaused func(),
	matches []Match,
	saved map[string]MatchRecord,
) ([]MatchRecord, error) {
	workers := config.ConcurrentMatches
	if workers < 2 { workers = 2 }
	if workers > 64 { workers = 64 }

	processed, played, skipped := 0, 0, 0
	executeBatch := func(batch []concurrentMatchResult) error {
		results := make(chan concurrentMatchResult, len(batch))
		var wg sync.WaitGroup
		for _, job := range batch {
			job := job
			wg.Add(1)
			go func() {
				defer wg.Done()
				matchConfig := ikemen.MatchConfig{
					InstallationDir: config.InstallationDir,
					ExecutablePath: config.ExecutablePath,
					Player1: job.match.Player1, Player2: job.match.Player2,
					AILevel: config.AILevel, RoundsToWin: config.RoundsToWin,
					Stage: config.Stage, GameSpeed: config.GameSpeed,
					GameSpeedMode: config.GameSpeedMode, RetryOnCrash: config.RetryOnCrash,
				}
				result, err := runMatch(ctx, matchConfig)
				job.result, job.err = result, err
				results <- job
			}()
		}
		wg.Wait()
		close(results)
		completed := make([]concurrentMatchResult, 0, len(batch))
		for result := range results { completed = append(completed, result) }
		sort.Slice(completed, func(i, j int) bool { return completed[i].index < completed[j].index })

		var batchErr error
		for _, result := range completed {
			if result.err != nil {
				batchErr = errors.Join(batchErr, fmt.Errorf("fight %d of %d (%s vs %s) failed: %w",
					result.index+1, len(matches), result.match.Player1, result.match.Player2, result.err))
				continue
			}
			record := MatchRecord{Index: result.index+1, Match: result.match, Result: result.result}
			if store != nil {
				var persistErr error
				persistCtx := ctx
				if ctx.Err() != nil { persistCtx = context.Background() }
				if scoped, ok := store.(TournamentFightStore); ok && strings.TrimSpace(config.TournamentID) != "" {
					persistErr = scoped.UpsertFightForTournament(persistCtx, config.TournamentID, record)
				} else {
					persistErr = store.UpsertFight(persistCtx, record)
				}
				if persistErr != nil {
					batchErr = errors.Join(batchErr, fmt.Errorf("could not persist fight %d of %d (%s vs %s): %w",
						result.index+1, len(matches), result.match.Player1, result.match.Player2, persistErr))
					continue
				}
			}
			key, _ := matchupKey(result.match.Player1, result.match.Player2)
			saved[key] = record
			processed++
			played++
			if onProgress != nil {
				onProgress(Progress{Completed: processed, Total: len(matches), Played: played, Skipped: skipped, Match: result.match})
			}
		}
		return batchErr
	}

	batch := make([]concurrentMatchResult, 0, workers)
	for index, match := range matches {
		if err := ctx.Err(); err != nil { return collectRecords(matches, saved), err }
		key, _ := matchupKey(match.Player1, match.Player2)
		if existing, exists := saved[key]; exists && !replay {
			saved[key] = orientRecord(existing, match, index+1)
			processed++
			skipped++
			if onProgress != nil {
				onProgress(Progress{Completed: processed, Total: len(matches), Played: played, Skipped: skipped, Match: match})
			}
			continue
		}
		batch = append(batch, concurrentMatchResult{index: index, match: match})
		if len(batch) < workers { continue }
		if pause != nil {
			if err := pause.Wait(ctx, onPaused); err != nil { return collectRecords(matches, saved), err }
		}
		if err := executeBatch(batch); err != nil { return collectRecords(matches, saved), err }
		batch = batch[:0]
	}
	if len(batch) > 0 {
		if pause != nil {
			if err := pause.Wait(ctx, onPaused); err != nil { return collectRecords(matches, saved), err }
		}
		if err := executeBatch(batch); err != nil { return collectRecords(matches, saved), err }
	}
	return collectRecords(matches, saved), nil
}

func matchupKey(player1, player2 string) (string, error) {
	key1, key2 := strings.ToLower(strings.TrimSpace(player1)), strings.ToLower(strings.TrimSpace(player2))
	if key1 == "" || key2 == "" {
		return "", fmt.Errorf("participant names cannot be empty")
	}
	if key1 == key2 {
		return "", fmt.Errorf("a character cannot fight itself")
	}
	if key1 > key2 {
		key1, key2 = key2, key1
	}
	return key1 + "\x00" + key2, nil
}

func orientRecord(record MatchRecord, match Match, index int) MatchRecord {
	if !strings.EqualFold(record.Match.Player1, match.Player1) {
		record.Result.Player1Wins, record.Result.Player2Wins = record.Result.Player2Wins, record.Result.Player1Wins
	}
	record.Index = index
	record.Match = match
	return record
}

func collectRecords(matches []Match, saved map[string]MatchRecord) []MatchRecord {
	records := make([]MatchRecord, 0, len(saved))
	for index, match := range matches {
		key, _ := matchupKey(match.Player1, match.Player2)
		if record, exists := saved[key]; exists {
			records = append(records, orientRecord(record, match, index+1))
		}
	}
	return records
}
