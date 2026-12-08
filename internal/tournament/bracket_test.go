package tournament

import (
	"math/rand"
	"context"

	"github.com/matepore/IkemenRanking/internal/ikemen"
	"testing"
)

func TestGenerateBracketAssignsOnlyFirstRoundByes(t *testing.T) {
	bracket, err := GenerateBracketWithRand([]string{"A", "B", "C", "D", "E"}, rand.New(rand.NewSource(7)))
	if err != nil { t.Fatal(err) }
	if len(bracket.Rounds) != 3 || len(bracket.Rounds[0].Matches) != 4 {
		t.Fatalf("unexpected bracket dimensions: %#v", bracket.Rounds)
	}
	byes := 0
	for _, match := range bracket.Rounds[0].Matches {
		if match.IsBye {
			byes++
			if !match.Completed || match.Winner != match.Player1 || match.Player2 != "" {
				t.Fatalf("invalid bye: %#v", match)
			}
		} else if match.Player1 == "" || match.Player2 == "" {
			t.Fatalf("regular match has an empty slot: %#v", match)
		}
	}
	if byes != 3 { t.Fatalf("got %d byes, want 3", byes) }
	for _, round := range bracket.Rounds[1:] {
		for _, match := range round.Matches {
			if match.IsBye { t.Fatalf("bye appeared after round one: %#v", match) }
		}
	}
}

func TestResolveMatchAdvancesWinner(t *testing.T) {
	bracket, err := GenerateBracketWithRand([]string{"A", "B", "C", "D"}, rand.New(rand.NewSource(3)))
	if err != nil { t.Fatal(err) }
	first := bracket.Rounds[0].Matches[0]
	if err := bracket.ResolveMatch(0, 0, first.Player1); err != nil { t.Fatal(err) }
	next := bracket.Rounds[1].Matches[0]
	if next.Player1 != first.Player1 { t.Fatalf("winner not advanced: %#v", next) }
}

func TestResolveMatchRejectsInvalidWinnerAndRepeatedResolution(t *testing.T) {
	bracket, err := GenerateBracketWithRand([]string{"A", "B"}, rand.New(rand.NewSource(1)))
	if err != nil { t.Fatal(err) }
	match := bracket.Rounds[0].Matches[0]
	if err := bracket.ResolveMatch(0, 0, "not a player"); err == nil { t.Fatal("expected invalid winner error") }
	if err := bracket.ResolveMatch(0, 0, match.Player1); err != nil { t.Fatal(err) }
	if err := bracket.ResolveMatch(0, 0, match.Player2); err == nil { t.Fatal("expected already completed error") }
}

func TestGenerateBracketRejectsInvalidParticipants(t *testing.T) {
	tests := []struct{name string; participants []string}{
		{"too few", []string{"A"}},
		{"empty", []string{"A", " "}},
		{"duplicate", []string{"A", "a"}},
	}
	for _, test := range tests {
		t.Run(test.name, func(t *testing.T) {
			if _, err := GenerateBracketWithRand(test.participants, rand.New(rand.NewSource(1))); err == nil {
				t.Fatal("expected validation error")
			}
		})
	}
}

func TestRunBracketExecutesOnlyUnresolvedMatchesAndAdvances(t *testing.T) {
	bracket, err := GenerateBracketWithRand([]string{"A","B","C","D"},rand.New(rand.NewSource(3)))
	if err!=nil { t.Fatal(err) }
	first:=bracket.Rounds[0].Matches[0]
	if err:=bracket.ResolveMatch(0,0,first.Player1);err!=nil {t.Fatal(err)}
	calls:=0
	config:=Config{AILevel:8,RoundsToWin:2,Stage:"Random",GameSpeed:4,GameSpeedMode:ikemen.GameSpeedModeSteps}
	err=RunBracket(context.Background(),&bracket,config,func(_ context.Context,match ikemen.MatchConfig)(ikemen.MatchResult,error){
		calls++
		return ikemen.MatchResult{Winner:match.Player1,Player1Wins:2},nil
	},nil)
	if err!=nil {t.Fatal(err)}
	if calls!=2 {t.Fatalf("executed %d matches, want 2 remaining first-round matches",calls)}
	for _,match:=range bracket.Rounds[0].Matches {if !match.Completed {t.Fatalf("first-round match not completed: %#v",match)}}
	if bracket.Rounds[1].Matches[0].Player1=="" || bracket.Rounds[1].Matches[0].Player2=="" {t.Fatalf("semifinal participants not advanced: %#v",bracket.Rounds[1].Matches[0])}
}
