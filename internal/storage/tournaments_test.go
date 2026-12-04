package storage

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
)

func TestTournamentCRUDKeepsIndependentRecords(t *testing.T) {
	ctx := context.Background()
	database, err := OpenDatabase(filepath.Join(t.TempDir(), "results.db"))
	if err != nil { t.Fatal(err) }
	defer database.Close()

	first, err := database.CreateTournament(ctx, Tournament{
		Format: TournamentRoundRobin, Name: "Full roster",
		Status: TournamentCompleted, Participants: []string{"Ryu", "Ken"},
		State: json.RawMessage(`{"completed_matchups":1}`),
	})
	if err != nil { t.Fatalf("CreateTournament() error = %v", err) }
	second, err := database.CreateTournament(ctx, Tournament{
		Format: TournamentRoundRobin, Name: "Test roster",
		Status: TournamentInProgress, Participants: []string{"Chun-Li", "Guile"},
		State: json.RawMessage(`{"completed_matchups":0}`),
	})
	if err != nil { t.Fatalf("CreateTournament() second error = %v", err) }
	if first.ID == second.ID { t.Fatal("tournament IDs must be unique") }

	items, err := database.ListTournaments(ctx, TournamentRoundRobin)
	if err != nil { t.Fatal(err) }
	if len(items) != 2 { t.Fatalf("got %d tournaments, want 2", len(items)) }

	loaded, err := database.GetTournament(ctx, first.ID)
	if err != nil { t.Fatal(err) }
	if loaded.Status != TournamentCompleted || loaded.Format != TournamentRoundRobin || len(loaded.Participants) != 2 {
		t.Fatalf("unexpected loaded tournament: %#v", loaded)
	}

	loaded.Status = TournamentInProgress
	loaded.Participants = append(loaded.Participants, "Guile")
	loaded.State = json.RawMessage(`{"completed_matchups":1,"pending_matchups":2}`)
	if err := database.UpdateTournament(ctx, loaded); err != nil { t.Fatal(err) }
	updated, err := database.GetTournament(ctx, first.ID)
	if err != nil { t.Fatal(err) }
	if updated.Status != TournamentInProgress || len(updated.Participants) != 3 {
		t.Fatalf("tournament update was not persisted: %#v", updated)
	}

	if err := database.DeleteTournament(ctx, second.ID); err != nil { t.Fatal(err) }
	items, err = database.ListTournaments(ctx, "")
	if err != nil { t.Fatal(err) }
	if len(items) != 1 || items[0].ID != first.ID {
		t.Fatalf("deleting one tournament affected another: %#v", items)
	}
}

func TestCreateTournamentRejectsInvalidMetadata(t *testing.T) {
	ctx := context.Background()
	database, err := OpenDatabase(filepath.Join(t.TempDir(), "results.db"))
	if err != nil { t.Fatal(err) }
	defer database.Close()

	tests := []struct {
		name string
		item Tournament
	}{
		{"unknown format", Tournament{Format:"swiss",Name:"Bad",Status:TournamentInProgress,Participants:[]string{"A","B"}}},
		{"unknown status", Tournament{Format:TournamentBrackets,Name:"Bad",Status:"paused",Participants:[]string{"A","B"}}},
		{"duplicate participants", Tournament{Format:TournamentRoundRobin,Name:"Bad",Status:TournamentInProgress,Participants:[]string{"A","a"}}},
		{"invalid state", Tournament{Format:TournamentRoundRobin,Name:"Bad",Status:TournamentInProgress,Participants:[]string{"A","B"},State:json.RawMessage(`{invalid}`)}},
	}
	for _, test := range tests {
		t.Run(test.name,func(t *testing.T){
			if _,err:=database.CreateTournament(ctx,test.item);err==nil { t.Fatal("expected validation error") }
		})
	}
}

func TestTournamentDefaultsMissingStateToEmptyObject(t *testing.T) {
	ctx := context.Background()
	database, err := OpenDatabase(filepath.Join(t.TempDir(), "results.db"))
	if err != nil { t.Fatal(err) }
	defer database.Close()

	item, err := database.CreateTournament(ctx, Tournament{
		Format: TournamentRoundRobin, Name: "Default state",
		Status: TournamentInProgress, Participants: []string{"Ryu", "Ken"},
	})
	if err != nil { t.Fatalf("CreateTournament() error = %v", err) }
	if string(item.State) != "{}" { t.Fatalf("created state = %q, want {}", item.State) }

	item.State = nil
	if err := database.UpdateTournament(ctx, item); err != nil { t.Fatalf("UpdateTournament() error = %v", err) }
	loaded, err := database.GetTournament(ctx, item.ID)
	if err != nil { t.Fatal(err) }
	if string(loaded.State) != "{}" { t.Fatalf("updated state = %q, want {}", loaded.State) }
}
