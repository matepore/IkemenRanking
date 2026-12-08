package storage

import (
	"context"
	"encoding/json"
	"path/filepath"
	"testing"
	"github.com/matepore/IkemenRanking/internal/ikemen"
	"github.com/matepore/IkemenRanking/internal/tournament"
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

func TestContinueRoundRobinAddsOnlyNewParticipantsAndPreservesResults(t *testing.T) {
	ctx := context.Background()
	database, err := OpenDatabase(filepath.Join(t.TempDir(), "results.db"))
	if err != nil { t.Fatal(err) }
	defer database.Close()
	item, err := database.CreateTournament(ctx, Tournament{
		Format: TournamentRoundRobin, Name: "Completed round-robin",
		Status: TournamentCompleted, Participants: []string{"Ryu", "Ken"},
		State: json.RawMessage(`{"completed_matchups":1}`),
	})
	if err != nil { t.Fatal(err) }
	old := tournament.MatchRecord{
		Match: tournament.Match{Player1:"Ryu",Player2:"Ken"},
		Result: ikemen.MatchResult{Player1Wins:2,Winner:"Ryu",Stage:"Dojo"},
	}
	if err := database.UpsertFightForTournament(ctx,item.ID,old); err != nil { t.Fatal(err) }
	continued, err := database.ContinueRoundRobin(ctx,item.ID,[]string{"Ryu","Ken","Chun-Li"})
	if err != nil { t.Fatal(err) }
	if continued.Status != TournamentInProgress || len(continued.Participants)!=3 { t.Fatalf("unexpected continued tournament: %#v",continued) }
	if err := database.UpsertFightForTournament(ctx,continued.ID,tournament.MatchRecord{
		Match:tournament.Match{Player1:"Ryu",Player2:"Chun-Li"},
		Result:ikemen.MatchResult{Player2Wins:2,Winner:"Chun-Li"},
	}); err != nil { t.Fatal(err) }
	results,err:=database.ListTournamentAllFights(ctx,item.ID)
	if err!=nil { t.Fatal(err) }
	if len(results)!=2 { t.Fatalf("continued tournament has %d saved results, want 2",len(results)) }
	var oldFound bool
	for _, result := range results {
		isOriginalPair := (result.Match.Player1 == "Ryu" && result.Match.Player2 == "Ken") ||
			(result.Match.Player1 == "Ken" && result.Match.Player2 == "Ryu")
		if isOriginalPair {
			oldFound = true
			if result.Result.Winner != "Ryu" || result.Result.Stage != "Dojo" {
				t.Fatalf("old result changed: %#v", result)
			}
		}
	}
	if !oldFound { t.Fatal("original matchup result was lost") }
	if _,err:=database.ContinueRoundRobin(ctx,item.ID,[]string{"Ryu","Ken"});err==nil {
		t.Fatal("continuation without new participants should fail")
	}
}

func TestCopyTournamentFightsPreservesDestinationResults(t *testing.T) {
	ctx:=context.Background()
	database,err:=OpenDatabase(filepath.Join(t.TempDir(),"results.db"))
	if err!=nil { t.Fatal(err) }
	defer database.Close()
	create:=func(name string) Tournament {
		item,err:=database.CreateTournament(ctx,Tournament{Format:TournamentRoundRobin,Name:name,Status:TournamentCompleted,Participants:[]string{"A","B"}})
		if err!=nil { t.Fatal(err) }
		return item
	}
	source,destination:=create("Source"),create("Destination")
	if err:=database.UpsertFightForTournament(ctx,source.ID,tournament.MatchRecord{Match:tournament.Match{Player1:"A",Player2:"B"},Result:ikemen.MatchResult{Player1Wins:2,Winner:"A"}});err!=nil {t.Fatal(err)}
	if err:=database.UpsertFightForTournament(ctx,destination.ID,tournament.MatchRecord{Match:tournament.Match{Player1:"A",Player2:"B"},Result:ikemen.MatchResult{Player2Wins:2,Winner:"B"}});err!=nil {t.Fatal(err)}
	if err:=database.CopyTournamentFights(ctx,source.ID,destination.ID);err!=nil {t.Fatal(err)}
	results,err:=database.ListTournamentAllFights(ctx,destination.ID)
	if err!=nil {t.Fatal(err)}
	if len(results)!=1 || results[0].Result.Winner!="B" {t.Fatalf("destination result was overwritten: %#v",results)}
}
