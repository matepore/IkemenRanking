package storage

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// Tournament stores one independent tournament and its resumable state.
type Tournament struct {
	ID           string          `json:"id"`
	Format       string          `json:"format"`
	Name         string          `json:"name"`
	Status       string          `json:"status"`
	Participants []string        `json:"participants"`
	State        json.RawMessage `json:"state"`
	CreatedAt    time.Time       `json:"created_at"`
	UpdatedAt    time.Time       `json:"updated_at"`
}

const (
	TournamentRoundRobin = "round-robin"
	TournamentBrackets   = "brackets"
	TournamentInProgress = "in_progress"
	TournamentCompleted  = "completed"
)

func newTournamentID() (string, error) {
	var bytes [16]byte
	if _, err := rand.Read(bytes[:]); err != nil {
		return "", fmt.Errorf("could not generate tournament ID: %w", err)
	}
	return hex.EncodeToString(bytes[:]), nil
}

func validateTournament(tournament Tournament) error {
	if tournament.Format != TournamentRoundRobin && tournament.Format != TournamentBrackets {
		return fmt.Errorf("unsupported tournament format %q", tournament.Format)
	}
	if tournament.Status != TournamentInProgress && tournament.Status != TournamentCompleted {
		return fmt.Errorf("unsupported tournament status %q", tournament.Status)
	}
	if strings.TrimSpace(tournament.Name) == "" {
		return fmt.Errorf("tournament name is required")
	}
	if len(tournament.Participants) < 2 {
		return fmt.Errorf("at least two tournament participants are required")
	}
	seen := make(map[string]struct{}, len(tournament.Participants))
	for _, participant := range tournament.Participants {
		name := strings.TrimSpace(participant)
		if name == "" {
			return fmt.Errorf("participant names cannot be empty")
		}
		key := strings.ToLower(name)
		if _, ok := seen[key]; ok {
			return fmt.Errorf("duplicate tournament participant %q", name)
		}
		seen[key] = struct{}{}
	}
	if len(tournament.State) == 0 {
		tournament.State = json.RawMessage("{}")
	}
	if !json.Valid(tournament.State) {
		return fmt.Errorf("tournament state must contain valid JSON")
	}
	return nil
}

// CreateTournament persists a new tournament without replacing any existing tournament.
func (database *Database) CreateTournament(ctx context.Context, tournament Tournament) (Tournament, error) {
	if len(tournament.State) == 0 {
		tournament.State = json.RawMessage("{}")
	}
	if err := validateTournament(tournament); err != nil {
		return Tournament{}, err
	}
	id, err := newTournamentID()
	if err != nil {
		return Tournament{}, err
	}
	now := time.Now().UTC()
	tournament.ID = id
	tournament.Name = strings.TrimSpace(tournament.Name)
	tournament.CreatedAt = now
	tournament.UpdatedAt = now
	participants, err := json.Marshal(tournament.Participants)
	if err != nil {
		return Tournament{}, fmt.Errorf("could not encode tournament participants: %w", err)
	}
	_, err = database.db.ExecContext(ctx,
		"INSERT INTO tournaments (id, format, name, status, participants_json, state_json, created_at, updated_at) VALUES (?, ?, ?, ?, ?, ?, ?, ?)",
		tournament.ID, tournament.Format, tournament.Name, tournament.Status, string(participants), string(tournament.State),
		now.Format(time.RFC3339Nano), now.Format(time.RFC3339Nano))
	if err != nil {
		return Tournament{}, fmt.Errorf("could not create tournament: %w", err)
	}
	return tournament, nil
}

// GetTournament returns a saved tournament by its stable ID.
func (database *Database) GetTournament(ctx context.Context, id string) (Tournament, error) {
	var tournament Tournament
	var participantsJSON, stateJSON, createdAt, updatedAt string
	err := database.db.QueryRowContext(ctx,
		"SELECT id, format, name, status, participants_json, state_json, created_at, updated_at FROM tournaments WHERE id = ?", id,
	).Scan(&tournament.ID, &tournament.Format, &tournament.Name, &tournament.Status,
		&participantsJSON, &stateJSON, &createdAt, &updatedAt)
	if err != nil {
		return Tournament{}, fmt.Errorf("could not find tournament %q: %w", id, err)
	}
	if err := json.Unmarshal([]byte(participantsJSON), &tournament.Participants); err != nil {
		return Tournament{}, fmt.Errorf("could not decode tournament participants: %w", err)
	}
	tournament.State = json.RawMessage(stateJSON)
	if tournament.CreatedAt, err = time.Parse(time.RFC3339Nano, createdAt); err != nil {
		return Tournament{}, fmt.Errorf("could not parse tournament creation time: %w", err)
	}
	if tournament.UpdatedAt, err = time.Parse(time.RFC3339Nano, updatedAt); err != nil {
		return Tournament{}, fmt.Errorf("could not parse tournament update time: %w", err)
	}
	return tournament, nil
}

// ListTournaments returns all saved tournaments, newest first.
func (database *Database) ListTournaments(ctx context.Context, format string) ([]Tournament, error) {
	query := "SELECT id, format, name, status, participants_json, state_json, created_at, updated_at FROM tournaments"
	args := []any{}
	if format != "" {
		if format != TournamentRoundRobin && format != TournamentBrackets {
			return nil, fmt.Errorf("unsupported tournament format %q", format)
		}
		query += " WHERE format = ?"
		args = append(args, format)
	}
	query += " ORDER BY updated_at DESC, id"
	rows, err := database.db.QueryContext(ctx, query, args...)
	if err != nil {
		return nil, fmt.Errorf("could not list tournaments: %w", err)
	}
	defer rows.Close()
	items := make([]Tournament, 0)
	for rows.Next() {
		var item Tournament
		var participantsJSON, stateJSON, createdAt, updatedAt string
		if err := rows.Scan(&item.ID, &item.Format, &item.Name, &item.Status,
			&participantsJSON, &stateJSON, &createdAt, &updatedAt); err != nil {
			return nil, fmt.Errorf("could not read tournament: %w", err)
		}
		if err := json.Unmarshal([]byte(participantsJSON), &item.Participants); err != nil {
			return nil, fmt.Errorf("could not decode tournament participants: %w", err)
		}
		item.State = json.RawMessage(stateJSON)
		if item.CreatedAt, err = time.Parse(time.RFC3339Nano, createdAt); err != nil {
			return nil, fmt.Errorf("could not parse tournament creation time: %w", err)
		}
		if item.UpdatedAt, err = time.Parse(time.RFC3339Nano, updatedAt); err != nil {
			return nil, fmt.Errorf("could not parse tournament update time: %w", err)
		}
		items = append(items, item)
	}
	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("could not finish listing tournaments: %w", err)
	}
	return items, nil
}

// UpdateTournament replaces mutable tournament metadata and progress, preserving its creation time.
func (database *Database) UpdateTournament(ctx context.Context, tournament Tournament) error {
	if strings.TrimSpace(tournament.ID) == "" {
		return fmt.Errorf("tournament ID is required")
	}
	if len(tournament.State) == 0 {
		tournament.State = json.RawMessage("{}")
	}
	if err := validateTournament(tournament); err != nil {
		return err
	}
	participants, err := json.Marshal(tournament.Participants)
	if err != nil {
		return fmt.Errorf("could not encode tournament participants: %w", err)
	}
	result, err := database.db.ExecContext(ctx,
		"UPDATE tournaments SET format = ?, name = ?, status = ?, participants_json = ?, state_json = ?, updated_at = ? WHERE id = ?",
		tournament.Format, strings.TrimSpace(tournament.Name), tournament.Status, string(participants),
		string(tournament.State), time.Now().UTC().Format(time.RFC3339Nano), tournament.ID)
	if err != nil {
		return fmt.Errorf("could not update tournament: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("could not verify tournament update: %w", err)
	}
	if affected == 0 {
		return fmt.Errorf("tournament %q does not exist", tournament.ID)
	}
	return nil
}

// DeleteTournament deletes only the tournament identified by ID.
func (database *Database) DeleteTournament(ctx context.Context, id string) error {
	if strings.TrimSpace(id) == "" {
		return fmt.Errorf("tournament ID is required")
	}
	tx, err := database.db.BeginTx(ctx, nil)
	if err != nil {
		return fmt.Errorf("could not start tournament deletion: %w", err)
	}
	defer tx.Rollback()
	result, err := tx.ExecContext(ctx, "DELETE FROM tournaments WHERE id = ?", id)
	if err != nil {
		return fmt.Errorf("could not delete tournament: %w", err)
	}
	affected, err := result.RowsAffected()
	if err != nil {
		return fmt.Errorf("could not verify tournament deletion: %w", err)
	}
	if affected == 0 {
		return fmt.Errorf("tournament %q does not exist", id)
	}
	if _, err := tx.ExecContext(ctx, "DELETE FROM fights WHERE tournament_id = ?", id); err != nil {
		return fmt.Errorf("could not delete tournament fight results: %w", err)
	}
	if err := tx.Commit(); err != nil {
		return fmt.Errorf("could not commit tournament deletion: %w", err)
	}
	return nil
}

 // CopyTournamentFights copies saved matchup results into another tournament.
 // Existing destination results are preserved; source data is never modified.
 func (database *Database) CopyTournamentFights(ctx context.Context, sourceID, destinationID string) error {
	if strings.TrimSpace(sourceID) == "" || strings.TrimSpace(destinationID) == "" {
		return fmt.Errorf("source and destination tournament IDs are required")
	}
	if sourceID == destinationID { return fmt.Errorf("source and destination tournaments must differ") }
	tx, err := database.db.BeginTx(ctx, nil)
	if err != nil { return fmt.Errorf("could not start result copy: %w", err) }
	defer tx.Rollback()
	var sourceExists, destinationExists int
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM tournaments WHERE id = ?", sourceID).Scan(&sourceExists); err != nil {
		return fmt.Errorf("could not verify source tournament: %w", err)
	}
	if err := tx.QueryRowContext(ctx, "SELECT COUNT(*) FROM tournaments WHERE id = ?", destinationID).Scan(&destinationExists); err != nil {
		return fmt.Errorf("could not verify destination tournament: %w", err)
	}
	if sourceExists == 0 || destinationExists == 0 { return fmt.Errorf("source or destination tournament does not exist") }
	var sourceFormat, destinationFormat string
	if err := tx.QueryRowContext(ctx, "SELECT format FROM tournaments WHERE id = ?", sourceID).Scan(&sourceFormat); err != nil { return err }
	if err := tx.QueryRowContext(ctx, "SELECT format FROM tournaments WHERE id = ?", destinationID).Scan(&destinationFormat); err != nil { return err }
	if sourceFormat != destinationFormat { return fmt.Errorf("cannot copy results between different tournament formats") }
	_, err = tx.ExecContext(ctx, `INSERT INTO fights (
		tournament_id, player1_key, player2_key, player1, player2, player1_wins,
		player2_wins, draws, winner, is_draw, stage, updated_at
	) SELECT ?, player1_key, player2_key, player1, player2, player1_wins,
		player2_wins, draws, winner, is_draw, stage, updated_at
	FROM fights WHERE tournament_id = ?
	ON CONFLICT(tournament_id, player1_key, player2_key) DO NOTHING`, destinationID, sourceID)
	if err != nil { return fmt.Errorf("could not copy saved matchup results: %w", err) }
	if err := tx.Commit(); err != nil { return fmt.Errorf("could not commit result copy: %w", err) }
	return nil
}

 // ContinueRoundRobin extends a completed round-robin tournament with new participants.
 // Existing matchup records remain untouched; the persistent runner will execute only
 // the newly introduced pairings.
 func (database *Database) ContinueRoundRobin(ctx context.Context, id string, participants []string) (Tournament, error) {
	if strings.TrimSpace(id) == "" { return Tournament{}, fmt.Errorf("tournament ID is required") }
	if len(participants) < 2 { return Tournament{}, fmt.Errorf("at least two participants are required") }
	tx, err := database.db.BeginTx(ctx, nil)
	if err != nil { return Tournament{}, fmt.Errorf("could not start tournament continuation: %w", err) }
	defer tx.Rollback()
	var item Tournament
	var participantsJSON, stateJSON, createdAt, updatedAt string
	if err := tx.QueryRowContext(ctx,
		"SELECT id, format, name, status, participants_json, state_json, created_at, updated_at FROM tournaments WHERE id = ?", id,
	).Scan(&item.ID, &item.Format, &item.Name, &item.Status, &participantsJSON, &stateJSON, &createdAt, &updatedAt); err != nil {
		return Tournament{}, fmt.Errorf("could not load tournament for continuation: %w", err)
	}
	if item.Format != TournamentRoundRobin { return Tournament{}, fmt.Errorf("only round-robin tournaments can be continued this way") }
	if item.Status != TournamentCompleted { return Tournament{}, fmt.Errorf("only completed tournaments can be continued") }
	if err := json.Unmarshal([]byte(participantsJSON), &item.Participants); err != nil { return Tournament{}, fmt.Errorf("could not decode saved participants: %w", err) }
	seen := make(map[string]struct{}, len(item.Participants)+len(participants))
	for _, name := range item.Participants { seen[strings.ToLower(strings.TrimSpace(name))] = struct{}{} }
	for _, participant := range participants {
		name := strings.TrimSpace(participant)
		if name == "" { return Tournament{}, fmt.Errorf("participant names cannot be empty") }
		key := strings.ToLower(name)
		if _, exists := seen[key]; exists { continue }
		seen[key] = struct{}{}
		item.Participants = append(item.Participants, name)
	}
	if len(item.Participants) == len(seen) && len(seen) == 0 { return Tournament{}, fmt.Errorf("no participants available") }
	if len(item.Participants) < 2 { return Tournament{}, fmt.Errorf("at least two participants are required") }
	item.Status = TournamentInProgress
	item.State = json.RawMessage("{}")
	item.UpdatedAt = time.Now().UTC()
	updatedParticipants, err := json.Marshal(item.Participants)
	if err != nil { return Tournament{}, fmt.Errorf("could not encode participants: %w", err) }
	_, err = tx.ExecContext(ctx, "UPDATE tournaments SET status = ?, participants_json = ?, state_json = ?, updated_at = ? WHERE id = ?",
		item.Status, string(updatedParticipants), string(item.State), item.UpdatedAt.Format(time.RFC3339Nano), item.ID)
	if err != nil { return Tournament{}, fmt.Errorf("could not update continued tournament: %w", err) }
	if err := tx.Commit(); err != nil { return Tournament{}, fmt.Errorf("could not commit tournament continuation: %w", err) }
	item.CreatedAt, err = time.Parse(time.RFC3339Nano, createdAt)
	if err != nil { return Tournament{}, fmt.Errorf("could not parse tournament creation time: %w", err) }
	return item, nil
}
